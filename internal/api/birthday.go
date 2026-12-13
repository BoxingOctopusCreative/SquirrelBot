package api

import (
	"strings"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) birthdays(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	ctx := c.UserContext()
	cfg, err := s.store.GetBirthdayConfig(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load birthdays.")
	}
	entries, err := s.store.ListBirthdays(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load registered birthdays.")
	}
	return c.JSON(fiber.Map{
		"config":  cfg,
		"entries": entries,
	})
}

func (s *Server) putBirthdays(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	var body store.BirthdayConfig
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Read the birthday settings again.")
	}
	body.GuildID = guildID
	body.ChannelID = strings.TrimSpace(body.ChannelID)
	body.Message = strings.TrimSpace(body.Message)
	if !optionalID(body.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Pick a valid channel.")
	}
	if utf8.RuneCountInString(body.Message) > domain.MaxBirthdayMessage {
		return fail(c, fiber.StatusBadRequest, "Keep the birthday message under 1,000 characters.")
	}
	tz, err := domain.ValidateTimezone(body.Timezone)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	body.Timezone = tz
	if err := s.store.SaveBirthdayConfig(c.UserContext(), body); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save birthday settings.")
	}
	saved, err := s.store.GetBirthdayConfig(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load birthday settings.")
	}
	return c.JSON(saved)
}

func (s *Server) deleteBirthday(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	userID := strings.TrimSpace(c.Params("userID"))
	if userID == "" || !optionalID(userID) {
		return fail(c, fiber.StatusBadRequest, "Pick a valid user.")
	}
	deleted, err := s.store.DeleteBirthday(c.UserContext(), guildID, userID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete that birthday.")
	}
	if !deleted {
		return fail(c, fiber.StatusNotFound, "Birthday entry not found.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) resetBirthdays(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	deleted, err := s.store.ResetBirthdays(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not clear birthday entries.")
	}
	return c.JSON(fiber.Map{"deleted": deleted})
}
