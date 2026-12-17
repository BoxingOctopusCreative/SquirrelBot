package api

import (
	"errors"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discord"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) putEscalationRoles(c *fiber.Ctx) error {
	if !canManageServer(c) {
		return fail(c, fiber.StatusForbidden, "You need Manage Server to change the firecall allowlist.")
	}
	var body struct {
		Roles []store.EscalationRole `json:"roles"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if len(body.Roles) > 25 {
		return fail(c, fiber.StatusBadRequest, "Keep the allowlist to 25 roles.")
	}
	seen := map[string]bool{}
	for i := range body.Roles {
		role := body.Roles[i]
		if !domain.ValidSnowflake(role.RoleID) || seen[role.RoleID] || role.RoleID == c.Params("guildID") {
			return fail(c, fiber.StatusBadRequest, "Each allowlist entry needs a distinct role.")
		}
		if role.Tier != "mod" && role.Tier != "admin" {
			return fail(c, fiber.StatusBadRequest, "Tier must be mod or admin.")
		}
		if role.MaxDurationSeconds < int(domain.MinEscalation.Seconds()) || role.MaxDurationSeconds > int(domain.MaxEscalation.Seconds()) {
			return fail(c, fiber.StatusBadRequest, "The maximum grant must be between 5 minutes and 30 days.")
		}
		seen[role.RoleID] = true
		body.Roles[i].GuildID = c.Params("guildID")
	}
	current, err := s.store.ListEscalationRoles(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not save the allowlist.")
	}
	if err := s.requireRolesBelow(c, addedIDs(escalationRoleIDs(body.Roles), escalationRoleIDs(current))...); err != nil {
		return failWith(c, err)
	}
	if err := s.store.ReplaceEscalationRoles(c.UserContext(), c.Params("guildID"), body.Roles); err != nil {
		return s.serverError(c, err, "Could not save the allowlist.")
	}
	guild, err := s.store.GetGuild(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not save the allowlist.")
	}
	enabled := flagOr(c.Body(), "enabled", guild.FirecallEnabled)
	if err := s.store.SetFirecallEnabled(c.UserContext(), c.Params("guildID"), enabled); err != nil {
		return s.serverError(c, err, "Could not save the allowlist.")
	}
	roles, err := s.store.ListEscalationRoles(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not save the allowlist.")
	}
	return c.JSON(fiber.Map{"roles": roles, "enabled": enabled})
}

func (s *Server) escalations(c *fiber.Ctx) error {
	items, err := s.store.ListEscalations(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load admin firecall access.")
	}
	return c.JSON(fiber.Map{"escalations": items})
}

func (s *Server) createEscalation(c *fiber.Ctx) error {
	var body struct {
		UserID   string `json:"userId"`
		RoleID   string `json:"roleId"`
		Duration string `json:"duration"`
		Reason   string `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if !domain.ValidSnowflake(body.UserID) || !domain.ValidSnowflake(body.RoleID) {
		return fail(c, fiber.StatusBadRequest, "Choose a member and a role.")
	}
	length, err := domain.ParseDuration(body.Duration)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	reason, err := domain.CleanReason(body.Reason)
	if err != nil || reason == "" {
		return fail(c, fiber.StatusBadRequest, "Add a reason.")
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	session := c.Locals("session").(store.Session)
	actor, err := s.bot.Session().GuildMember(c.Params("guildID"), session.UserID)
	if err != nil {
		return fail(c, fiber.StatusForbidden, "Discord could not confirm your roles in that server.")
	}
	if allowed, err := s.canLend(c, session, body.RoleID, actor.Roles); err != nil {
		return s.serverError(c, err, "Could not load the escalation allowlist.")
	} else if !allowed {
		return fail(c, fiber.StatusForbidden, "You don't have permission to lend that role.")
	}
	member, err := s.bot.Session().GuildMember(c.Params("guildID"), body.UserID)
	name := body.UserID
	if err == nil && member.User != nil {
		name = member.User.Username
		if member.Nick != "" {
			name = member.Nick
		}
	}
	created, err := s.bot.GrantEscalation(discord.GrantInput{
		GuildID: c.Params("guildID"), UserID: body.UserID, UserName: name, RoleID: body.RoleID,
		ActorID: session.UserID, ActorName: session.Username, ActorRoles: actor.Roles, CheckActor: true,
		Reason: reason, Duration: length,
	})
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (s *Server) revokeEscalation(c *fiber.Ctx) error {
	id, ok := pathID(c, "escalationID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown grant.")
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.BodyParser(&body)
	reason, err := domain.CleanReason(body.Reason)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	session := c.Locals("session").(store.Session)
	if err := s.bot.RevokeEscalation(c.Params("guildID"), id, session.UserID, session.Username, reason); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fail(c, fiber.StatusNotFound, "Unknown grant.")
		}
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}
