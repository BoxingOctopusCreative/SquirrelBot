package api

import (
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) putReleaseNotes(c *fiber.Ctx) error {
	var body store.ReleaseNoteConfig
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	body.GuildID = c.Params("guildID")
	if !optionalID(body.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Pick a valid channel.")
	}
	// The @everyone role has the same id as the server.
	if !optionalID(body.RoleID) || body.RoleID == body.GuildID {
		return fail(c, fiber.StatusBadRequest, "Pick a valid role.")
	}
	if err := s.store.SaveReleaseNotes(c.UserContext(), body); err != nil {
		return s.serverError(c, err, "Could not save release notes.")
	}
	return c.JSON(body)
}
