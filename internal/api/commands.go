package api

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) commands(c *fiber.Ctx) error {
	items, err := s.store.ListCommands(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load commands.")
	}
	return c.JSON(fiber.Map{"commands": items})
}

func (s *Server) saveCommand(c *fiber.Ctx) error {
	var body store.CustomCommand
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	body.GuildID = c.Params("guildID")
	body.Name = strings.ToLower(strings.TrimSpace(body.Name))
	body.Response = strings.TrimSpace(body.Response)
	body.Kind = script.KindLua
	if !domain.ValidCommandName(body.Name) {
		return fail(c, fiber.StatusBadRequest, "Command names use lowercase letters, numbers, _ or -.")
	}
	if body.Response == "" || utf8.RuneCountInString(body.Response) > domain.MaxCommandSource {
		return fail(c, fiber.StatusBadRequest, "Write a script, up to 8000 characters.")
	}
	if err := script.Compile(body.Response); err != nil {
		return fail(c, fiber.StatusBadRequest, "That script has a syntax error. "+script.ErrorText(err))
	}
	roleIDs, err := s.checkedCommandRoles(c.Params("guildID"), body.RoleIDs)
	if err != nil {
		return fail(c, commandRoleStatus(err), err.Error())
	}
	existing, err := s.store.GetCommand(c.UserContext(), body.GuildID, body.Name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return s.serverError(c, err, "Could not save that command.")
	}
	if err := s.requireRolesBelow(c, addedIDs(roleIDs, existing.RoleIDs)...); err != nil {
		return failWith(c, err)
	}
	body.RoleIDs = roleIDs
	if err := s.store.SaveCommand(c.UserContext(), body); err != nil {
		return s.serverError(c, err, "Could not save that command.")
	}
	return c.Status(fiber.StatusCreated).JSON(body)
}

func (s *Server) putManagerRoles(c *fiber.Ctx) error {
	if allowed, _ := c.Locals("manageServer").(bool); !allowed {
		return fail(c, fiber.StatusForbidden, "You need Manage Server to choose dashboard roles.")
	}
	var body struct {
		RoleIDs []string `json:"roleIds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	ids, err := s.checkedRoles(c.Params("guildID"), body.RoleIDs, domain.MaxManagerRoles, "Choose at most 20 roles.")
	if err != nil {
		return fail(c, commandRoleStatus(err), err.Error())
	}
	if err := s.store.SetManagerRoleIDs(c.UserContext(), c.Params("guildID"), ids); err != nil {
		return s.serverError(c, err, "Could not save dashboard access.")
	}
	return c.JSON(fiber.Map{"roleIds": ids})
}

func (s *Server) checkedCommandRoles(guildID string, ids []string) ([]string, error) {
	return s.checkedRoles(guildID, ids, domain.MaxCommandRoles, "Choose at most 10 roles.")
}

func (s *Server) checkedRoles(guildID string, ids []string, max int, tooMany string) ([]string, error) {
	if len(ids) > max {
		return nil, errors.New(tooMany)
	}
	if len(ids) == 0 {
		return []string{}, nil
	}
	if err := s.requireBot(); err != nil {
		return nil, err
	}
	raw, err := s.bot.Session().GuildRoles(guildID)
	if err != nil {
		return nil, errNoRoles
	}
	byID := make(map[string]*discordgo.Role, len(raw))
	for _, role := range raw {
		if role != nil {
			byID[role.ID] = role
		}
	}
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if !domain.ValidSnowflake(id) || id == guildID {
			return nil, errors.New("Choose a role from this server.")
		}
		role := byID[id]
		if role == nil {
			return nil, errors.New("Choose a role from this server.")
		}
		if role.Managed {
			return nil, errors.New("That role is managed by an integration.")
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

func commandRoleStatus(err error) int {
	switch {
	case errors.Is(err, errBotNotReady):
		return fiber.StatusServiceUnavailable
	case errors.Is(err, errNoRoles):
		return fiber.StatusBadGateway
	default:
		return fiber.StatusBadRequest
	}
}

func (s *Server) deleteCommand(c *fiber.Ctx) error {
	name := strings.ToLower(c.Params("name"))
	if !domain.ValidCommandName(name) {
		return fail(c, fiber.StatusNotFound, "Unknown command.")
	}
	if err := s.store.DeleteCommand(c.UserContext(), c.Params("guildID"), name); errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown command.")
	} else if err != nil {
		return s.serverError(c, err, "Could not delete that command.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// stopCommandTimers stops every member's timers for one command.
func (s *Server) stopCommandTimers(c *fiber.Ctx) error {
	name := strings.ToLower(c.Params("name"))
	if !domain.ValidCommandName(name) {
		return fail(c, fiber.StatusNotFound, "Unknown command.")
	}
	stopped, err := s.store.StopCommandTimers(c.UserContext(), c.Params("guildID"), name, "")
	if err != nil {
		return s.serverError(c, err, "Could not stop those timers.")
	}
	return c.JSON(fiber.Map{"stopped": stopped})
}
