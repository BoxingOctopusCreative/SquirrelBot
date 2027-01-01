package api

import (
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) putMutes(c *fiber.Ctx) error {
	var body store.MuteConfig
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	ctx := c.UserContext()
	body.GuildID = c.Params("guildID")
	// The @everyone role has the same id as the server.
	if !optionalID(body.RoleID) || body.RoleID == body.GuildID {
		return fail(c, fiber.StatusBadRequest, "Pick a valid role.")
	}
	before, err := s.store.GetMuteConfig(ctx, body.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not load mute settings.")
	}
	if changed := changedID(body.RoleID, before.RoleID); changed != nil {
		if err := s.checkMutedRole(c, body); err != nil {
			return failWith(c, err)
		}
		if err := s.requireRolesBelow(c, changed...); err != nil {
			return failWith(c, err)
		}
	}
	if err := s.store.SaveMuteConfig(ctx, body); err != nil {
		return s.serverError(c, err, "Could not save mute settings.")
	}
	if s.bot != nil && s.bot.Ready() {
		s.bot.SyncMutes(body.GuildID)
	}
	return c.JSON(body)
}

// checkMutedRole refuses a role that is there to let people talk, or that the bot can't give.
func (s *Server) checkMutedRole(c *fiber.Ctx, cfg store.MuteConfig) error {
	guild, err := s.store.GetGuild(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "Could not load this server.")
	}
	locks, err := s.store.GetChannelLockConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "Could not load channel lock settings.")
	}
	if cfg.RoleID == guild.ModRoleID || cfg.RoleID == guild.AdminRoleID {
		return fiber.NewError(fiber.StatusBadRequest, "The mod and admin roles can't be the Muted role.")
	}
	if domain.ContainsID(locks.AllowedRoleIDs, cfg.RoleID) {
		return fiber.NewError(fiber.StatusBadRequest, "That role can talk in locked channels, so it can't be the Muted role.")
	}
	if err := s.requireBot(); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, err.Error())
	}
	roles, err := s.bot.Session().GuildRoles(cfg.GuildID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadGateway, "Discord did not return roles.")
	}
	for _, role := range roles {
		if role.ID != cfg.RoleID {
			continue
		}
		if role.Managed {
			return fiber.NewError(fiber.StatusBadRequest, "That role belongs to an integration, so I can't give it out.")
		}
		return nil
	}
	return fiber.NewError(fiber.StatusBadRequest, "Choose a role from this server.")
}
