package api

import (
	"errors"
	"strings"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) announcements(c *fiber.Ctx) error {
	items, err := s.store.ListAnnouncements(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load announcements.")
	}
	return c.JSON(fiber.Map{"announcements": items})
}

func (s *Server) createAnnouncement(c *fiber.Ctx) error {
	var body struct {
		ChannelID   string     `json:"channelId"`
		Title       string     `json:"title"`
		Body        string     `json:"body"`
		PingRoleID  string     `json:"pingRoleId"`
		ScheduledAt *time.Time `json:"scheduledAt"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if !domain.ValidSnowflake(body.ChannelID) || !optionalID(body.PingRoleID) || body.PingRoleID == c.Params("guildID") {
		return fail(c, fiber.StatusBadRequest, "Choose a channel, and a role if you want a ping.")
	}
	now := time.Now()
	when := body.ScheduledAt
	sendNow := when == nil || !when.After(now.Add(time.Minute))
	if sendNow {
		when = nil
	}
	if err := domain.ValidateAnnouncement(body.Title, body.Body, when, now); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if stop, err := s.rejectIfAnnouncementsOff(c); stop {
		return err
	}
	session := c.Locals("session").(store.Session)
	item := store.Announcement{
		GuildID: c.Params("guildID"), ChannelID: body.ChannelID, AuthorID: session.UserID,
		AuthorName: session.Username, Title: strings.TrimSpace(body.Title), Body: strings.TrimSpace(body.Body),
		PingRoleID: body.PingRoleID, ScheduledAt: when, Status: "scheduled",
	}
	if sendNow {
		if err := s.requireBot(); err != nil {
			return fail(c, fiber.StatusServiceUnavailable, err.Error())
		}
		messageID, err := s.bot.DeliverAnnouncement(item)
		if err != nil {
			return fail(c, fiber.StatusBadGateway, "Discord refused the announcement.")
		}
		sent := time.Now()
		item.Status = "sent"
		item.MessageID = messageID
		item.SentAt = &sent
		item.ScheduledAt = &sent
	}
	created, err := s.store.CreateAnnouncement(c.UserContext(), item)
	if err != nil {
		return s.serverError(c, err, "Could not save the announcement.")
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (s *Server) deleteAnnouncement(c *fiber.Ctx) error {
	id, ok := pathID(c, "announcementID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown announcement.")
	}
	if err := s.store.DeleteAnnouncement(c.UserContext(), c.Params("guildID"), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fail(c, fiber.StatusNotFound, "That announcement was already sent, or it does not exist.")
		}
		return s.serverError(c, err, "Could not delete the announcement.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) sendAnnouncement(c *fiber.Ctx) error {
	id, ok := pathID(c, "announcementID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown announcement.")
	}
	item, err := s.store.GetAnnouncement(c.UserContext(), c.Params("guildID"), id)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "Unknown announcement.")
	}
	if item.Status == "sent" {
		return fail(c, fiber.StatusConflict, "That announcement was already sent.")
	}
	if stop, err := s.rejectIfAnnouncementsOff(c); stop {
		return err
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	messageID, err := s.bot.DeliverAnnouncement(item)
	if err != nil {
		_ = s.store.MarkAnnouncementFailed(c.UserContext(), item.ID, "Discord refused the announcement.")
		return fail(c, fiber.StatusBadGateway, "Discord refused the announcement.")
	}
	if err := s.store.MarkAnnouncementSent(c.UserContext(), item.ID, messageID); err != nil {
		return s.serverError(c, err, "Discord accepted it, but the record did not update.")
	}
	updated, _ := s.store.GetAnnouncement(c.UserContext(), c.Params("guildID"), id)
	return c.JSON(updated)
}

func (s *Server) rejectIfAnnouncementsOff(c *fiber.Ctx) (bool, error) {
	guild, err := s.store.GetGuild(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return true, s.serverError(c, err, "Could not load announcements.")
	}
	if !guild.AnnouncementsEnabled {
		return true, fail(c, fiber.StatusBadRequest, "Turn announcements on in the dashboard.")
	}
	return false, nil
}
