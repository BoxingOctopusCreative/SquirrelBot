package api

import (
	"errors"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

// Dashboard access can come from a manager role rather than Manage Server. Settings that
// make SquirrelBot hand out a role, or trust one, are held to Discord's own rule: a member
// can only assign roles below their highest role. Administrators and the owner are exempt.

const roleAboveEditor = "You can only choose roles below your highest role."

// requireRolesBelow rejects any role in ids at or above the signed-in member's highest role.
// It returns a *fiber.Error; pass it to failWith.
func (s *Server) requireRolesBelow(c *fiber.Ctx, ids ...string) error {
	ids = nonEmptyIDs(ids)
	if len(ids) == 0 {
		return nil
	}
	guildID := c.Params("guildID")
	session := c.Locals("session").(store.Session)
	if perms, inGuild := s.permissions(c, session, guildID); inGuild && domain.HasPermission(perms, domain.PermAdministrator) {
		return nil
	}
	if err := s.requireBot(); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, err.Error())
	}
	roles, err := s.bot.Session().GuildRoles(guildID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadGateway, "Discord did not return roles.")
	}
	positions := make(map[string]int, len(roles))
	for _, role := range roles {
		if role != nil {
			positions[role.ID] = role.Position
		}
	}
	held, err := s.memberRoleIDs(guildID, session.UserID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadGateway, "Discord could not confirm your roles in that server.")
	}
	for _, id := range ids {
		if _, ok := positions[id]; !ok {
			return fiber.NewError(fiber.StatusBadRequest, "Choose a role from this server.")
		}
		if !domain.OutranksRole(positions, held, id) {
			return fiber.NewError(fiber.StatusForbidden, roleAboveEditor)
		}
	}
	return nil
}

// canManageServer is true when the member reached this server through Manage Server,
// not through a dashboard manager role.
func canManageServer(c *fiber.Ctx) bool {
	allowed, _ := c.Locals("manageServer").(bool)
	return allowed
}

// failWith writes a *fiber.Error as the usual JSON error body.
func failWith(c *fiber.Ctx, err error) error {
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return fail(c, fiberErr.Code, fiberErr.Message)
	}
	return fail(c, fiber.StatusInternalServerError, "Something went wrong.")
}

// addedIDs lists the ids in next that prev does not hold. Roles already saved, perhaps by
// someone higher up, stay allowed so an unrelated edit still saves.
func addedIDs(next, prev []string) []string {
	had := make(map[string]bool, len(prev))
	for _, id := range prev {
		had[id] = true
	}
	var out []string
	for _, id := range next {
		if id != "" && !had[id] {
			out = append(out, id)
		}
	}
	return out
}

// changedID lists next when it differs from prev and is set.
func changedID(next, prev string) []string {
	if next == "" || next == prev {
		return nil
	}
	return []string{next}
}

func nonEmptyIDs(ids []string) []string {
	out := ids[:0:0]
	for _, id := range ids {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

// canLend applies the /escalate tier rule to a dashboard grant. A role off the allowlist
// passes here so GrantEscalation can explain that it is not allowlisted.
func (s *Server) canLend(c *fiber.Ctx, session store.Session, roleID string, held []string) (bool, error) {
	guildID := c.Params("guildID")
	allowed, err := s.store.EscalationRole(c.UserContext(), guildID, roleID)
	if errors.Is(err, store.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	guild, err := s.store.GetGuild(c.UserContext(), guildID)
	if err != nil {
		return false, err
	}
	perms, _ := s.permissions(c, session, guildID)
	return domain.CanLendTier(allowed.Tier, perms, held, guild.ModRoleID, guild.AdminRoleID), nil
}

func escalationRoleIDs(roles []store.EscalationRole) []string {
	out := make([]string, 0, len(roles))
	for _, role := range roles {
		out = append(out, role.RoleID)
	}
	return out
}

func rewardRoleIDs(rewards []store.LevelReward) []string {
	out := make([]string, 0, len(rewards))
	for _, reward := range rewards {
		out = append(out, reward.RoleID)
	}
	return out
}
