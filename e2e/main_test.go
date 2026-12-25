//go:build e2e

package e2e_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
)

var stack *harness.Stack

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	st, err := harness.Start(ctx, harness.Options{AgentClientHTTP: agentDocuments})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	stack = st
	code := m.Run()
	st.Close()
	os.Exit(code)
}

// newGuild gives the test a guild of its own, so nothing another test saved
// can change what this one sees.
func newGuild(t *testing.T) *harness.Guild {
	t.Helper()
	g, err := stack.NewGuild(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return g
}
