package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	AgeQuestion       = "What is your age?"
	DefaultMinAge     = 18
	MinAgeFloor       = 13
	MaxAgeCeil        = 120
	MaxGateQuestions  = 4
	MaxGatePrompt     = 45
	ageKickReasonText = "Under the age requirement"
)

// AgeKickReason is the case reason for an underage answer. It does not include the answer.
func AgeKickReason() string {
	return ageKickReasonText
}

// GateDeadline is the moment a new member must finish the application.
func GateDeadline(joined time.Time, deadline time.Duration) time.Time {
	return joined.Add(deadline)
}

// GateShouldWarn is true once the warning window has opened and no warning has been sent.
func GateShouldWarn(now, deadline time.Time, warnBefore time.Duration, warned bool) bool {
	if warned || warnBefore <= 0 {
		return false
	}
	if !now.Before(deadline) {
		return false
	}
	return !now.Before(deadline.Add(-warnBefore))
}

// GateShouldKick is true after the deadline while the member is still pending.
func GateShouldKick(now, deadline time.Time) bool {
	return !now.Before(deadline)
}

// EffectiveMinAge keeps a missing or out-of-range value on the default of 18.
func EffectiveMinAge(age int) int {
	if age < MinAgeFloor || age > MaxAgeCeil {
		return DefaultMinAge
	}
	return age
}

// ValidateMinAge checks the minimum age a server saves.
func ValidateMinAge(age int) error {
	if age < MinAgeFloor || age > MaxAgeCeil {
		return fmt.Errorf("the minimum age must be between %d and %d", MinAgeFloor, MaxAgeCeil)
	}
	return nil
}

// GateAgeRule is the age sentence used in the application message and the join DM.
func GateAgeRule(minAge int) string {
	return fmt.Sprintf("You must be %d or older.", EffectiveMinAge(minAge))
}

// GatePanelText is the application message posted for new members.
// The deadline warning is only there when missing the deadline removes people.
func GatePanelText(minAge int, kicks bool) string {
	if !kicks {
		return "Answer the questions to finish joining the server. " + GateAgeRule(minAge)
	}
	return "Answer the questions to stay in the server. " + GateAgeRule(minAge) + " If the time runs out first, you will be removed."
}

// DefaultGateDM is the join message used when the server has not written one.
func DefaultGateDM(minAge int) string {
	return "Welcome to {server}. Finish the server application within {duration} or you will be removed. " + GateAgeRule(minAge)
}

// AgeRemovalReply is the form reply after an answer below the minimum.
func AgeRemovalReply(minAge int) string {
	return fmt.Sprintf("You were removed because you are under %d.", EffectiveMinAge(minAge))
}

// AgeRemovalLog is the log line for that removal. It names the minimum, not the answer.
func AgeRemovalLog(userID string, minAge int) string {
	return fmt.Sprintf("<@%s> was removed for being under %d.", userID, EffectiveMinAge(minAge))
}

const applicationRejectReason = "Application was not approved"

// ApplicationRejectReason is the case reason when a moderator rejects an application.
// It does not include the answers.
func ApplicationRejectReason() string {
	return applicationRejectReason
}

// ApplicationRejectLog is the log line for that rejection. It does not include the answers.
func ApplicationRejectLog(userID string) string {
	return fmt.Sprintf("<@%s> was removed because a moderator did not approve the application.", userID)
}

// GateReviewChannel picks where a finished application is posted.
// A review channel wins, then the log channel, then the server mod log.
func GateReviewChannel(reviewID, logID, modLogID string) string {
	for _, id := range []string{reviewID, logID, modLogID} {
		if ValidSnowflake(id) {
			return id
		}
	}
	return ""
}

// GateAnswer is one question and the member's answer, for the review post only.
type GateAnswer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// GateReviewCustomID is the approve or reject button id for one member.
func GateReviewCustomID(action, userID string) string {
	return "sb:gate:" + action + ":" + userID
}

// ParseGateReview reads an approve or reject button id.
func ParseGateReview(customID string) (action, userID string, ok bool) {
	const prefix = "sb:gate:"
	if !strings.HasPrefix(customID, prefix) {
		return "", "", false
	}
	action, userID, found := strings.Cut(customID[len(prefix):], ":")
	if !found || (action != "approve" && action != "reject") || !ValidSnowflake(userID) {
		return "", "", false
	}
	return action, userID, true
}

// CleanGateQuestions checks the admin-written questions that follow the age question.
func CleanGateQuestions(prompts []string) ([]string, error) {
	if len(prompts) > MaxGateQuestions {
		return nil, fmt.Errorf("you can add up to 4 questions besides age")
	}
	out := make([]string, 0, len(prompts))
	for _, prompt := range prompts {
		prompt = strings.TrimSpace(prompt)
		if prompt == "" {
			return nil, fmt.Errorf("every question needs text")
		}
		if utf8.RuneCountInString(prompt) > MaxGatePrompt {
			return nil, fmt.Errorf("questions can be 45 characters")
		}
		for _, r := range prompt {
			if unicode.IsControl(r) {
				return nil, fmt.Errorf("questions cannot include a line break")
			}
		}
		out = append(out, prompt)
	}
	return out, nil
}

const MaxGateRoles = 25

// CleanGateRoles checks the roles added and removed when a moderator approves an application.
func CleanGateRoles(assign, unassign []string) (add, remove []string, err error) {
	add, err = cleanGateRoleList(assign)
	if err != nil {
		return nil, nil, err
	}
	remove, err = cleanGateRoleList(unassign)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range add {
		if ContainsID(remove, id) {
			return nil, nil, fmt.Errorf("a role cannot be both added and removed")
		}
	}
	return add, remove, nil
}

func cleanGateRoleList(ids []string) ([]string, error) {
	if len(ids) > MaxGateRoles {
		return nil, fmt.Errorf("keep each role list to %d roles", MaxGateRoles)
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !ValidSnowflake(id) {
			return nil, fmt.Errorf("a role id is not valid")
		}
		if ContainsID(out, id) {
			continue
		}
		out = append(out, id)
	}
	return out, nil
}

// ExemptFromGate reports whether a member already holds a role spared from removal.
func ExemptFromGate(roles, exempt []string) bool {
	for _, id := range exempt {
		if ContainsID(roles, id) {
			return true
		}
	}
	return false
}

// ClassifyAge reports whether a whole-number answer is below minimum.
// ok is false when the answer is not a whole number.
func ClassifyAge(raw string, minimum int) (under bool, ok bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return false, false
	}
	if n < EffectiveMinAge(minimum) {
		return true, true
	}
	return false, true
}
