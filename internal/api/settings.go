package api

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/automodai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) patchSettings(c *fiber.Ctx) error {
	var body store.Guild
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	body.ID = c.Params("guildID")
	if !optionalID(body.ModLogChannelID) || !optionalID(body.ModRoleID) || !optionalID(body.AdminRoleID) || !optionalID(body.WelcomeChannelID) || !optionalID(body.LeaveChannelID) || !optionalID(body.AutoroleID) {
		return fail(c, fiber.StatusBadRequest, "One of those Discord ids is not valid.")
	}
	if !domain.ValidPrefix(body.Prefix) {
		return fail(c, fiber.StatusBadRequest, "Prefix must be 1 to 5 characters and cannot contain a space or slash.")
	}
	body.WelcomeMessage = strings.TrimSpace(body.WelcomeMessage)
	body.LeaveMessage = strings.TrimSpace(body.LeaveMessage)
	if len(body.WelcomeMessage) > domain.MaxWelcome {
		return fail(c, fiber.StatusBadRequest, "Welcome message is too long.")
	}
	if len(body.LeaveMessage) > domain.MaxWelcome {
		return fail(c, fiber.StatusBadRequest, "Leave message is too long.")
	}
	existing, err := s.store.GetGuild(c.UserContext(), body.ID)
	if err != nil {
		return s.serverError(c, err, "Could not save settings.")
	}
	// The bot's mod and admin roles unlock its moderation commands and firecall,
	// so only Manage Server may move them, like the dashboard manager roles.
	trusted := append(changedID(body.ModRoleID, existing.ModRoleID), changedID(body.AdminRoleID, existing.AdminRoleID)...)
	if (body.ModRoleID != existing.ModRoleID || body.AdminRoleID != existing.AdminRoleID) && !canManageServer(c) {
		return fail(c, fiber.StatusForbidden, "You need Manage Server to choose the bot's mod and admin roles.")
	}
	if err := s.requireRolesBelow(c, append(trusted, changedID(body.AutoroleID, existing.AutoroleID)...)...); err != nil {
		return failWith(c, err)
	}
	body.WelcomeEnabled = flagOr(c.Body(), "welcomeEnabled", existing.WelcomeEnabled)
	if err := s.store.UpdateGuildSettings(c.UserContext(), body); err != nil {
		return s.serverError(c, err, "Could not save settings.")
	}
	updated, err := s.store.GetGuild(c.UserContext(), body.ID)
	if err != nil {
		return s.serverError(c, err, "Could not save settings.")
	}
	return c.JSON(updated)
}

func (s *Server) cases(c *fiber.Ctx) error {
	items, err := s.store.ListCases(c.UserContext(), c.Params("guildID"), 50)
	if err != nil {
		return s.serverError(c, err, "Could not load cases.")
	}
	return c.JSON(fiber.Map{"cases": items})
}

