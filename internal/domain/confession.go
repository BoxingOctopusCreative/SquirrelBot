package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxConfession         = 1500
	MaxPendingConfessions = 3
	MaxConfessionRooms    = 25
	MaxConfessionRoomName = 80
	ConfessionPending     = "pending"
	ConfessionApproved    = "approved"
	ConfessionRejected    = "rejected"
)

var confessionBroadcast = regexp.MustCompile(`(?i)@(everyone|here)`)

// CleanConfession trims a confession and blocks pings that would highlight the whole server.
// ErrEmptyConfession is CleanConfession's answer to a blank confession.
var ErrEmptyConfession = errors.New("write a confession")

func CleanConfession(text string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var b strings.Builder
	for _, r := range text {
		switch r {
		case '\n', '\t':
			b.WriteRune(r)
		case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
			continue
		default:
			if unicode.IsControl(r) {
				continue
			}
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	out = confessionBroadcast.ReplaceAllString(out, "@ $1")
	if out == "" {
		return "", ErrEmptyConfession
	}
	if utf8.RuneCountInString(out) > MaxConfession {
		return "", fmt.Errorf("a confession can be %d characters", MaxConfession)
	}
	return out, nil
}

// CleanPoll turns a question and one choice per line into the text moderators review.
func CleanPoll(question, options string) (string, error) {
	question = strings.TrimSpace(question)
	if question == "" {
		return "", fmt.Errorf("write a question")
	}
	if utf8.RuneCountInString(question) > 300 {
		return "", fmt.Errorf("a question can be 300 characters")
	}
	question, err := CleanConfession(question)
	if err != nil {
		return "", err
	}
	var lines []string
	for _, line := range strings.Split(options, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > 80 {
			return "", fmt.Errorf("each choice can be 80 characters")
		}
		lines = append(lines, line)
	}
	if len(lines) < 2 {
		return "", fmt.Errorf("add at least two choices")
	}
	if len(lines) > 10 {
		return "", fmt.Errorf("a poll can have 10 choices")
	}
	var b strings.Builder
	b.WriteString(question)
	for _, line := range lines {
		b.WriteString("\n- ")
		b.WriteString(line)
	}
	return CleanConfession(b.String())
}

// CleanConfessionRoomName trims a confession room name and enforces its length.
func CleanConfessionRoomName(name string) (string, error) {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsControl(r) {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if out == "" {
		return "", fmt.Errorf("give the confession room a name")
	}
	if utf8.RuneCountInString(out) > MaxConfessionRoomName {
		return "", fmt.Errorf("a confession room name can be %d characters", MaxConfessionRoomName)
	}
	return out, nil
}

// ValidateConfessionChannels checks the review channel, the public channel, and the log channel.
func ValidateConfessionChannels(reviewID, publicID, logID string) error {
	if !OptionalSnowflake(reviewID) {
		return fmt.Errorf("the review channel is not a valid id")
	}
	if !OptionalSnowflake(publicID) {
		return fmt.Errorf("the confessions channel is not a valid id")
	}
	if !OptionalSnowflake(logID) {
		return fmt.Errorf("the log channel is not a valid id")
	}
	if reviewID != "" && reviewID == publicID {
		return fmt.Errorf("use a different channel for review and for posted confessions")
	}
	if logID != "" && (logID == reviewID || logID == publicID) {
		return fmt.Errorf("use a different channel for the confession log")
	}
	return nil
}

// ConfessionCustomID is the button id for one confession decision.
func ConfessionCustomID(action string, id int64) string {
	return fmt.Sprintf("sb:confess:%s:%d", action, id)
}

// ParseConfessionAction reads an approve or reject button id.
func ParseConfessionAction(customID string) (action string, id int64, ok bool) {
	const prefix = "sb:confess:"
	if !strings.HasPrefix(customID, prefix) {
		return "", 0, false
	}
	action, raw, found := strings.Cut(customID[len(prefix):], ":")
	if !found || (action != "approve" && action != "reject") {
		return "", 0, false
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 || strings.TrimSpace(raw) != raw {
		return "", 0, false
	}
	return action, n, true
}
