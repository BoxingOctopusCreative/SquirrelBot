package api

import (
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/commandai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
	"github.com/gofiber/fiber/v2"
)

const (
	// Each request costs the operator money, so a server gets a modest budget.
	assistantWindow   = 10 * time.Minute
	assistantRequests = 30
)

type assistantRequest struct {
	Model    string              `json:"model"`
	Messages []commandai.Message `json:"messages"`
	Script   string              `json:"script"`
	RoleIDs  []string            `json:"roleIds"`
	// Command is the saved command being edited, if any.
	Command string `json:"command"`
	// TestArgs is what a test run pretends the member typed after the command name.
	TestArgs string `json:"testArgs"`
}

func (s *Server) assistantInfo(c *fiber.Ctx) error {
	if s.assistant == nil {
		return c.JSON(fiber.Map{"enabled": false, "models": []commandai.Model{}})
	}
	settings := s.assistant.Settings()
	return c.JSON(fiber.Map{
		"enabled":      true,
		"models":       settings.Models,
		"systemTokens": commandai.EstimateTokens(commandai.SystemPrompt(commandai.Context{})),
	})
}

func (s *Server) assistantChat(c *fiber.Ctx) error {
	model, body, cx, answered, err := s.assistantSetup(c, true)
	if answered {
		return err
	}
	reply, err := s.assistant.Chat(c.UserContext(), model, body.Messages, cx)
	if err != nil {
		return s.assistantFailed(c, err)
	}
	return c.JSON(reply)
}

func (s *Server) assistantCompact(c *fiber.Ctx) error {
	model, body, cx, answered, err := s.assistantSetup(c, false)
	if answered {
		return err
	}
	out, err := s.assistant.Compact(c.UserContext(), model, body.Messages, cx)
	if err != nil {
		return s.assistantFailed(c, err)
	}
	return c.JSON(out)
}

// assistantSetup reads and checks a request. When answered is true it has already
// written the error response, and the handler returns err as it is.
func (s *Server) assistantSetup(c *fiber.Ctx, endsWithUser bool) (model commandai.Model, body assistantRequest, cx commandai.Context, answered bool, err error) {
	stop := func(status int, message string) (commandai.Model, assistantRequest, commandai.Context, bool, error) {
		return commandai.Model{}, body, commandai.Context{}, true, fail(c, status, message)
	}
	if s.assistant == nil {
		return stop(fiber.StatusServiceUnavailable, "The script assistant is not set up on this bot.")
	}
	if err := c.BodyParser(&body); err != nil {
		return stop(fiber.StatusBadRequest, "Could not read that request.")
	}
	model, ok := s.assistant.Settings().Find(body.Model)
	if !ok {
		return stop(fiber.StatusBadRequest, "Pick one of the listed models.")
	}
	if err := commandai.ValidateHistory(body.Messages, endsWithUser); err != nil {
		return stop(fiber.StatusBadRequest, err.Error())
	}
	if message := checkAssistantBody(&body); message != "" {
		return stop(fiber.StatusBadRequest, message)
	}
	guildID := c.Params("guildID")
	if !s.limits.allow(guildID, time.Now()) {
		return stop(fiber.StatusTooManyRequests, "The assistant is busy for this server. Try again in a few minutes.")
	}
	cx, test, err := s.assistantContext(c, body)
	if err != nil {
		return commandai.Model{}, body, commandai.Context{}, true, s.serverError(c, err, "Could not load this server.")
	}
	// Chat answers get a fresh check and test run of the editor script; compaction does not need one.
	if endsWithUser && strings.TrimSpace(body.Script) != "" {
		diagnosis := commandai.Diagnose(c.UserContext(), body.Script, test)
		cx.Diagnosis = &diagnosis
	}
	return model, body, cx, false, nil
}

// assistantDiagnose checks the editor script and runs it once with sample input,
// without asking a model. The dashboard shows it when an admin edits a command.
func (s *Server) assistantDiagnose(c *fiber.Ctx) error {
	var body assistantRequest
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if message := checkAssistantBody(&body); message != "" {
		return fail(c, fiber.StatusBadRequest, message)
	}
	if strings.TrimSpace(body.Script) == "" {
		return fail(c, fiber.StatusBadRequest, "Write a script to test.")
	}
	// Test runs share the worker pool with live commands, so they get their own budget.
	if !s.limits.allow(c.Params("guildID")+":test", time.Now()) {
		return fail(c, fiber.StatusTooManyRequests, "Too many test runs. Try again in a few minutes.")
	}
	_, test, err := s.assistantContext(c, body)
	if err != nil {
		return s.serverError(c, err, "Could not load this server.")
	}
	return c.JSON(commandai.Diagnose(c.UserContext(), body.Script, test))
}

func checkAssistantBody(body *assistantRequest) string {
	body.Command = strings.ToLower(strings.TrimSpace(body.Command))
	body.TestArgs = strings.TrimSpace(body.TestArgs)
	if utf8.RuneCountInString(body.Script) > domain.MaxCommandSource {
		return "The script in the editor is longer than 8000 characters."
	}
	if len(body.RoleIDs) > commandai.MaxRoleNames {
		return "Choose at most 10 roles."
	}
	if body.Command != "" && !domain.ValidCommandName(body.Command) {
		return "Command names use lowercase letters, numbers, _ or -."
	}
	if utf8.RuneCountInString(body.TestArgs) > commandai.MaxTestArgsRunes {
		return "Test arguments must be 300 characters or fewer."
	}
	return ""
}

// assistantContext gathers what the model and a test run should know about the server.
func (s *Server) assistantContext(c *fiber.Ctx, body assistantRequest) (commandai.Context, commandai.TestInput, error) {
	guildID := c.Params("guildID")
	guild, err := s.store.GetGuild(c.UserContext(), guildID)
	if err != nil {
		return commandai.Context{}, commandai.TestInput{}, err
	}
	cx := commandai.Context{Prefix: guild.Prefix, GuildName: guild.Name, Script: body.Script, CommandName: body.Command}
	test := commandai.TestInput{Prefix: guild.Prefix, GuildID: guildID, GuildName: guild.Name, Args: body.TestArgs}
	if len(body.RoleIDs) > 0 {
		_, _, roles, _, _ := s.guildMeta(guildID)
		wanted := map[string]bool{}
		for _, id := range body.RoleIDs {
			wanted[id] = true
		}
		for _, role := range roles {
			if wanted[role.ID] {
				cx.RoleNames = append(cx.RoleNames, role.Name)
				test.Roles = append(test.Roles, script.Role{ID: role.ID, Name: role.Name})
			}
		}
	}
	return cx, test, nil
}

func (s *Server) assistantFailed(c *fiber.Ctx, err error) error {
	if s.log != nil {
		s.log.Warn("command assistant", "guild", c.Params("guildID"), "err", err)
	}
	if errors.Is(err, commandai.ErrUpstream) {
		return fail(c, fiber.StatusBadGateway, "The model did not answer. Try again, or pick another model.")
	}
	return fail(c, fiber.StatusBadGateway, "The assistant could not answer.")
}

// requestLimiter allows a fixed number of requests per key in a sliding window.
type requestLimiter struct {
	max    int
	window time.Duration
	mu     sync.Mutex
	hits   map[string][]time.Time
}

func newRequestLimiter(max int, window time.Duration) *requestLimiter {
	return &requestLimiter{max: max, window: window, hits: map[string][]time.Time{}}
}

func (l *requestLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	if len(l.hits) > 10000 {
		for k, times := range l.hits {
			if len(times) == 0 || !times[len(times)-1].After(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	return true
}
