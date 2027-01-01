package api

import (
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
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
		return s.serverError(c, err, "Could not load this server.")
	}
	counts, err := s.store.Counts(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load this server.")
	}
	nextKick, err := s.store.NextPendingKick(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load this server.")
	}
	channels, categories, roles, emojis, err := s.guildMeta(guildID)
	if err != nil {
		s.log.Warn("discord metadata", "guild", guildID, "err", err)
	}
	gate, err := s.store.GetGate(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load the application.")
	}
	automod, err := s.store.GetAutomod(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load automod.")
	}
	logs, err := s.store.GetLogConfig(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load logging.")
	}
	escalationRoles, err := s.store.ListEscalationRoles(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load escalation roles.")
	}
	starboard, err := s.store.GetStarboard(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load the starboard.")
	}
	levels, err := s.store.GetLevels(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load levels.")
	}
	confessions, err := s.store.GetConfessionConfig(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load confessions.")
	}
	confessionRooms, err := s.store.ListConfessionRooms(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load confession rooms.")
	}
	tickets, err := s.store.GetTicketConfig(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load tickets.")
	}
	birthdays, err := s.store.GetBirthdayConfig(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load birthdays.")
	}
	channelLocks, err := s.store.GetChannelLockConfig(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load channel lock settings.")
	}
	mutes, err := s.store.GetMuteConfig(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load mute settings.")
	}
	releaseNotes, err := s.store.GetReleaseNotes(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load release notes.")
	}
	managerRoles, err := s.store.ManagerRoleIDs(ctx, guildID)
	if err != nil {
		return s.serverError(c, err, "Could not load dashboard access.")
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
		"channelLocks":    channelLocks,
		"mutes":           mutes,
		"releaseNotes":    releaseNotes,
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
	if s.bot != nil {
		s.bot.ForgetSetup(guildID)
	}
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
