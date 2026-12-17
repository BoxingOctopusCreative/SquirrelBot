package api

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/automodai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discord"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
	"github.com/gofiber/fiber/v2"
)

type channelDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type int    `json:"type"`
}

type roleDTO struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Managed  bool   `json:"managed"`
	Created  bool   `json:"created,omitempty"`
}

type emojiDTO struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Animated bool   `json:"animated"`
}

type metaEntry struct {
	channels   []channelDTO
	categories []channelDTO
	roles      []roleDTO
	emojis     []emojiDTO
	exp        time.Time
}

type metaCache struct {
	mu    sync.Mutex
	items map[string]metaEntry
}

func newMetaCache() *metaCache {
	return &metaCache{items: map[string]metaEntry{}}
}

func (s *Server) bundle(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	ctx := c.UserContext()
	guild, err := s.store.GetGuild(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load this server.")
	}
	counts, err := s.store.Counts(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load this server.")
	}
	nextKick, err := s.store.NextPendingKick(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load this server.")
	}
	channels, categories, roles, emojis, err := s.guildMeta(guildID)
	if err != nil {
		s.log.Warn("discord metadata", "guild", guildID, "err", err)
	}
	gate, err := s.store.GetGate(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load the application.")
	}
	automod, err := s.store.GetAutomod(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load automod.")
	}
	logs, err := s.store.GetLogConfig(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load logging.")
	}
	escalationRoles, err := s.store.ListEscalationRoles(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load escalation roles.")
	}
	starboard, err := s.store.GetStarboard(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load the starboard.")
	}
	levels, err := s.store.GetLevels(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load levels.")
	}
	confessions, err := s.store.GetConfessionConfig(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load confessions.")
	}
	confessionRooms, err := s.store.ListConfessionRooms(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load confession rooms.")
	}
	tickets, err := s.store.GetTicketConfig(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load tickets.")
	}
	birthdays, err := s.store.GetBirthdayConfig(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load birthdays.")
	}
	managerRoles, err := s.store.ManagerRoleIDs(ctx, guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load dashboard access.")
	}
	manageServer, _ := c.Locals("manageServer").(bool)
	return c.JSON(fiber.Map{
		"guild": guild, "counts": counts, "nextKick": nextKick,
		"channels": channels, "categories": categories, "roles": roles, "emojis": emojis, "gate": gate, "automod": automod,
		"automodAi": s.automodAIEnabled(),
		"logging":   logs, "escalationRoles": escalationRoles, "starboard": starboard, "levels": levels,
		"confessions":     confessions,
		"confessionRooms": confessionRooms,
		"tickets":         tickets,
		"birthdays":       birthdays,
		"managerRoleIds":  managerRoles, "manageServer": manageServer,
	})
}

