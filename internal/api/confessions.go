package api

import (
	"errors"
	"strconv"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) putConfessions(c *fiber.Ctx) error {
	var cfg store.ConfessionConfig
	if err := c.BodyParser(&cfg); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	cfg.GuildID = c.Params("guildID")
	existing, err := s.store.GetConfessionConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save confessions.")
	}
	cfg.Enabled = flagOr(c.Body(), "enabled", existing.Enabled)
	if err := s.store.SaveConfessionConfig(c.UserContext(), cfg); err != nil {
		return s.serverError(c, err, "Could not save confessions.")
	}
	saved, err := s.store.GetConfessionConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save confessions.")
	}
	if s.bot != nil && s.bot.Ready() {
		if err := s.bot.SyncConfessionButtons(c.UserContext(), cfg.GuildID, saved.Enabled); err != nil {
			return fail(c, confessionButtonStatus(err), err.Error())
		}
	}
	return c.JSON(saved)
}

func (s *Server) createConfessionRoom(c *fiber.Ctx) error {
	var room store.ConfessionRoom
	if err := c.BodyParser(&room); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	guildID := c.Params("guildID")
	name, err := domain.CleanConfessionRoomName(room.Name)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := domain.ValidateConfessionChannels(room.ReviewChannelID, room.ChannelID, room.LogChannelID); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	rooms, err := s.store.ListConfessionRooms(c.UserContext(), guildID)
	if err != nil {
		return s.serverError(c, err, "Could not save confession room.")
	}
	if len(rooms) >= domain.MaxConfessionRooms {
		return fail(c, fiber.StatusBadRequest, "A server can have up to "+strconv.Itoa(domain.MaxConfessionRooms)+" confession rooms.")
	}
	room.GuildID = guildID
	room.Name = name
	room.ButtonMessageID = ""
	created, err := s.store.CreateConfessionRoom(c.UserContext(), room)
	if err != nil {
		if errors.Is(err, store.ErrConfessionRoomTaken) {
			return fail(c, fiber.StatusBadRequest, "Another confession room already uses that name or confessions channel.")
		}
		return s.serverError(c, err, "Could not save confession room.")
	}
	if s.bot != nil && s.bot.Ready() {
		cfg, err := s.store.GetConfessionConfig(c.UserContext(), guildID)
		if err != nil {
			return s.serverError(c, err, "Could not load confessions.")
		}
		placed, err := s.bot.PlaceConfessionButtons(c.UserContext(), cfg.Enabled, store.ConfessionRoom{GuildID: guildID}, created)
		if err != nil {
			return fail(c, confessionButtonStatus(err), err.Error())
		}
		created = placed
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (s *Server) updateConfessionRoom(c *fiber.Ctx) error {
	roomID, err := strconv.ParseInt(c.Params("roomID"), 10, 64)
	if err != nil || roomID < 1 {
		return fail(c, fiber.StatusBadRequest, "Invalid confession room id.")
	}
	var body store.ConfessionRoom
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	guildID := c.Params("guildID")
	name, err := domain.CleanConfessionRoomName(body.Name)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := domain.ValidateConfessionChannels(body.ReviewChannelID, body.ChannelID, body.LogChannelID); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	existing, err := s.store.GetConfessionRoom(c.UserContext(), guildID, roomID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Confession room not found.")
	}
	if err != nil {
		return s.serverError(c, err, "Could not save confession room.")
	}
	next := existing
	next.Name = name
	next.ReviewChannelID = body.ReviewChannelID
	next.ChannelID = body.ChannelID
	next.LogChannelID = body.LogChannelID
	saved, err := s.store.UpdateConfessionRoom(c.UserContext(), next)
	if err != nil {
		if errors.Is(err, store.ErrConfessionRoomTaken) {
			return fail(c, fiber.StatusBadRequest, "Another confession room already uses that name or confessions channel.")
		}
		return s.serverError(c, err, "Could not save confession room.")
	}
	if s.bot != nil && s.bot.Ready() {
		cfg, err := s.store.GetConfessionConfig(c.UserContext(), guildID)
		if err != nil {
			return s.serverError(c, err, "Could not load confessions.")
		}
		placed, err := s.bot.PlaceConfessionButtons(c.UserContext(), cfg.Enabled, existing, saved)
		if err != nil {
			return fail(c, confessionButtonStatus(err), err.Error())
		}
		saved = placed
	}
	return c.JSON(saved)
}

func (s *Server) deleteConfessionRoom(c *fiber.Ctx) error {
	roomID, err := strconv.ParseInt(c.Params("roomID"), 10, 64)
	if err != nil || roomID < 1 {
		return fail(c, fiber.StatusBadRequest, "Invalid confession room id.")
	}
	guildID := c.Params("guildID")
	existing, err := s.store.GetConfessionRoom(c.UserContext(), guildID, roomID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Confession room not found.")
	}
	if err != nil {
		return s.serverError(c, err, "Could not delete confession room.")
	}
	if s.bot != nil && s.bot.Ready() {
		s.bot.RetireConfessionRoom(c.UserContext(), existing)
	}
	if err := s.store.DeleteConfessionRoom(c.UserContext(), guildID, roomID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fail(c, fiber.StatusNotFound, "Confession room not found.")
		}
		return s.serverError(c, err, "Could not delete confession room.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func confessionButtonStatus(err error) int {
	if domain.KindOf(err) == domain.KindInternal {
		return fiber.StatusInternalServerError
	}
	return fiber.StatusBadGateway
}
