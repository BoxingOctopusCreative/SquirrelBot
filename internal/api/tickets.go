package api

import (
	"errors"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) listTickets(c *fiber.Ctx) error {
	open, closed, err := s.store.ListTickets(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load tickets.")
	}
	return c.JSON(fiber.Map{"open": open, "closed": closed})
}

func (s *Server) putTickets(c *fiber.Ctx) error {
	var cfg store.TicketConfig
	if err := c.BodyParser(&cfg); err != nil || cfg.Channels == nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	cfg.GuildID = c.Params("guildID")
	title, body, err := domain.PrepareTicketPanel(cfg.PanelTitle, cfg.PanelBody)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	lanes, err := domain.PrepareTicketLanes(cfg.PanelChannelID, ticketLanes(cfg.Channels))
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	cfg.PanelTitle = title
	cfg.PanelBody = body
	cfg.Channels = ticketChannels(lanes)
	existing, err := s.store.GetTicketConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save tickets.")
	}
	cfg.PanelMessageID = existing.PanelMessageID
	cfg.Enabled = flagOr(c.Body(), "enabled", existing.Enabled)
	if existing.PanelMessageID != "" && existing.PanelChannelID != cfg.PanelChannelID {
		if s.bot != nil && s.bot.Ready() {
			s.bot.DeleteChannelMessage(existing.PanelChannelID, existing.PanelMessageID)
		}
		cfg.PanelMessageID = ""
	}
	if err := s.store.SaveTicketConfig(c.UserContext(), cfg); err != nil {
		if errors.Is(err, store.ErrTicketChannelUnknown) || errors.Is(err, store.ErrTicketChannelBusy) || errors.Is(err, store.ErrTicketChannelNames) {
			return fail(c, fiber.StatusBadRequest, err.Error())
		}
		return s.serverError(c, err, "Could not save tickets.")
	}
	saved, err := s.store.GetTicketConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save tickets.")
	}
	return c.JSON(saved)
}

func (s *Server) postTicketPanel(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	cfg, err := s.store.GetTicketConfig(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load tickets.")
	}
	if err := domain.TicketPanelReady(cfg.PanelChannelID, ticketLanes(cfg.Channels)); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.bot.PostTicketPanel(c.Params("guildID")); err != nil {
		code := fiber.StatusBadGateway
		if domain.KindOf(err) == domain.KindInvalid {
			code = fiber.StatusBadRequest
		}
		return fail(c, code, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func ticketLanes(channels []store.TicketChannel) []domain.TicketLane {
	lanes := make([]domain.TicketLane, len(channels))
	for i, channel := range channels {
		lanes[i] = domain.TicketLane{
			ID: channel.ID, Name: channel.Name, Purpose: channel.Purpose, Enabled: channel.Enabled,
			CategoryID: channel.CategoryID, SupportRoleID: channel.SupportRoleID, LogChannelID: channel.LogChannelID,
		}
	}
	return lanes
}

func ticketChannels(lanes []domain.TicketLane) []store.TicketChannel {
	channels := make([]store.TicketChannel, len(lanes))
	for i, lane := range lanes {
		channels[i] = store.TicketChannel{
			ID: lane.ID, Name: lane.Name, Purpose: lane.Purpose, Enabled: lane.Enabled,
			CategoryID: lane.CategoryID, SupportRoleID: lane.SupportRoleID, LogChannelID: lane.LogChannelID,
		}
	}
	return channels
}
