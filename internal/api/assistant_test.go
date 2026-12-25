package api

import (
	"testing"
	"time"
)

func TestAssistantLimiter(t *testing.T) {
	l := newRequestLimiter(assistantRequests, assistantWindow)
	now := time.Now()
	for i := 0; i < assistantRequests; i++ {
		if !l.allow("g", now) {
			t.Fatalf("request %d should pass", i)
		}
	}
	if l.allow("g", now) {
		t.Fatal("the budget should be spent")
	}
	if !l.allow("other", now) {
		t.Fatal("another server has its own budget")
	}
	if !l.allow("g", now.Add(assistantWindow+time.Second)) {
		t.Fatal("the window should slide")
	}
}
