package domain

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestGateTiming(t *testing.T) {
	joined := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	deadline := GateDeadline(joined, 24*time.Hour)
	if !deadline.Equal(joined.Add(24 * time.Hour)) {
		t.Fatalf("deadline %s", deadline)
	}
	warnBefore := time.Hour
	early := joined.Add(22 * time.Hour)
	if GateShouldWarn(early, deadline, warnBefore, false) {
		t.Fatal("too early to warn")
	}
	inside := joined.Add(23*time.Hour + 5*time.Minute)
	if !GateShouldWarn(inside, deadline, warnBefore, false) {
		t.Fatal("expected a warning")
	}
	if GateShouldWarn(inside, deadline, warnBefore, true) {
		t.Fatal("already warned")
	}
	if GateShouldKick(inside, deadline) {
		t.Fatal("not due for a kick")
	}
	if !GateShouldKick(deadline, deadline) {
		t.Fatal("kick at the deadline")
	}
}

func TestGatePanelText(t *testing.T) {
	text := GatePanelText(DefaultMinAge, true)
	if !strings.Contains(text, "18 or older") {
		t.Fatalf("age rule missing: %s", text)
	}
	if !strings.Contains(text, "you will be removed") {
		t.Fatalf("deadline warning missing with kicks on: %s", text)
	}
	if quiet := GatePanelText(DefaultMinAge, false); strings.Contains(quiet, "removed") || strings.Contains(quiet, "time runs out") || !strings.Contains(quiet, "18 or older") {
		t.Fatalf("kicks off should not threaten removal: %s", quiet)
	}
	if !strings.Contains(GatePanelText(21, true), "21 or older") {
		t.Fatal("panel should use the saved minimum")
	}
	if !strings.Contains(DefaultGateDM(16), "16 or older") {
		t.Fatal("join message should use the saved minimum")
	}
	if AgeRemovalReply(0) != "You were removed because you are under 18." {
		t.Fatal("a missing minimum stays at 18")
	}
}

func TestValidateMinAge(t *testing.T) {
	if err := ValidateMinAge(18); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMinAge(13); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMinAge(120); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMinAge(12); err == nil {
		t.Fatal("12 is below Discord's minimum")
	}
	if err := ValidateMinAge(121); err == nil {
		t.Fatal("121 is above the limit")
	}
}

func TestCleanGateQuestions(t *testing.T) {
	got, err := CleanGateQuestions([]string{"  Where did you join from?  "})
	if err != nil || len(got) != 1 || got[0] != "Where did you join from?" {
		t.Fatalf("got %#v err %v", got, err)
	}
	if _, err := CleanGateQuestions([]string{"", "ok"}); err == nil {
		t.Fatal("blank question")
	}
	if _, err := CleanGateQuestions([]string{"one", "two", "three", "four", "five"}); err == nil {
		t.Fatal("too many questions")
	}
}

func TestCleanGateRoles(t *testing.T) {
	const (
		member = "888888888888888881"
		guest  = "888888888888888882"
	)
	add, remove, err := CleanGateRoles([]string{member, member}, []string{guest})
	if err != nil || len(add) != 1 || add[0] != member || len(remove) != 1 || remove[0] != guest {
		t.Fatalf("add %#v remove %#v err %v", add, remove, err)
	}
	add, remove, err = CleanGateRoles(nil, nil)
	if err != nil || len(add) != 0 || len(remove) != 0 {
		t.Fatalf("empty %#v %#v %v", add, remove, err)
	}
	if _, _, err = CleanGateRoles([]string{member}, []string{member}); err == nil {
		t.Fatal("the same role cannot be added and removed")
	}
	if _, _, err = CleanGateRoles([]string{"nope"}, nil); err == nil {
		t.Fatal("a role id must be a snowflake")
	}
	tooMany := make([]string, MaxGateRoles+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("%017d", i+1)
	}
	if _, _, err = CleanGateRoles(tooMany, nil); err == nil {
		t.Fatal("too many roles")
	}
}

func TestExemptFromGate(t *testing.T) {
	if !ExemptFromGate([]string{"member", "old"}, []string{"old"}) {
		t.Fatal("a held role is exempt")
	}
	if ExemptFromGate([]string{"member"}, []string{"old"}) {
		t.Fatal("a missing role is not exempt")
	}
	if ExemptFromGate(nil, []string{"old"}) {
		t.Fatal("no roles is not exempt")
	}
}

func TestClassifyAge(t *testing.T) {
	under, ok := ClassifyAge(" 17 ", DefaultMinAge)
	if !ok || !under {
		t.Fatal("17 should be underage")
	}
	under, ok = ClassifyAge("18", DefaultMinAge)
	if !ok || under {
		t.Fatal("18 should pass")
	}
	under, ok = ClassifyAge("20", 21)
	if !ok || !under {
		t.Fatal("20 should be under a minimum of 21")
	}
	under, ok = ClassifyAge("21", 21)
	if !ok || under {
		t.Fatal("21 should pass a minimum of 21")
	}
	under, ok = ClassifyAge("0", DefaultMinAge)
	if !ok || !under {
		t.Fatal("0 should be underage")
	}
	if _, ok = ClassifyAge("18 years", DefaultMinAge); ok {
		t.Fatal("words are not a whole number")
	}
	if _, ok = ClassifyAge("", DefaultMinAge); ok {
		t.Fatal("blank is not a whole number")
	}
}

func TestGateReviewChannel(t *testing.T) {
	review := "1570661307189821511"
	logID := "1563281543068131528"
	modLog := "1563178519314567330"
	if got := GateReviewChannel(review, logID, modLog); got != review {
		t.Fatalf("review channel %s", got)
	}
	if got := GateReviewChannel("", logID, modLog); got != logID {
		t.Fatalf("log fallback %s", got)
	}
	if got := GateReviewChannel("nope", "", modLog); got != modLog {
		t.Fatalf("mod log fallback %s", got)
	}
	if got := GateReviewChannel("", "", ""); got != "" {
		t.Fatalf("empty %q", got)
	}
}

func TestParseGateReview(t *testing.T) {
	userID := "1570661307189821511"
	action, got, ok := ParseGateReview(GateReviewCustomID("approve", userID))
	if !ok || action != "approve" || got != userID {
		t.Fatalf("approve %q %q %v", action, got, ok)
	}
	action, _, ok = ParseGateReview(GateReviewCustomID("reject", userID))
	if !ok || action != "reject" {
		t.Fatal("reject")
	}
	if _, _, ok = ParseGateReview("sb:verify"); ok {
		t.Fatal("the answer button is not a review")
	}
	if _, _, ok = ParseGateReview(GateReviewCustomID("hold", userID)); ok {
		t.Fatal("unknown action")
	}
	if reason := ApplicationRejectReason(); strings.Contains(reason, "17") || reason == "" {
		t.Fatalf("reason %q", reason)
	}
	if log := ApplicationRejectLog(userID); !strings.Contains(log, userID) || strings.Contains(log, "Where did you find us") {
		t.Fatalf("log %s", log)
	}
}