func (s *Server) putAutomod(c *fiber.Ctx) error {
	var cfg store.Automod
	if err := c.BodyParser(&cfg); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	cfg.GuildID = c.Params("guildID")
	switch cfg.Action {
	case "delete", "warn", "timeout", "kick":
	default:
		return fail(c, fiber.StatusBadRequest, "Choose what automod should do.")
	}
	if cfg.MentionLimit < 0 || cfg.MentionLimit > 50 || cfg.CapsPercent < 0 || cfg.CapsPercent > 100 || cfg.CapsMinLength < 0 || cfg.CapsMinLength > 200 {
		return fail(c, fiber.StatusBadRequest, "Check the mention and caps limits.")
	}
	if cfg.TimeoutSeconds < 60 || cfg.TimeoutSeconds > int(domain.MaxDiscordTimeout.Seconds()) {
		return fail(c, fiber.StatusBadRequest, "Automod timeouts must be between 1 minute and 28 days.")
	}
	if cfg.AIEnabled && !s.automodAIEnabled() {
		return fail(c, fiber.StatusBadRequest, "AI-augmented auto-moderation is not configured on this bot.")
	}
	words := make([]string, 0, len(cfg.BadWords))
	for _, word := range cfg.BadWords {
		word = strings.ToLower(strings.TrimSpace(word))
		if word == "" {
			continue
		}
		if len(word) > domain.MaxBadWordLen || strings.ContainsAny(word, "\n\t") {
			return fail(c, fiber.StatusBadRequest, "Each blocked word must be 40 characters or fewer.")
		}
		words = append(words, word)
	}
	if len(words) > domain.MaxBadWords {
		return fail(c, fiber.StatusBadRequest, "Keep the blocked word list to 100 entries.")
	}
	cfg.BadWords = words
	categories, err := automodai.CleanIgnored(cfg.IgnoredAICategories)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "Choose a category the moderation model uses.")
	}
	cfg.IgnoredAICategories = categories
	if !idList(cfg.IgnoredChannelIDs, 50) || !idList(cfg.IgnoredRoleIDs, 50) {
		return fail(c, fiber.StatusBadRequest, "Ignored channels or roles contain an invalid id.")
	}
	if err := s.store.SaveAutomod(c.UserContext(), cfg); err != nil {
		return s.serverError(c, err, "Could not save automod.")
	}
	saved, err := s.store.GetAutomod(c.UserContext(), cfg.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save automod.")
	}
	return c.JSON(saved)
}

func (s *Server) putLogging(c *fiber.Ctx) error {
	var cfg store.LogConfig
	if err := c.BodyParser(&cfg); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	cfg.GuildID = c.Params("guildID")
	if !optionalID(cfg.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Choose a log channel.")
	}
	existing, err := s.store.GetLogConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save logging.")
	}
	cfg.Enabled = flagOr(c.Body(), "enabled", existing.Enabled)
	if err := s.store.SaveLogConfig(c.UserContext(), cfg); err != nil {
		return s.serverError(c, err, "Could not save logging.")
	}
	saved, err := s.store.GetLogConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save logging.")
	}
	return c.JSON(saved)
}

func (s *Server) putStarboard(c *fiber.Ctx) error {
	var board store.Starboard
	if err := c.BodyParser(&board); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	board.GuildID = c.Params("guildID")
	if board.IgnoredChannelIDs == nil {
		board.IgnoredChannelIDs = []string{}
	}
	emoji, err := domain.CleanStarEmoji(board.Emoji)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	board.Emoji = emoji
	if err := domain.ValidateStarboard(board.Enabled, board.ChannelID, board.Emoji, board.Threshold, board.IgnoredChannelIDs); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.store.SaveStarboard(c.UserContext(), board); err != nil {
		return s.serverError(c, err, "Could not save the starboard.")
	}
	saved, err := s.store.GetStarboard(c.UserContext(), board.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save the starboard.")
	}
	return c.JSON(saved)
}

func (s *Server) putAnnouncementsEnabled(c *fiber.Ctx) error {
	return s.putGuildFlag(c, s.store.SetAnnouncementsEnabled)
}

func (s *Server) putReactionsEnabled(c *fiber.Ctx) error {
	return s.putGuildFlag(c, s.store.SetReactionsEnabled)
}

func (s *Server) putGuildFlag(c *fiber.Ctx, save func(context.Context, string, bool) error) error {
	if !flagPresent(c.Body(), "enabled") {
		return fail(c, fiber.StatusBadRequest, "Choose on or off.")
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if err := save(c.UserContext(), c.Params("guildID"), body.Enabled); err != nil {
		return s.serverError(c, err, "Could not save that setting.")
	}
	return c.JSON(fiber.Map{"enabled": body.Enabled})
}

func flagPresent(raw []byte, key string) bool {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return false
	}
	value, ok := body[key]
	return ok && len(value) > 0 && string(value) != "null"
}

func flagOr(raw []byte, key string, fallback bool) bool {
	if !flagPresent(raw, key) {
		return fallback
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return fallback
	}
	var on bool
	if err := json.Unmarshal(body[key], &on); err != nil {
		return fallback
	}
	return on
}