func (s *Server) guildMeta(guildID string) ([]channelDTO, []channelDTO, []roleDTO, []emojiDTO, error) {
	s.meta.mu.Lock()
	if entry, ok := s.meta.items[guildID]; ok && time.Now().Before(entry.exp) {
		s.meta.mu.Unlock()
		return entry.channels, entry.categories, entry.roles, entry.emojis, nil
	}
	s.meta.mu.Unlock()
	if s.bot == nil || !s.bot.Ready() {
		return []channelDTO{}, []channelDTO{}, []roleDTO{}, []emojiDTO{}, errors.New("bot is not connected")
	}
	session := s.bot.Session()
	rawChannels, err := session.GuildChannels(guildID)
	if err != nil {
		return []channelDTO{}, []channelDTO{}, []roleDTO{}, []emojiDTO{}, err
	}
	rawRoles, err := session.GuildRoles(guildID)
	if err != nil {
		return []channelDTO{}, []channelDTO{}, []roleDTO{}, []emojiDTO{}, err
	}
	channels := []channelDTO{}
	categories := []channelDTO{}
	for _, channel := range rawChannels {
		switch channel.Type {
		case discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews:
			channels = append(channels, channelDTO{ID: channel.ID, Name: channel.Name, Type: int(channel.Type)})
		case discordgo.ChannelTypeGuildCategory:
			categories = append(categories, channelDTO{ID: channel.ID, Name: channel.Name, Type: int(channel.Type)})
		}
	}
	sort.Slice(channels, func(i, j int) bool { return channels[i].Name < channels[j].Name })
	sort.Slice(categories, func(i, j int) bool { return categories[i].Name < categories[j].Name })
	roles := []roleDTO{}
	for _, role := range rawRoles {
		if role.ID == guildID {
			continue
		}
		roles = append(roles, roleDTO{ID: role.ID, Name: role.Name, Position: role.Position, Managed: role.Managed})
	}
	sort.Slice(roles, func(i, j int) bool { return roles[i].Position > roles[j].Position })
	emojis := []emojiDTO{}
	rawEmojis, err := session.GuildEmojis(guildID)
	if err != nil {
		s.log.Warn("guild emojis", "guild", guildID, "err", err)
	}
	for _, emoji := range rawEmojis {
		if emoji == nil || emoji.ID == "" || emoji.Name == "" {
			continue
		}
		emojis = append(emojis, emojiDTO{ID: emoji.ID, Name: emoji.Name, Animated: emoji.Animated})
	}
	sort.Slice(emojis, func(i, j int) bool { return emojis[i].Name < emojis[j].Name })
	s.meta.mu.Lock()
	s.meta.items[guildID] = metaEntry{channels: channels, categories: categories, roles: roles, emojis: emojis, exp: time.Now().Add(30 * time.Second)}
	s.meta.mu.Unlock()
	return channels, categories, roles, emojis, nil
}

func (s *Server) forgetGuildMeta(guildID string) {
	s.meta.mu.Lock()
	delete(s.meta.items, guildID)
	s.meta.mu.Unlock()
}

func (s *Server) patchSettings(c *fiber.Ctx) error {
	var body store.Guild
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	body.ID = c.Params("guildID")
	if !optionalID(body.ModLogChannelID) || !optionalID(body.ModRoleID) || !optionalID(body.AdminRoleID) || !optionalID(body.WelcomeChannelID) || !optionalID(body.LeaveChannelID) || !optionalID(body.AutoroleID) {
		return fail(c, fiber.StatusBadRequest, "One of those Discord ids is not valid.")
	}
	if !domain.ValidPrefix(body.Prefix) {
		return fail(c, fiber.StatusBadRequest, "Prefix must be 1 to 5 characters and cannot contain a space or slash.")
	}
	body.WelcomeMessage = strings.TrimSpace(body.WelcomeMessage)
	body.LeaveMessage = strings.TrimSpace(body.LeaveMessage)
	if len(body.WelcomeMessage) > domain.MaxWelcome {
		return fail(c, fiber.StatusBadRequest, "Welcome message is too long.")
	}
	if len(body.LeaveMessage) > domain.MaxWelcome {
		return fail(c, fiber.StatusBadRequest, "Leave message is too long.")
	}
	existing, err := s.store.GetGuild(c.UserContext(), body.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save settings.")
	}
	// The bot's mod and admin roles unlock its moderation commands and firecall,
	// so only Manage Server may move them, like the dashboard manager roles.
	trusted := append(changedID(body.ModRoleID, existing.ModRoleID), changedID(body.AdminRoleID, existing.AdminRoleID)...)
	if (body.ModRoleID != existing.ModRoleID || body.AdminRoleID != existing.AdminRoleID) && !canManageServer(c) {
		return fail(c, fiber.StatusForbidden, "You need Manage Server to choose the bot's mod and admin roles.")
	}
	if err := s.requireRolesBelow(c, append(trusted, changedID(body.AutoroleID, existing.AutoroleID)...)...); err != nil {
		return failWith(c, err)
	}
	body.WelcomeEnabled = flagOr(c.Body(), "welcomeEnabled", existing.WelcomeEnabled)
	if err := s.store.UpdateGuildSettings(c.UserContext(), body); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save settings.")
	}
	updated, err := s.store.GetGuild(c.UserContext(), body.ID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save settings.")
	}
	return c.JSON(updated)
}

