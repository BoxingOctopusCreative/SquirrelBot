package discord

import (
	"bytes"
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestSlowJobDoesNotHoldTheOthers(t *testing.T) {
	bot := &Bot{log: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))}
	bot.SetReady(true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	release := make(chan struct{})
	var fast, panicky atomic.Int32
	jobs := []scheduledJob{
		{"stuck", func(context.Context) { <-release }},
		{"panics", func(context.Context) { panicky.Add(1); panic("bad row") }},
		{"fast", func(context.Context) { fast.Add(1) }},
	}
	done := make(chan struct{})
	go func() { bot.runJobs(ctx, jobs, 5*time.Millisecond); close(done) }()

	deadline := time.Now().Add(2 * time.Second)
	for fast.Load() < 3 || panicky.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("fast ran %d times and the panicking job %d times while another job was stuck", fast.Load(), panicky.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the scheduler did not stop with its context")
	}
}

func TestJobsWaitForTheGateway(t *testing.T) {
	bot := &Bot{log: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	var ran atomic.Int32
	bot.runJobs(ctx, []scheduledJob{{"job", func(context.Context) { ran.Add(1) }}}, 5*time.Millisecond)
	if ran.Load() != 0 {
		t.Fatalf("a job ran %d times before the gateway was ready", ran.Load())
	}
}
