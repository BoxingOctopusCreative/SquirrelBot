package api

import (
	"errors"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/commandai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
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
	if utf8.RuneCountInString(body.Script) > domain.MaxCommandSource {
		return stop(fiber.StatusBadRequest, "The script in the editor is longer than 8000 characters.")
	}
	if len(body.RoleIDs) > commandai.MaxRoleNames {
		return stop(fiber.StatusBadRequest, "Choose at most 10 roles.")
	}
	guildID := c.Params("guildID")
	if !s.limits.allow(guildID, time.Now()) {
		return stop(fiber.StatusTooManyRequests, "The assistant is busy for this server. Try again in a few minutes.")
	}
	guild, err := s.store.GetGuild(c.UserContext(), guildID)
	if err != nil {
		return commandai.Model{}, body, commandai.Context{}, true, s.serverError(c, err, "Could not load this server.")
	}
	cx = commandai.Context{Prefix: guild.Prefix, GuildName: guild.Name, Script: body.Script}
	if len(body.RoleIDs) > 0 {
		_, _, roles, _, _ := s.guildMeta(guildID)
		wanted := map[string]bool{}
		for _, id := range body.RoleIDs {
			wanted[id] = true
		}
		for _, role := range roles {
			if wanted[role.ID] {
				cx.RoleNames = append(cx.RoleNames, role.Name)
			}
		}
	}
	return model, body, cx, false, nil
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

// assistantLimiter allows a fixed number of requests per server in a sliding window.
type assistantLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newAssistantLimiter() *assistantLimiter {
	return &assistantLimiter{hits: map[string][]time.Time{}}
}

func (l *assistantLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-assistantWindow)
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= assistantRequests {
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