func (s *Server) cases(c *fiber.Ctx) error {
	items, err := s.store.ListCases(c.UserContext(), c.Params("guildID"), 50)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load cases.")
	}
	return c.JSON(fiber.Map{"cases": items})
}

func (s *Server) announcements(c *fiber.Ctx) error {
	items, err := s.store.ListAnnouncements(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load announcements.")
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
		s.log.Error("save announcement", "err", err)
		return fail(c, fiber.StatusInternalServerError, "Could not save the announcement.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not delete the announcement.")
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
		return fail(c, fiber.StatusInternalServerError, "Discord accepted it, but the record did not update.")
	}
	updated, _ := s.store.GetAnnouncement(c.UserContext(), c.Params("guildID"), id)
	return c.JSON(updated)
}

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
		return fail(c, fiber.StatusInternalServerError, "Could not save the allowlist.")
	}
	if err := s.requireRolesBelow(c, addedIDs(escalationRoleIDs(body.Roles), escalationRoleIDs(current))...); err != nil {
		return failWith(c, err)
	}
	if err := s.store.ReplaceEscalationRoles(c.UserContext(), c.Params("guildID"), body.Roles); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save the allowlist.")
	}
	guild, err := s.store.GetGuild(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save the allowlist.")
	}
	enabled := flagOr(c.Body(), "enabled", guild.FirecallEnabled)
	if err := s.store.SetFirecallEnabled(c.UserContext(), c.Params("guildID"), enabled); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save the allowlist.")
	}
	roles, err := s.store.ListEscalationRoles(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save the allowlist.")
	}
	return c.JSON(fiber.Map{"roles": roles, "enabled": enabled})
}

func (s *Server) escalations(c *fiber.Ctx) error {
	items, err := s.store.ListEscalations(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load admin firecall access.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not load the escalation allowlist.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not save the application.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not save the application.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not save the application.")
	}
	return c.JSON(saved)
}

func (s *Server) gateMembers(c *fiber.Ctx) error {
	pending, recent, err := s.store.ListGateMembers(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load the application queue.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not load that application.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not load the application.")
	}
	if !gate.Active {
		return fail(c, fiber.StatusBadRequest, "Turn the server application on in the dashboard.")
	}
	if err := s.bot.PostGatePanel(c.Params("guildID"), body.ChannelID); err != nil {
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) putAutomod(c *fiber.Ctx) error {
	var cfg store.Automod
	if err := c.BodyParser(&cfg); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	cfg.GuildID = c.Params("guildID")
	switch cfg.Action {
	case "delete", "warn", "timeout", "kick":
	default:
		return fail(c, fiber.StatusBadRequest, "Choose what automod should do.")
	}
	if cfg.MentionLimit < 0 || cfg.MentionLimit > 50 || cfg.CapsPercent < 0 || cfg.CapsPercent > 100 || cfg.CapsMinLength < 0 || cfg.CapsMinLength > 200 {
		return fail(c, fiber.StatusBadRequest, "Check the mention and caps limits.")
	}
	if cfg.TimeoutSeconds < 60 || cfg.TimeoutSeconds > int(domain.MaxDiscordTimeout.Seconds()) {
		return fail(c, fiber.StatusBadRequest, "Automod timeouts must be between 1 minute and 28 days.")
	}
	if cfg.AIEnabled && !s.automodAIEnabled() {
		return fail(c, fiber.StatusBadRequest, "AI-augmented auto-moderation is not configured on this bot.")
	}
	words := make([]string, 0, len(cfg.BadWords))
	for _, word := range cfg.BadWords {
		word = strings.ToLower(strings.TrimSpace(word))
		if word == "" {
			continue
		}
		if len(word) > domain.MaxBadWordLen || strings.ContainsAny(word, "\n\t") {
			return fail(c, fiber.StatusBadRequest, "Each blocked word must be 40 characters or fewer.")
		}
		words = append(words, word)
	}
	if len(words) > domain.MaxBadWords {
		return fail(c, fiber.StatusBadRequest, "Keep the blocked word list to 100 entries.")
	}
	cfg.BadWords = words
	categories, err := automodai.CleanIgnored(cfg.IgnoredAICategories)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "Choose a category the moderation model uses.")
	}
	cfg.IgnoredAICategories = categories
	if !idList(cfg.IgnoredChannelIDs, 50) || !idList(cfg.IgnoredRoleIDs, 50) {
		return fail(c, fiber.StatusBadRequest, "Ignored channels or roles contain an invalid id.")
	}
	if err := s.store.SaveAutomod(c.UserContext(), cfg); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save automod.")
	}
	saved, err := s.store.GetAutomod(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save automod.")
	}
	return c.JSON(saved)
}

