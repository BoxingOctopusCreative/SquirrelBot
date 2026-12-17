package api

import (
	"context"
	"errors"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

type reactionSetBody struct {
	ChannelID    string   `json:"channelId"`
	Body         string   `json:"body"`
	Embed        bool     `json:"embed"`
	EmbedTitle   string   `json:"embedTitle"`
	EmbedColor   int      `json:"embedColor"`
	AllowRoleIDs []string `json:"allowRoleIds"`
	BlockRoleIDs []string `json:"blockRoleIds"`
}

func (s *Server) reactionSets(c *fiber.Ctx) error {
	sets, err := s.store.ListReactionSets(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load reaction roles.")
	}
	return c.JSON(fiber.Map{"sets": sets})
}

func readReactionSet(c *fiber.Ctx) (store.ReactionSet, error) {
	var body reactionSetBody
	if err := c.BodyParser(&body); err != nil {
		return store.ReactionSet{}, errors.New("Could not read that request.")
	}
	if !domain.ValidSnowflake(body.ChannelID) {
		return store.ReactionSet{}, errors.New("Pick a channel for this role set.")
	}
	text, title, err := domain.CleanReactionSet(body.Body, body.EmbedTitle, body.EmbedColor)
	if err != nil {
		return store.ReactionSet{}, err
	}
	allow, ok := reactionGateRoles(body.AllowRoleIDs)
	if !ok {
		return store.ReactionSet{}, errors.New("The allowed roles list has an invalid role, or more than 50 roles.")
	}
	block, ok := reactionGateRoles(body.BlockRoleIDs)
	if !ok {
		return store.ReactionSet{}, errors.New("The blocked roles list has an invalid role, or more than 50 roles.")
	}
	if !body.Embed {
		title, body.EmbedColor = "", 0
	}
	return store.ReactionSet{
		GuildID: c.Params("guildID"), ChannelID: body.ChannelID, Body: text,
		Embed: body.Embed, EmbedTitle: title, EmbedColor: body.EmbedColor,
		AllowRoleIDs: allow, BlockRoleIDs: block,
	}, nil
}

func reactionGateRoles(ids []string) ([]string, bool) {
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, idList(out, domain.MaxReactionGateRoles)
}

func (s *Server) createReactionSet(c *fiber.Ctx) error {
	set, err := readReactionSet(c)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	count, err := s.store.CountReactionSets(c.UserContext(), set.GuildID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save that role set.")
	}
	if count >= domain.MaxReactionSets {
		return fail(c, fiber.StatusBadRequest, "A server can have 50 role sets. Delete one before adding another.")
	}
	messageID, err := s.bot.PublishReactionPanel(set.ChannelID, "", s.reactionView(set))
	if err != nil {
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	set.MessageID = messageID
	created, err := s.store.CreateReactionSet(c.UserContext(), set)
	if err != nil {
		s.bot.RemoveReactionPanel(set.ChannelID, messageID)
		return fail(c, fiber.StatusInternalServerError, "Could not save that role set.")
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (s *Server) updateReactionSet(c *fiber.Ctx) error {
	id, ok := pathID(c, "setID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	}
	next, err := readReactionSet(c)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	current, err := s.store.GetReactionSet(c.UserContext(), next.GuildID, id)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	} else if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save that role set.")
	}
	next.ID = current.ID
	next.Roles = current.Roles
	next.MessageID = current.MessageID
	if next.ChannelID != current.ChannelID {
		next.MessageID = ""
	}
	messageID, fresh, err := s.publishReactionSet(next)
	if err != nil {
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	next.MessageID = messageID
	if err := s.store.UpdateReactionSet(c.UserContext(), next); err != nil {
		if fresh {
			s.bot.RemoveReactionPanel(next.ChannelID, messageID)
		}
		return fail(c, fiber.StatusInternalServerError, "Could not save that role set.")
	}
	if fresh && current.MessageID != "" {
		s.bot.RemoveReactionPanel(current.ChannelID, current.MessageID)
	}
	return c.JSON(next)
}

func (s *Server) deleteReactionSet(c *fiber.Ctx) error {
	id, ok := pathID(c, "setID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	}
	set, err := s.store.DeleteReactionSet(c.UserContext(), c.Params("guildID"), id)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	} else if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete that role set.")
	}
	if s.bot != nil && s.bot.Ready() {
		s.bot.RemoveReactionPanel(set.ChannelID, set.MessageID)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) createReactionRole(c *fiber.Ctx) error {
	setID, ok := pathID(c, "setID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	}
	var body struct {
		Emoji  string `json:"emoji"`
		RoleID string `json:"roleId"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	emoji, err := s.reactionEmoji(c.Params("guildID"), body.Emoji)
	if err != nil || !domain.ValidSnowflake(body.RoleID) {
		if err == nil {
			err = errors.New("Choose an emoji and a role.")
		}
		return fail(c, fiber.StatusBadRequest, err.Error())
	}
	body.Emoji = emoji
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	set, err := s.store.GetReactionSet(c.UserContext(), c.Params("guildID"), setID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	} else if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not save that reaction role.")
	}
	if set.MessageID == "" {
		return fail(c, fiber.StatusBadRequest, "Save this role set to post its message first.")
	}
	existed := false
	held := []string{}
	for _, item := range set.Roles {
		held = append(held, item.RoleID)
		if item.Emoji == body.Emoji {
			existed = true
		}
	}
	if err := s.requireRolesBelow(c, addedIDs([]string{body.RoleID}, held)...); err != nil {
		return failWith(c, err)
	}
	if !existed && len(set.Roles) >= domain.MaxReactionRoles {
		return fail(c, fiber.StatusBadRequest, "A message can hold 20 reactions. Add another role set for more roles.")
	}
	if err := s.bot.PlaceReaction(set.GuildID, set.ChannelID, set.MessageID, body.Emoji, body.RoleID); err != nil {
		return fail(c, fiber.StatusBadGateway, err.Error())
	}
	saved, err := s.store.AddReactionRole(c.UserContext(), store.ReactionRole{
		GuildID: set.GuildID, SetID: set.ID, Emoji: body.Emoji, RoleID: body.RoleID,
	})
	if err != nil {
		if !existed {
			s.bot.LiftReaction(set.ChannelID, set.MessageID, body.Emoji)
		}
		return fail(c, fiber.StatusInternalServerError, "Could not save that reaction role.")
	}
	s.refreshReactionSet(c.UserContext(), set.GuildID, set.ID)
	return c.Status(fiber.StatusCreated).JSON(saved)
}

func (s *Server) deleteReactionRole(c *fiber.Ctx) error {
	setID, ok := pathID(c, "setID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	}
	id, ok := pathID(c, "reactionID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown reaction role.")
	}
	guildID := c.Params("guildID")
	set, err := s.store.GetReactionSet(c.UserContext(), guildID, setID)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown role set.")
	} else if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete that reaction role.")
	}
	item, err := s.store.DeleteReactionRole(c.UserContext(), guildID, setID, id)
	if errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown reaction role.")
	} else if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not delete that reaction role.")
	}
	if s.bot != nil && s.bot.Ready() {
		s.bot.LiftReaction(set.ChannelID, set.MessageID, item.Emoji)
		s.refreshReactionSet(c.UserContext(), guildID, setID)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// publishReactionSet edits the set's message, or posts a new one with every reaction when
// MessageID is blank or the old message is gone. fresh is true when a new message was posted.
func (s *Server) publishReactionSet(set store.ReactionSet) (string, bool, error) {
	messageID, err := s.bot.PublishReactionPanel(set.ChannelID, set.MessageID, s.reactionView(set))
	if err != nil {
		return "", false, err
	}
	if messageID == set.MessageID {
		return messageID, false, nil
	}
	for _, item := range set.Roles {
		if err := s.bot.PlaceReaction(set.GuildID, set.ChannelID, messageID, item.Emoji, item.RoleID); err != nil {
			s.bot.RemoveReactionPanel(set.ChannelID, messageID)
			return "", false, err
		}
	}
	return messageID, true, nil
}

func (s *Server) refreshReactionSet(ctx context.Context, guildID string, setID int64) {
	set, err := s.store.GetReactionSet(ctx, guildID, setID)
	if err != nil {
		s.log.Warn("reaction panel", "guild", guildID, "err", err)
		return
	}
	messageID, fresh, err := s.publishReactionSet(set)
	if err != nil {
		s.log.Warn("reaction panel", "guild", guildID, "err", err)
		return
	}
	if fresh {
		if err := s.store.SetReactionSetMessage(ctx, guildID, setID, messageID); err != nil {
			s.bot.RemoveReactionPanel(set.ChannelID, messageID)
			s.log.Warn("reaction panel", "guild", guildID, "err", err)
		}
	}
}

// reactionEmoji keeps a unicode emoji and rewrites a server emoji to the name Discord has now.
// A custom emoji has to belong to this guild.
func (s *Server) reactionEmoji(guildID, emoji string) (string, error) {
	emoji = strings.TrimSpace(emoji)
	if !validEmoji(emoji) {
		return "", errors.New("Choose an emoji and a role.")
	}
	_, id, custom := domain.SplitCustomEmoji(emoji)
	if !custom {
		return emoji, nil
	}
	if s.bot == nil || s.bot.Session() == nil {
		return "", errors.New("I could not load this server's emoji.")
	}
	found, err := s.bot.Session().GuildEmojis(guildID)
	if err != nil {
		return "", errors.New("I could not load this server's emoji.")
	}
	for _, item := range found {
		if item != nil && item.ID == id && item.Name != "" {
			return item.Name + ":" + item.ID, nil
		}
	}
	return "", errors.New("Choose an emoji from this server.")
}

func (s *Server) reactionView(set store.ReactionSet) domain.ReactionPanel {
	names := map[string]string{}
	if len(set.Roles) > 0 {
		found, err := s.bot.RoleNames(set.GuildID)
		if err != nil {
			s.log.Warn("reaction role names", "guild", set.GuildID, "err", err)
		} else {
			names = found
		}
	}
	animated := map[string]bool{}
	if s.bot != nil && s.bot.Session() != nil {
		emojis, err := s.bot.Session().GuildEmojis(set.GuildID)
		if err != nil {
			s.log.Warn("reaction emoji", "guild", set.GuildID, "err", err)
		}
		for _, emoji := range emojis {
			if emoji != nil && emoji.ID != "" {
				animated[emoji.ID] = emoji.Animated
			}
		}
	}
	lines := make([]domain.ReactionLine, len(set.Roles))
	for i, item := range set.Roles {
		_, id, custom := domain.SplitCustomEmoji(item.Emoji)
		lines[i] = domain.ReactionLine{Emoji: item.Emoji, RoleName: names[item.RoleID], Animated: custom && animated[id]}
	}
	return domain.ReactionPanelView(set.Body, set.EmbedTitle, set.EmbedColor, set.Embed, lines)
}
