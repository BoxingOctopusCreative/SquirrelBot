package script

import (
	"context"
	"errors"
	"os"
	goruntime "runtime"
	"strings"
	"testing"
)

// Each line multiplies the string by 40 in one VM instruction, which no time budget can
// interrupt: the fourth line asks for about 640 MiB and the fifth for 25 GiB.
const concatBomb = `local s = ("x"):rep(1000)
s = s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s
s = s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s
s = s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s
s = s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s..s
return "done"`

func TestRunawayMemoryStaysOutOfTheBot(t *testing.T) {
	for name, source := range map[string]string{
		// Under load the Lua time budget can stop this one first. Either way it ends in the worker.
		"concat": concatBomb,
		"rep":    `return ("x"):rep(2^31)`,
	} {
		t.Run(name, func(t *testing.T) {
			var before, after goruntime.MemStats
			goruntime.ReadMemStats(&before)
			_, err := Run(context.Background(), Input{Kind: KindLua, Source: source})
			goruntime.ReadMemStats(&after)
			if err == nil {
				t.Fatal("the script should fail")
			}
			if grew := after.TotalAlloc - before.TotalAlloc; grew > 32<<20 {
				t.Fatalf("the calling process allocated %d MiB", grew>>20)
			}
		})
	}
}

func TestWorkerMemoryLimit(t *testing.T) {
	// One allocation, with no instruction boundary for the time budget to stop at.
	_, err := Run(context.Background(), Input{Kind: KindLua, Source: `return ("x"):rep(2^31)`})
	if !errors.Is(err, errScriptMemory) {
		t.Fatalf("want %v, got %v", errScriptMemory, err)
	}
	if ErrorText(err) != "the script used too much memory" {
		t.Fatalf("admin text %q", ErrorText(err))
	}
}

func TestOrdinaryScriptsStillFitTheWorker(t *testing.T) {
	// A few MiB of honest work stays well inside the worker's allowance.
	effects, err := Run(context.Background(), Input{Kind: KindLua, Source: `
		local s = string.rep("ab", 1000000)
		return tostring(#(s .. s))`})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 1 || effects[0].Value != "4000000" {
		t.Fatalf("effects %+v", effects)
	}
}

func TestWorkerDoesNotInheritTheEnvironment(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "secret")
	for _, entry := range workerEnviron() {
		if strings.Contains(entry, "secret") || strings.HasPrefix(entry, "DISCORD_TOKEN=") {
			t.Fatalf("worker environment carries %q", entry)
		}
	}
	if len(os.Environ()) == 0 {
		t.Fatal("test setup")
	}
}

func TestWorkerCannotStartAnotherWorker(t *testing.T) {
	t.Setenv(workerEnv, "1")
	if _, err := Run(context.Background(), Input{Kind: KindLua, Source: `return "hi"`}); err == nil {
		t.Fatal("a worker must not start another worker")
	}
}
