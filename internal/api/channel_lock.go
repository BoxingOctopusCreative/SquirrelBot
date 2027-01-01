package api

import (
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) putChannelLocks(c *fiber.Ctx) error {
	var body store.ChannelLockConfig
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	body.GuildID = c.Params("guildID")
	if body.AllowedRoleIDs == nil {
		body.AllowedRoleIDs = []string{}
	}
	// The @everyone role has the same id as the server.
	if !idList(body.AllowedRoleIDs, domain.MaxLockRoles) || domain.ContainsID(body.AllowedRoleIDs, body.GuildID) {
		return fail(c, fiber.StatusBadRequest, "Pick up to 25 valid roles.")
	}
	if !optionalID(body.ArchiveCategoryID) {
		return fail(c, fiber.StatusBadRequest, "Pick a valid category.")
	}
	mutes, err := s.store.GetMuteConfig(c.UserContext(), body.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not load mute settings.")
	}
	if domain.ContainsID(body.AllowedRoleIDs, mutes.RoleID) {
		return fail(c, fiber.StatusBadRequest, "The Muted role can't be an allowed role.")
	}
	if err := s.store.SaveChannelLockConfig(c.UserContext(), body); err != nil {
		return s.serverError(c, err, "Could not save channel lock settings.")
	}
	return c.JSON(body)
}
