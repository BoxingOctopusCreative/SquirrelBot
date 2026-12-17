package domain

import (
	"errors"
	"fmt"
	"testing"
)

func TestKindOf(t *testing.T) {
	if KindOf(Invalid("x")) != KindInvalid || KindOf(Internal("x")) != KindInternal || KindOf(Upstream("x")) != KindUpstream {
		t.Fatal("kinds")
	}
	if KindOf(fmt.Errorf("wrapped: %w", Upstream("x"))) != KindUpstream {
		t.Fatal("a wrapped error keeps its kind")
	}
	if KindOf(errors.New("x")) != KindUnknown || KindOf(nil) != KindUnknown {
		t.Fatal("plain errors have no kind")
	}
	if Invalid("Choose a panel channel.").Error() != "Choose a panel channel." {
		t.Fatal("the message is unchanged")
	}
}