func (s *Server) putLogging(c *fiber.Ctx) error {
	var cfg store.LogConfig
	if err := c.BodyParser(&cfg); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	cfg.GuildID = c.Params("guildID")
	if !optionalID(cfg.ChannelID) {
		return fail(c, fiber.StatusBadRequest, "Choose a log channel.")
	}
	existing, err := s.store.GetLogConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save logging.")
	}
	cfg.Enabled = flagOr(c.Body(), "enabled", existing.Enabled)
	if err := s.store.SaveLogConfig(c.UserContext(), cfg); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save logging.")
	}
	saved, err := s.store.GetLogConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save logging.")
	}
	return c.JSON(saved)
}

func (s *Server) putStarboard(c *fiber.Ctx) error {
	var board store.Starboard
	if err := c.BodyParser(&board); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	board.GuildID = c.Params("guildID")
	if board.IgnoredChannelIDs == nil {
		board.IgnoredChannelIDs = []string{}
	}
	emoji, err := domain.CleanStarEmoji(board.Emoji)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	board.Emoji = emoji
	if err := domain.ValidateStarboard(board.Enabled, board.ChannelID, board.Emoji, board.Threshold, board.IgnoredChannelIDs); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.store.SaveStarboard(c.UserContext(), board); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save the starboard.")
	}
	saved, err := s.store.GetStarboard(c.UserContext(), board.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save the starboard.")
	}
	return c.JSON(saved)
}

func (s *Server) levels(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	page := c.QueryInt("page", 1)
	rows, total, err := s.store.Leaderboard(c.UserContext(), guildID, page)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load the leaderboard.")
	}
	events, err := s.store.ListLevelEvents(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load level ups.")
	}
	if page < 1 {
		page = 1
	}
	return c.JSON(fiber.Map{
		"leaderboard": rows,
		"total":       total,
		"page":        page,
		"events":      events,
	})
}

func (s *Server) putLevels(c *fiber.Ctx) error {
	var body store.LevelSettings
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	body.GuildID = c.Params("guildID")
	if body.Rewards == nil {
		body.Rewards = []store.LevelReward{}
	}
	if body.IgnoredChannelIDs == nil {
		body.IgnoredChannelIDs = []string{}
	}
	if body.IgnoredRoleIDs == nil {
		body.IgnoredRoleIDs = []string{}
	}
	cleaned, err := domain.ValidateLevels(body.GuildID, levelConfig(body))
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	body.XPMin = cleaned.XPMin
	body.XPMax = cleaned.XPMax
	body.Announce = cleaned.Announce
	body.AnnounceChannelID = cleaned.AnnounceChannelID
	body.Message = cleaned.Message
	body.IgnoredChannelIDs = cleaned.IgnoredChannelIDs
	body.IgnoredRoleIDs = cleaned.IgnoredRoleIDs
	body.Rewards = storeRewards(cleaned.Rewards)
	existing, err := s.store.GetLevels(c.UserContext(), body.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save levels.")
	}
	if err := s.requireRolesBelow(c, addedIDs(rewardRoleIDs(body.Rewards), rewardRoleIDs(existing.Rewards))...); err != nil {
		return failWith(c, err)
	}
	if err := s.store.SaveLevels(c.UserContext(), body); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save levels.")
	}
	saved, err := s.store.GetLevels(c.UserContext(), body.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save levels.")
	}
	return c.JSON(saved)
}

func (s *Server) resetLevels(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	members, err := s.store.BackupAndClearLevels(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not reset levels.")
	}
	s.syncLevelMembers(c, guildID, members, false)
	return c.JSON(fiber.Map{"members": len(members)})
}

