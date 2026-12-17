package discord

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestHandlerPanicIsLogged(t *testing.T) {
	var logs bytes.Buffer
	bot := &Bot{log: slog.New(slog.NewTextHandler(&logs, nil))}
	// handle keeps the handler's own func type, which discordgo's AddHandler switches on.
	var wrapped func(*discordgo.Session, *discordgo.MessageCreate) = handle(bot, "message",
		func(*discordgo.Session, *discordgo.MessageCreate) { panic("nil member") })
	wrapped(nil, &discordgo.MessageCreate{})
	if !strings.Contains(logs.String(), "message panic") || !strings.Contains(logs.String(), "nil member") {
		t.Fatalf("panic was not logged: %s", logs.String())
	}
}

func TestGoSafeRecovers(t *testing.T) {
	logged := make(chan string, 1)
	bot := &Bot{log: slog.New(chanHandler{logged})}
	bot.goSafe("job", func() { panic("job failed") })
	if msg := <-logged; msg != "job panic" {
		t.Fatalf("logged %q", msg)
	}
}

type chanHandler struct{ out chan<- string }

func (h chanHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h chanHandler) Handle(_ context.Context, r slog.Record) error {
	h.out <- r.Message
	return nil
}
func (h chanHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h chanHandler) WithGroup(string) slog.Handler      { return h }
