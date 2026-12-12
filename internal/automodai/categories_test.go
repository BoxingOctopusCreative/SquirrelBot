package automodai

import "testing"

func TestIgnoredLeavesAFullySkippedVerdict(t *testing.T) {
	skipped := []string{"Politically Sensitive Topics", "Copyright Violation"}
	if !Ignored([]string{"politically sensitive topics"}, skipped) {
		t.Fatal("a single ignored category should be left up")
	}
	if Ignored([]string{"Politically Sensitive Topics", "Violent"}, skipped) {
		t.Fatal("one category that is not ignored should still be removed")
	}
	if Ignored(nil, skipped) {
		t.Fatal("an unsafe verdict with no category should still be removed")
	}
	if !Ignored([]string{"PII"}, []string{"Personally Identifiable Information"}) {
		t.Fatal("the long PII name is the same category")
	}
	if !Ignored([]string{"Personally Identifiable Information"}, []string{"PII"}) {
		t.Fatal("PII should match the long model name")
	}
}

func TestCleanIgnoredRejectsAnUnknownCategory(t *testing.T) {
	got, err := CleanIgnored([]string{" Copyright Violation ", "copyright violation", ""})
	if err != nil || len(got) != 1 || got[0] != "Copyright Violation" {
		t.Fatalf("got %#v %v", got, err)
	}
	if _, err := CleanIgnored([]string{"Not a category"}); err == nil {
		t.Fatal("unknown category should be rejected")
	}
}