func (s *Server) restoreLevels(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	members, err := s.store.RestoreLevels(c.UserContext(), guildID)
	if errors.Is(err, store.ErrNoLevelBackup) {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not restore levels.")
	}
	s.syncLevelMembers(c, guildID, members, true)
	return c.JSON(fiber.Map{"members": len(members)})
}

func (s *Server) syncLevelMembers(c *fiber.Ctx, guildID string, members []store.LevelMember, useXP bool) {
	if s.bot == nil || len(members) == 0 {
		return
	}
	cfg, err := s.store.GetLevels(c.UserContext(), guildID)
	if err != nil {
		s.log.Warn("level roles", "guild", guildID, "err", err)
		return
	}
	s.bot.SyncLevelMembers(guildID, members, cfg.Rewards, cfg.ReplaceRewards, useXP)
}

func levelConfig(body store.LevelSettings) domain.LevelConfig {
	rewards := make([]domain.LevelReward, 0, len(body.Rewards))
	for _, reward := range body.Rewards {
		rewards = append(rewards, domain.LevelReward{Level: reward.Level, RoleID: reward.RoleID})
	}
	return domain.LevelConfig{
		Enabled:           body.Enabled,
		XPMin:             body.XPMin,
		XPMax:             body.XPMax,
		RateCount:         body.RateCount,
		RateSeconds:       body.RateSeconds,
		VoiceXP:           body.VoiceXP,
		Announce:          body.Announce,
		AnnounceChannelID: body.AnnounceChannelID,
		Message:           body.Message,
		AnnounceMinLevel:  body.AnnounceMinLevel,
		AnnounceMultiple:  body.AnnounceMultiple,
		RewardOnly:        body.RewardOnly,
		ReplaceRewards:    body.ReplaceRewards,
		IgnoredChannelIDs: body.IgnoredChannelIDs,
		IgnoredRoleIDs:    body.IgnoredRoleIDs,
		Rewards:           rewards,
	}
}

func storeRewards(rewards []domain.LevelReward) []store.LevelReward {
	out := make([]store.LevelReward, 0, len(rewards))
	for _, reward := range rewards {
		out = append(out, store.LevelReward{Level: reward.Level, RoleID: reward.RoleID})
	}
	return out
}

func (s *Server) putConfessions(c *fiber.Ctx) error {
	var cfg store.ConfessionConfig
	if err := c.BodyParser(&cfg); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	cfg.GuildID = c.Params("guildID")
	existing, err := s.store.GetConfessionConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save confessions.")
	}
	cfg.Enabled = flagOr(c.Body(), "enabled", existing.Enabled)
	if err := s.store.SaveConfessionConfig(c.UserContext(), cfg); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save confessions.")
	}
	saved, err := s.store.GetConfessionConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save confessions.")
	}
	if s.bot != nil && s.bot.Ready() {
		if err := s.bot.SyncConfessionButtons(c.UserContext(), cfg.GuildID, saved.Enabled); err != nil {
			return fail(c, confessionButtonStatus(err), err.Error())
		}
	}
	return c.JSON(saved)
}

