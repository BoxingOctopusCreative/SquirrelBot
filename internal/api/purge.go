package api

import (
	"errors"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

const purgePreviewRuns = 3

func (s *Server) previewPurge(c *fiber.Ctx) error {
	interval, err := domain.ParsePurgeInterval("", c.Query("cron"))
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	first := domain.NextPurgeRun("", interval.Cron, interval.Seconds, time.Now())
	return c.JSON(fiber.Map{"upcoming": domain.UpcomingPurgeRuns("", interval.Cron, interval.Seconds, first, purgePreviewRuns)})
}

func (s *Server) purges(c *fiber.Ctx) error {
	guild, err := s.store.GetGuild(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load timed purge.")
	}
	items, err := s.store.ListChannelPurges(c.UserContext(), guild.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load timed purge.")
	}
	schedules := make([]fiber.Map, 0, len(items))
	for _, item := range items {
		schedules = append(schedules, viewPurge(item, guild.PurgeEnabled))
	}
	expiries, err := s.store.ListChannelExpiries(c.UserContext(), guild.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load timed purge.")
	}
	lifetimes := make([]fiber.Map, 0, len(expiries))
	for _, item := range expiries {
		lifetimes = append(lifetimes, viewExpiry(item, guild.PurgeEnabled))
	}
	destructs, err := s.store.ListSelfDestructChannels(c.UserContext(), guild.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load timed purge.")
	}
	selfDestructs := make([]fiber.Map, 0, len(destructs))
	for _, item := range destructs {
		selfDestructs = append(selfDestructs, viewSelfDestruct(item, guild.PurgeEnabled))
	}
	return c.JSON(fiber.Map{"enabled": guild.PurgeEnabled, "schedules": schedules, "lifetimes": lifetimes, "selfDestructs": selfDestructs})
}

func (s *Server) saveSelfDestruct(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	var body struct {
		ChannelID string `json:"channelId"`
		Preset    string `json:"preset"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	seconds, err := domain.ParseExpiryPreset(body.Preset)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	guildID := c.Params("guildID")
	if !domain.ValidSnowflake(body.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Choose a text channel.")
	}
	channel, err := s.bot.Session().Channel(body.ChannelID)
	if err != nil || channel.GuildID != guildID || !domain.PurgeChannelAllowed(int(channel.Type)) {
		return fail(c, fiber.StatusBadRequest, "Choose a text channel.")
	}
	saved, err := s.store.SaveSelfDestructChannel(c.UserContext(), guildID, body.ChannelID, body.Preset, seconds, domain.SnowflakeAt(time.Now()))
	if err != nil {
		s.log.Error("save self-destruct", "err", err)
		return fail(c, fiber.StatusInternalServerError, "Could not save that self-destruct timer.")
	}
	guild, err := s.store.GetGuild(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load timed purge.")
	}
	return c.JSON(viewSelfDestruct(saved, guild.PurgeEnabled))
}

func (s *Server) deleteSelfDestruct(c *fiber.Ctx) error {
	channelID := c.Params("channelID")
	if !domain.ValidSnowflake(channelID) {
		return fail(c, fiber.StatusNotFound, "That channel has no self-destruct timer.")
	}
	err := s.store.DeleteSelfDestructChannel(c.UserContext(), c.Params("guildID"), channelID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "That channel has no self-destruct timer.")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete that self-destruct timer.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func viewSelfDestruct(item store.SelfDestructChannel, enabled bool) fiber.Map {
	state := "active"
	if item.Status == "missing" {
		state = "missing"
	} else if !enabled {
		state = "paused"
	}
	return fiber.Map{
		"channelId":       item.ChannelID,
		"preset":          item.Preset,
		"lifetimeSeconds": item.LifetimeSeconds,
		"state":           state,
		"backlogAt":       item.BacklogAt,
		"waiting":         item.Waiting,
		"removed":         item.RemovedTotal,
		"error":           item.Error,
	}
}

func (s *Server) saveExpiry(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	var body struct {
		ChannelID string `json:"channelId"`
		Preset    string `json:"preset"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	seconds, err := domain.ParseExpiryPreset(body.Preset)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	guildID := c.Params("guildID")
	if !domain.ValidSnowflake(body.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Choose a text channel.")
	}
	channel, err := s.bot.Session().Channel(body.ChannelID)
	if err != nil || channel.GuildID != guildID || !domain.PurgeChannelAllowed(int(channel.Type)) {
		return fail(c, fiber.StatusBadRequest, "Choose a text channel.")
	}
	saved, err := s.store.SaveChannelExpiry(c.UserContext(), guildID, body.ChannelID, body.Preset, seconds)
	if err != nil {
		s.log.Error("save message lifetime", "err", err)
		return fail(c, fiber.StatusInternalServerError, "Could not save that message lifetime.")
	}
	guild, err := s.store.GetGuild(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load timed purge.")
	}
	return c.JSON(viewExpiry(saved, guild.PurgeEnabled))
}

func (s *Server) deleteExpiry(c *fiber.Ctx) error {
	channelID := c.Params("channelID")
	if !domain.ValidSnowflake(channelID) {
		return fail(c, fiber.StatusNotFound, "That channel has no message lifetime.")
	}
	err := s.store.DeleteChannelExpiry(c.UserContext(), c.Params("guildID"), channelID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "That channel has no message lifetime.")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete that message lifetime.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func viewExpiry(item store.ChannelExpiry, enabled bool) fiber.Map {
	state := "active"
	if item.Status == "missing" {
		state = "missing"
	} else if !enabled {
		state = "paused"
	}
	return fiber.Map{
		"channelId":       item.ChannelID,
		"preset":          item.Preset,
		"lifetimeSeconds": item.LifetimeSeconds,
		"state":           state,
		"lastSweepAt":     item.LastSweepAt,
		"removed":         item.RemovedTotal,
		"error":           item.Error,
	}
}

func (s *Server) putPurgeEnabled(c *fiber.Ctx) error {
	if !flagPresent(c.Body(), "enabled") {
		return fail(c, fiber.StatusBadRequest, "Choose on or off.")
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if err := s.store.SetPurgeEnabled(c.UserContext(), c.Params("guildID"), body.Enabled); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save that setting.")
	}
	return c.JSON(fiber.Map{"enabled": body.Enabled})
}

func (s *Server) savePurge(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	var body struct {
		ChannelID string `json:"channelId"`
		Preset    string `json:"preset"`
		Cron      string `json:"cron"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	interval, err := domain.ParsePurgeInterval(body.Preset, body.Cron)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	guildID := c.Params("guildID")
	if !domain.ValidSnowflake(body.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Choose a text channel.")
	}
	channel, err := s.bot.Session().Channel(body.ChannelID)
	if err != nil || channel.GuildID != guildID || !domain.PurgeChannelAllowed(int(channel.Type)) {
		return fail(c, fiber.StatusBadRequest, "Choose a text channel.")
	}
	saved, err := s.store.SaveChannelPurge(c.UserContext(), guildID, body.ChannelID, interval.Preset, interval.Cron, interval.Seconds)
	if err != nil {
		s.log.Error("save purge", "err", err)
		return fail(c, fiber.StatusInternalServerError, "Could not save that schedule.")
	}
	guild, err := s.store.GetGuild(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load timed purge.")
	}
	return c.JSON(viewPurge(saved, guild.PurgeEnabled))
}

func (s *Server) deletePurge(c *fiber.Ctx) error {
	channelID := c.Params("channelID")
	if !domain.ValidSnowflake(channelID) {
		return fail(c, fiber.StatusNotFound, "That channel has no schedule.")
	}
	err := s.store.DeleteChannelPurge(c.UserContext(), c.Params("guildID"), channelID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "That channel has no schedule.")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete that schedule.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func viewPurge(item store.ChannelPurge, enabled bool) fiber.Map {
	state := "scheduled"
	switch item.Status {
	case "running":
		state = "running"
	case "missing":
		state = "missing"
	default:
		if !enabled {
			state = "paused"
		}
	}
	var next *time.Time
	upcoming := []time.Time{}
	if state == "scheduled" {
		next = item.NextRunAt
		if next != nil {
			upcoming = domain.UpcomingPurgeRuns(item.Preset, item.Cron, item.IntervalSeconds, *next, purgePreviewRuns)
		}
	}
	return fiber.Map{
		"channelId":       item.ChannelID,
		"preset":          item.Preset,
		"cron":            item.Cron,
		"intervalSeconds": item.IntervalSeconds,
		"state":           state,
		"nextRunAt":       next,
		"upcoming":        upcoming,
		"lastRunAt":       item.LastRunAt,
		"removed":         item.LastRemoved,
		"skipped":         item.LastSkipped,
		"error":           item.Error,
	}
}
