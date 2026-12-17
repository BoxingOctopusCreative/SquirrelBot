package script

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Lua runs in a short-lived copy of this binary. gopher-lua has no allocation limit, and
// one concatenation can ask for gigabytes inside a single VM instruction, so a time budget
// cannot stop it. The worker gets a hard address-space limit, and when a script runs out
// only the worker dies, not the bot and dashboard.
const (
	// workerEnv marks a process as a worker. The package init below serves the request
	// and exits before main or the test runner starts.
	workerEnv = "SQUIRRELBOT_LUA_WORKER"
	// workerHeadroom is the address space a worker may add after it starts.
	workerHeadroom = 256 << 20
	// workerTimeout covers starting the process as well as the Lua budget.
	workerTimeout = luaBudget + 3*time.Second
	maxWorkers    = 4
	maxWorkerIO   = 1 << 20
)

var (
	errScriptMemory = errors.New("the script used too much memory")
	errScriptTime   = errors.New("the script took too long")
	errNestedWorker = errors.New("a script cannot start another script")
)

// workers caps how many scripts run at once, so a burst of commands cannot fork without limit.
var workers = make(chan struct{}, maxWorkers)

type workerReply struct {
	Effects []Effect `json:"effects"`
	Error   string   `json:"error,omitempty"`
}

func init() {
	if os.Getenv(workerEnv) == "1" {
		os.Exit(serveWorker(os.Stdin, os.Stdout))
	}
}

// Run executes a command. Text commands return their stored body as a reply.
// Lua commands run in a worker process with no file, process, or package access.
func Run(ctx context.Context, in Input) ([]Effect, error) {
	if in.Kind != KindLua {
		if strings.TrimSpace(in.Source) == "" {
			return nil, nil
		}
		return []Effect{{Op: OpReply, Value: in.Source}}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if os.Getenv(workerEnv) != "" {
		return nil, errNestedWorker
	}
	select {
	case workers <- struct{}{}:
		defer func() { <-workers }()
	case <-ctx.Done():
		return nil, errScriptTime
	}
	return runWorker(ctx, in)
}

func runWorker(ctx context.Context, in Input) ([]Effect, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("start script: %w", err)
	}
	request, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, workerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = workerEnviron()
	cmd.Stdin = bytes.NewReader(request)
	stdout := &cappedBuffer{max: maxWorkerIO}
	stderr := &cappedBuffer{max: 4096}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, errScriptTime
	}
	if runErr != nil {
		if outOfMemory(stderr.String()) {
			return nil, errScriptMemory
		}
		return nil, fmt.Errorf("the script stopped unexpectedly: %w", runErr)
	}
	var reply workerReply
	if err := json.Unmarshal(stdout.Bytes(), &reply); err != nil {
		return nil, fmt.Errorf("read script result: %w", err)
	}
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	return reply.Effects, nil
}

// outOfMemory reads the Go runtime's last words when the address-space limit refused it.
// Race-detector builds, as in CI, report the refusal as an address space collision.
func outOfMemory(stderr string) bool {
	for _, sign := range []string{"out of memory", "cannot allocate memory", "address space collisions"} {
		if strings.Contains(stderr, sign) {
			return true
		}
	}
	return false
}

// workerEnviron is the whole environment a worker sees. It leaves out the bot's own,
// which holds the Discord token and database credentials.
func workerEnviron() []string {
	return []string{workerEnv + "=1"}
}

func serveWorker(stdin io.Reader, stdout io.Writer) int {
	limitWorkerMemory(workerHeadroom)
	var in Input
	if err := json.NewDecoder(io.LimitReader(stdin, maxWorkerIO)).Decode(&in); err != nil {
		fmt.Fprintln(os.Stderr, "read script request:", err)
		return 2
	}
	effects, err := runLua(context.Background(), in)
	reply := workerReply{Effects: effects}
	if err != nil {
		reply.Error = err.Error()
	}
	if err := json.NewEncoder(stdout).Encode(reply); err != nil {
		fmt.Fprintln(os.Stderr, "write script result:", err)
		return 2
	}
	return 0
}

// cappedBuffer keeps the first max bytes written and drops the rest.
type cappedBuffer struct {
	bytes.Buffer
	max int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.Len(); room > 0 {
		if len(p) > room {
			b.Buffer.Write(p[:room])
		} else {
			b.Buffer.Write(p)
		}
	}
	return len(p), nil
}
