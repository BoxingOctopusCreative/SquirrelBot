package api

import (
	"errors"
	"strings"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discord"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

func (s *Server) putGate(c *fiber.Ctx) error {
	var gate store.RoleGate
	if err := c.BodyParser(&gate); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	gate.GuildID = c.Params("guildID")
	gate.KickReason = strings.TrimSpace(gate.KickReason)
	gate.DMMessage = strings.TrimSpace(gate.DMMessage)
	if len(gate.KickReason) == 0 || len(gate.KickReason) > domain.MaxReason {
		return fail(c, fiber.StatusBadRequest, "Write a kick reason.")
	}
	if len(gate.DMMessage) > domain.MaxWelcome {
		return fail(c, fiber.StatusBadRequest, "The direct message is too long.")
	}
	if !optionalID(gate.LogChannelID) {
		return fail(c, fiber.StatusBadRequest, "Log channel is not a valid id.")
	}
	if !optionalID(gate.ReviewChannelID) {
		return fail(c, fiber.StatusBadRequest, "Review channel is not a valid id.")
	}
	if len(gate.ExemptRoleIDs) > 25 {
		return fail(c, fiber.StatusBadRequest, "Keep exemptions to 25 roles.")
	}
	for _, id := range gate.ExemptRoleIDs {
		if !domain.ValidSnowflake(id) {
			return fail(c, fiber.StatusBadRequest, "An exempt role id is not valid.")
		}
	}
	assign, unassign, err := domain.CleanGateRoles(gate.AssignRoleIDs, gate.UnassignRoleIDs)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	gate.AssignRoleIDs = assign
	gate.UnassignRoleIDs = unassign
	questions, err := domain.CleanGateQuestions(gate.Questions)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	gate.Questions = questions
	if err := domain.ValidateGate(gate.Enabled, time.Duration(gate.DeadlineSeconds)*time.Second, time.Duration(gate.WarnBeforeSeconds)*time.Second); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := domain.ValidateMinAge(gate.MinAge); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	existing, err := s.store.GetGate(c.UserContext(), gate.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save the application.")
	}
	// Approval adds and removes these roles, so the editor must outrank both lists.
	if err := s.requireRolesBelow(c, append(
		addedIDs(gate.AssignRoleIDs, existing.AssignRoleIDs),
		addedIDs(gate.UnassignRoleIDs, existing.UnassignRoleIDs)...)...); err != nil {
		return failWith(c, err)
	}
	gate.ChannelID = existing.ChannelID
	gate.MessageID = existing.MessageID
	gate.Emoji = ""
	gate.Active = flagOr(c.Body(), "active", existing.Active)
	if err := s.store.SaveGate(c.UserContext(), gate); err != nil {
		return s.serverError(c, err, "Could not save the application.")
	}
	if s.bot != nil {
		s.bot.ReleaseExemptMembers(c.UserContext(), gate.GuildID)
	}
	// The posted message says whether a missed deadline removes people, and the minimum age.
	if s.bot != nil && s.bot.Ready() && gate.Active && existing.ChannelID != "" && existing.MessageID != "" &&
		(gate.Enabled != existing.Enabled || gate.MinAge != existing.MinAge) {
		if err := s.bot.RefreshGatePanel(gate.GuildID); err != nil {
			s.log.Warn("refresh application message", "guild", gate.GuildID, "err", err)
		}
	}
	saved, err := s.store.GetGate(c.UserContext(), gate.GuildID)
	if err != nil {
		return s.serverError(c, err, "Could not save the application.")
	}
	return c.JSON(saved)
}

func (s *Server) gateMembers(c *fiber.Ctx) error {
	pending, recent, err := s.store.ListGateMembers(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load the application queue.")
	}
	return c.JSON(fiber.Map{"pending": pending, "recent": recent})
}

func (s *Server) gateApplication(c *fiber.Ctx) error {
	userID := c.Params("userID")
	if !domain.ValidSnowflake(userID) {
		return fail(c, fiber.StatusNotFound, "Unknown member.")
	}
	member, err := s.store.GetGateMember(c.UserContext(), c.Params("guildID"), userID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown member.")
	}
	if err != nil {
		return s.serverError(c, err, "Could not load that application.")
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	// Answers are read from the review post. They are not stored.
	answers, err := s.bot.ApplicationAnswers(member)
	switch {
	case errors.Is(err, discord.ErrNoReviewPost):
		answers = nil
	case err != nil:
		return fail(c, fiber.StatusBadGateway, "Discord did not return the review post.")
	}
	return c.JSON(fiber.Map{
		"userId": member.UserID, "userName": member.UserName, "joinedAt": member.JoinedAt,
		"deadlineAt": member.DeadlineAt, "status": member.Status,
		"answers": answers, "postFound": answers != nil,
	})
}

func (s *Server) reviewGateApplication(c *fiber.Ctx) error {
	userID := c.Params("userID")
	if !domain.ValidSnowflake(userID) {
		return fail(c, fiber.StatusNotFound, "Unknown member.")
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := c.BodyParser(&body); err != nil || (body.Action != "approve" && body.Action != "reject") {
		return fail(c, fiber.StatusBadRequest, "Choose approve or reject.")
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	session := c.Locals("session").(store.Session)
	reply, err := s.bot.DecideApplication(c.UserContext(), c.Params("guildID"), userID, body.Action, session.Username, nil)
	switch {
	case errors.Is(err, discord.ErrApplicationReviewed):
		return fail(c, fiber.StatusConflict, err.Error())
	case errors.Is(err, discord.ErrNotAnApplication):
		return fail(c, fiber.StatusNotFound, err.Error())
	case err != nil:
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	return c.JSON(fiber.Map{"message": reply})
}

func (s *Server) gatePanel(c *fiber.Ctx) error {
	var body struct {
		ChannelID string `json:"channelId"`
	}
	if err := c.BodyParser(&body); err != nil || !domain.ValidSnowflake(body.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Choose a channel.")
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	gate, err := s.store.GetGate(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return s.serverError(c, err, "Could not load the application.")
	}
	if !gate.Active {
		return fail(c, fiber.StatusBadRequest, "Turn the server application on in the dashboard.")
	}
	if err := s.bot.PostGatePanel(c.Params("guildID"), body.ChannelID); err != nil {
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}