func (s *Server) createConfessionRoom(c *fiber.Ctx) error {
	var room store.ConfessionRoom
	if err := c.BodyParser(&room); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	guildID := c.Params("guildID")
	name, err := domain.CleanConfessionRoomName(room.Name)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := domain.ValidateConfessionChannels(room.ReviewChannelID, room.ChannelID, room.LogChannelID); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	rooms, err := s.store.ListConfessionRooms(c.UserContext(), guildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save confession room.")
	}
	if len(rooms) >= domain.MaxConfessionRooms {
		return fail(c, fiber.StatusBadRequest, "A server can have up to "+strconv.Itoa(domain.MaxConfessionRooms)+" confession rooms.")
	}
	room.GuildID = guildID
	room.Name = name
	room.ButtonMessageID = ""
	created, err := s.store.CreateConfessionRoom(c.UserContext(), room)
	if err != nil {
		if errors.Is(err, store.ErrConfessionRoomTaken) {
			return fail(c, fiber.StatusBadRequest, "Another confession room already uses that name or confessions channel.")
		}
		return fail(c, fiber.StatusInternalServerError, "Could not save confession room.")
	}
	if s.bot != nil && s.bot.Ready() {
		cfg, err := s.store.GetConfessionConfig(c.UserContext(), guildID)
		if err != nil {
			return fail(c, fiber.StatusInternalServerError, "Could not load confessions.")
		}
		placed, err := s.bot.PlaceConfessionButtons(c.UserContext(), cfg.Enabled, store.ConfessionRoom{GuildID: guildID}, created)
		if err != nil {
			return fail(c, confessionButtonStatus(err), err.Error())
		}
		created = placed
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (s *Server) updateConfessionRoom(c *fiber.Ctx) error {
	roomID, err := strconv.ParseInt(c.Params("roomID"), 10, 64)
	if err != nil || roomID < 1 {
		return fail(c, fiber.StatusBadRequest, "Invalid confession room id.")
	}
	var body store.ConfessionRoom
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	guildID := c.Params("guildID")
	name, err := domain.CleanConfessionRoomName(body.Name)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := domain.ValidateConfessionChannels(body.ReviewChannelID, body.ChannelID, body.LogChannelID); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	existing, err := s.store.GetConfessionRoom(c.UserContext(), guildID, roomID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Confession room not found.")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save confession room.")
	}
	next := existing
	next.Name = name
	next.ReviewChannelID = body.ReviewChannelID
	next.ChannelID = body.ChannelID
	next.LogChannelID = body.LogChannelID
	saved, err := s.store.UpdateConfessionRoom(c.UserContext(), next)
	if err != nil {
		if errors.Is(err, store.ErrConfessionRoomTaken) {
			return fail(c, fiber.StatusBadRequest, "Another confession room already uses that name or confessions channel.")
		}
		return fail(c, fiber.StatusInternalServerError, "Could not save confession room.")
	}
	if s.bot != nil && s.bot.Ready() {
		cfg, err := s.store.GetConfessionConfig(c.UserContext(), guildID)
		if err != nil {
			return fail(c, fiber.StatusInternalServerError, "Could not load confessions.")
		}
		placed, err := s.bot.PlaceConfessionButtons(c.UserContext(), cfg.Enabled, existing, saved)
		if err != nil {
			return fail(c, confessionButtonStatus(err), err.Error())
		}
		saved = placed
	}
	return c.JSON(saved)
}

func (s *Server) deleteConfessionRoom(c *fiber.Ctx) error {
	roomID, err := strconv.ParseInt(c.Params("roomID"), 10, 64)
	if err != nil || roomID < 1 {
		return fail(c, fiber.StatusBadRequest, "Invalid confession room id.")
	}
	guildID := c.Params("guildID")
	existing, err := s.store.GetConfessionRoom(c.UserContext(), guildID, roomID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Confession room not found.")
	}
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete confession room.")
	}
	if s.bot != nil && s.bot.Ready() {
		s.bot.RetireConfessionRoom(c.UserContext(), existing)
	}
	if err := s.store.DeleteConfessionRoom(c.UserContext(), guildID, roomID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fail(c, fiber.StatusNotFound, "Confession room not found.")
		}
		return fail(c, fiber.StatusInternalServerError, "Could not delete confession room.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func confessionButtonStatus(err error) int {
	if err != nil && (err.Error() == "Could not save confessions." || err.Error() == "Could not load confession rooms.") {
		return fiber.StatusInternalServerError
	}
	return fiber.StatusBadGateway
}

func (s *Server) listTickets(c *fiber.Ctx) error {
	open, closed, err := s.store.ListTickets(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load tickets.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not save tickets.")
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
		if errors.Is(err, store.ErrTicketChannelUnknown) || errors.Is(err, store.ErrTicketChannelBusy) || err.Error() == "Ticket channel names have to be different." {
			return fail(c, fiber.StatusBadRequest, err.Error())
		}
		return fail(c, fiber.StatusInternalServerError, "Could not save tickets.")
	}
	saved, err := s.store.GetTicketConfig(c.UserContext(), cfg.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save tickets.")
	}
	return c.JSON(saved)
}

func (s *Server) postTicketPanel(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	cfg, err := s.store.GetTicketConfig(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load tickets.")
	}
	if err := domain.TicketPanelReady(cfg.PanelChannelID, ticketLanes(cfg.Channels)); err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.bot.PostTicketPanel(c.Params("guildID")); err != nil {
		code := fiber.StatusBadGateway
		switch err.Error() {
		case "Choose a panel channel.", "Turn on a ticket channel with a category and a support role.", "Choose a category for ticket channels.", "The support role is missing. Pick it again in the dashboard.", "This category is full. Discord allows 50 channels in a category. Close or delete a ticket, then try again.":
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

func (s *Server) createSetupChannel(c *fiber.Ctx) error {
	var body struct {
		Name    string `json:"name"`
		Purpose string `json:"purpose"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	name, err := domain.NormalizeChannelName(body.Name)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	kind, topic, private, ok := domain.ClassifySetup(body.Purpose)
	if !ok {
		return fail(c, fiber.StatusBadRequest, "Choose a channel the dashboard can create.")
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	var id string
	var created bool
	if kind == "category" {
		id, name, created, err = s.bot.EnsureCategory(c.Params("guildID"), name)
	} else {
		spec := domain.SetupChannel{Name: name, Topic: topic, Private: private}
		var staff []string
		var userID string
		if spec.Private {
			session := c.Locals("session").(store.Session)
			userID = session.UserID
			guild, guildErr := s.store.GetGuild(c.UserContext(), c.Params("guildID"))
			if guildErr == nil {
				staff = []string{guild.ModRoleID, guild.AdminRoleID}
			}
		}
		id, name, created, err = s.bot.EnsureTextChannel(c.Params("guildID"), spec, staff, userID)
	}
	if err != nil {
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	s.forgetGuildMeta(c.Params("guildID"))
	status := fiber.StatusOK
	if created {
		status = fiber.StatusCreated
	}
	return c.Status(status).JSON(fiber.Map{"id": id, "name": name, "created": created})
}

func (s *Server) createRole(c *fiber.Ctx) error {
	var body struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	name, err := domain.CleanRoleName(body.Name)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	id, name, position, created, err := s.bot.EnsureRole(c.Params("guildID"), name)
	if err != nil {
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	s.forgetGuildMeta(c.Params("guildID"))
	status := fiber.StatusOK
	if created {
		status = fiber.StatusCreated
	}
	return c.Status(status).JSON(roleDTO{ID: id, Name: name, Position: position, Managed: false, Created: created})
}

func (s *Server) commands(c *fiber.Ctx) error {
	items, err := s.store.ListCommands(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load commands.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not save that command.")
	}
	if err := s.requireRolesBelow(c, addedIDs(roleIDs, existing.RoleIDs)...); err != nil {
		return failWith(c, err)
	}
	body.RoleIDs = roleIDs
	if err := s.store.SaveCommand(c.UserContext(), body); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save that command.")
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
		return fail(c, fiber.StatusInternalServerError, "Could not save dashboard access.")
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
		return nil, errors.New("Discord did not return roles.")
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
	switch err.Error() {
	case "The bot is still connecting to Discord.":
		return fiber.StatusServiceUnavailable
	case "Discord did not return roles.":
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
		return fail(c, fiber.StatusInternalServerError, "Could not delete that command.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

const (
	memberPageSize = 1000
	memberPageCap  = 10
)

func (s *Server) searchMembers(c *fiber.Ctx) error {
	query := strings.TrimSpace(c.Query("q"))
	if len(query) > 32 || strings.ContainsAny(query, "\n\t") {
		return fail(c, fiber.StatusBadRequest, "That name is too long.")
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	members, err := s.guildMembers(c.Params("guildID"))
	if err != nil {
		var rest *discordgo.RESTError
		if errors.As(err, &rest) && rest.Response != nil && rest.Response.StatusCode == fiber.StatusForbidden {
			return fail(c, fiber.StatusForbidden, "Turn on the Server Members Intent, then restart the bot.")
		}
		return fail(c, fiber.StatusBadGateway, "Discord did not return members.")
	}
	type result struct {
		ID          string `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
	}
	out := []result{}
	for _, member := range members {
		username, display, ok := memberLabel(member)
		if !ok || !memberMatches(display, username, query) {
			continue
		}
		out = append(out, result{ID: member.User.ID, Username: username, DisplayName: display})
	}
	sort.Slice(out, func(i, j int) bool {
		left := strings.ToLower(out[i].DisplayName)
		right := strings.ToLower(out[j].DisplayName)
		if left == right {
			return out[i].Username < out[j].Username
		}
		return left < right
	})
	return c.JSON(fiber.Map{"members": out})
}

func (s *Server) guildMembers(guildID string) ([]*discordgo.Member, error) {
	var all []*discordgo.Member
	after := ""
	for page := 0; page < memberPageCap; page++ {
		batch, err := s.bot.Session().GuildMembers(guildID, after, memberPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < memberPageSize {
			break
		}
		last := batch[len(batch)-1].User
		if last == nil || last.ID == "" || last.ID == after {
			break
		}
		after = last.ID
	}
	return all, nil
}

func memberLabel(member *discordgo.Member) (username, display string, ok bool) {
	if member == nil || member.User == nil || member.User.ID == "" {
		return "", "", false
	}
	username = member.User.Username
	display = username
	if member.Nick != "" {
		display = member.Nick
	} else if member.User.GlobalName != "" {
		display = member.User.GlobalName
	}
	return username, display, true
}

func memberMatches(display, username, query string) bool {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(display), needle) || strings.Contains(strings.ToLower(username), needle)
}

func (s *Server) requireBot() error {
	if s.bot == nil || !s.bot.Ready() {
		return errors.New("The bot is still connecting to Discord.")
	}
	return nil
}

func (s *Server) rejectIfAnnouncementsOff(c *fiber.Ctx) (bool, error) {
	guild, err := s.store.GetGuild(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return true, fail(c, fiber.StatusInternalServerError, "Could not load announcements.")
	}
	if !guild.AnnouncementsEnabled {
		return true, fail(c, fiber.StatusBadRequest, "Turn announcements on in the dashboard.")
	}
	return false, nil
}

func (s *Server) putAnnouncementsEnabled(c *fiber.Ctx) error {
	return s.putGuildFlag(c, s.store.SetAnnouncementsEnabled)
}

func (s *Server) putReactionsEnabled(c *fiber.Ctx) error {
	return s.putGuildFlag(c, s.store.SetReactionsEnabled)
}

func (s *Server) putGuildFlag(c *fiber.Ctx, save func(context.Context, string, bool) error) error {
	if !flagPresent(c.Body(), "enabled") {
		return fail(c, fiber.StatusBadRequest, "Choose on or off.")
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if err := save(c.UserContext(), c.Params("guildID"), body.Enabled); err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save that setting.")
	}
	return c.JSON(fiber.Map{"enabled": body.Enabled})
}

func flagPresent(raw []byte, key string) bool {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return false
	}
	value, ok := body[key]
	return ok && len(value) > 0 && string(value) != "null"
}

func flagOr(raw []byte, key string, fallback bool) bool {
	if !flagPresent(raw, key) {
		return fallback
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return fallback
	}
	var on bool
	if err := json.Unmarshal(body[key], &on); err != nil {
		return fallback
	}
	return on
}

func optionalID(id string) bool {
	return domain.OptionalSnowflake(id)
}

func idList(ids []string, max int) bool {
	if len(ids) > max {
		return false
	}
	for _, id := range ids {
		if !domain.ValidSnowflake(id) {
			return false
		}
	}
	return true
}

func pathID(c *fiber.Ctx, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Params(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func validEmoji(emoji string) bool {
	if emoji == "" || len(emoji) > 64 || strings.ContainsAny(emoji, " \n\t") {
		return false
	}
	if strings.Contains(emoji, ":") {
		name, id, ok := strings.Cut(emoji, ":")
		return ok && name != "" && !strings.Contains(id, ":") && domain.ValidSnowflake(id)
	}
	return true
}
