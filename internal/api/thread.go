package api

import (
	"errors"
	"sort"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) threadCleanups(c *fiber.Ctx) error {
	guild, err := s.store.GetGuild(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load thread cleanup.")
	}
	items, err := s.store.ListThreadCleanups(c.UserContext(), guild.ID)
	if err != nil {
		return s.serverError(c, err, "Could not load thread cleanup.")
	}
	rules := make([]fiber.Map, 0, len(items))
	for _, item := range items {
		rules = append(rules, viewThreadCleanup(item, guild.ThreadCleanupEnabled))
	}
	return c.JSON(fiber.Map{"enabled": guild.ThreadCleanupEnabled, "rules": rules, "channels": s.threadChannels(guild.ID)})
}

// threadChannels lists the channels that can hold threads. The shared channel list leaves out
// forum and media channels, since the bot can't post a plain message in one.
func (s *Server) threadChannels(guildID string) []channelDTO {
	out := []channelDTO{}
	if s.requireBot() != nil {
		return out
	}
	channels, err := s.bot.Session().GuildChannels(guildID)
	if err != nil {
		s.log.Warn("thread channels", "guild", guildID, "err", err)
		return out
	}
	for _, channel := range channels {
		if domain.ThreadParentAllowed(int(channel.Type)) {
			out = append(out, channelDTO{ID: channel.ID, Name: channel.Name, Type: int(channel.Type)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Server) putThreadCleanupEnabled(c *fiber.Ctx) error {
	if !flagPresent(c.Body(), "enabled") {
		return fail(c, fiber.StatusBadRequest, "Choose on or off.")
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if err := s.store.SetThreadCleanupEnabled(c.UserContext(), c.Params("guildID"), body.Enabled); err != nil {
		return s.serverError(c, err, "Could not save that setting.")
	}
	return c.JSON(fiber.Map{"enabled": body.Enabled})
}

func (s *Server) saveThreadCleanup(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	var body struct {
		ChannelID string `json:"channelId"`
		Idle      string `json:"idle"`
		Action    string `json:"action"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	idle, err := domain.ParseThreadIdle(body.Idle)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	action, err := domain.ParseThreadAction(body.Action)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	guildID := c.Params("guildID")
	saved, err := s.bot.SaveThreadCleanup(c.UserContext(), guildID, body.ChannelID, action, idle)
	if domain.KindOf(err) == domain.KindInvalid {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err != nil {
		return s.serverError(c, err, "Could not save that rule.")
	}
	guild, err := s.store.GetGuild(c.UserContext(), guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load thread cleanup.")
	}
	return c.JSON(viewThreadCleanup(saved, guild.ThreadCleanupEnabled))
}

func (s *Server) deleteThreadCleanup(c *fiber.Ctx) error {
	err := s.store.DeleteThreadCleanup(c.UserContext(), c.Params("guildID"), c.Params("channelID"))
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "That channel has no thread cleanup rule.")
	}
	if err != nil {
		return s.serverError(c, err, "Could not remove that rule.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func viewThreadCleanup(item store.ThreadCleanup, enabled bool) fiber.Map {
	state := "active"
	if item.Status == "missing" {
		state = "missing"
	} else if !enabled {
		state = "paused"
	}
	idle := time.Duration(item.IdleSeconds) * time.Second
	return fiber.Map{
		"channelId":   item.ChannelID,
		"action":      item.Action,
		"idle":        domain.FormatDuration(idle),
		"idleSeconds": item.IdleSeconds,
		"idleLabel":   domain.ThreadIdleLabel(idle),
		"state":       state,
		"nextSweepAt": item.NextSweepAt,
		"lastSweepAt": item.LastSweepAt,
		"handled":     item.HandledTotal,
		"error":       item.Error,
	}
}
