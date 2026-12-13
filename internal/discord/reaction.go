package discord

import (
	"context"
	"errors"
	"net/url"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) onReactionAdd(s *discordgo.Session, event *discordgo.MessageReactionAdd) {
	b.applyReaction(event.GuildID, event.ChannelID, event.UserID, event.MessageID, event.Emoji, true, event.Member)
}

func (b *Bot) onReactionRemove(s *discordgo.Session, event *discordgo.MessageReactionRemove) {
	b.applyReaction(event.GuildID, event.ChannelID, event.UserID, event.MessageID, event.Emoji, false, nil)
}

func (b *Bot) applyReaction(guildID, channelID, userID, messageID string, emoji discordgo.Emoji, added bool, member *discordgo.Member) {
	if guildID == "" || userID == "" || channelID == "" {
		return
	}
	if b.session.State.User != nil && userID == b.session.State.User.ID {
		return
	}
	if member != nil && member.User != nil && member.User.Bot {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	b.grantReactionRole(ctx, guildID, channelID, userID, messageID, emoji, added, member)
	b.refreshStar(guildID, channelID, messageID, &emoji)
}

func (b *Bot) grantReactionRole(ctx context.Context, guildID, channelID, userID, messageID string, emoji discordgo.Emoji, added bool, member *discordgo.Member) bool {
	key := emojiKey(emoji)
	refusal := messageID + "|" + userID + "|" + key
	if !added && b.refused.seen(refusal) {
		return true
	}
	guild, err := b.store.GetGuild(ctx, guildID)
	if err != nil || !guild.ReactionsEnabled {
		return false
	}
	set, err := b.store.ReactionSetForMessage(ctx, messageID)
	if err != nil || set.GuildID != guildID || len(set.Roles) == 0 {
		return false
	}
	bindings := make([]domain.ReactionBinding, len(set.Roles))
	for i, row := range set.Roles {
		bindings[i] = domain.ReactionBinding{Emoji: row.Emoji, RoleID: row.RoleID}
	}
	roleID, grant, ok := domain.ApplyReaction(bindings, key, added)
	if !ok {
		return false
	}
	if grant && (len(set.AllowRoleIDs) > 0 || len(set.BlockRoleIDs) > 0) {
		if member == nil || member.Roles == nil {
			member, err = b.session.GuildMember(guildID, userID, discordgo.WithContext(ctx))
		}
		if err != nil || member == nil || !domain.MayPickUp(member.Roles, set.AllowRoleIDs, set.BlockRoleIDs) {
			b.refused.mark(refusal)
			if err := b.session.MessageReactionRemove(channelID, messageID, reactionAPIEmoji(key), userID); err != nil {
				b.refused.seen(refusal)
			}
			return true
		}
	}
	if grant {
		if err := b.session.GuildMemberRoleAdd(guildID, userID, roleID); err != nil {
			b.log.Warn("reaction role add", "guild", guildID, "err", err)
		}
		return true
	}
	if err := b.session.GuildMemberRoleRemove(guildID, userID, roleID); err != nil && statusOf(err) != 404 {
		b.log.Warn("reaction role remove", "guild", guildID, "err", err)
	}
	return true
}

// PublishReactionPanel edits messageID, or posts a new message when messageID is blank or gone.
func (b *Bot) PublishReactionPanel(channelID, messageID string, view domain.ReactionPanel) (string, error) {
	content := view.Text
	embeds := []*discordgo.MessageEmbed{}
	if view.Embed {
		content = ""
		embeds = []*discordgo.MessageEmbed{{Title: view.Title, Description: view.Text, Color: view.Color}}
	}
	if messageID != "" {
		edit := discordgo.NewMessageEdit(channelID, messageID)
		edit.Content = &content
		edit.Embeds = &embeds
		edit.AllowedMentions = noMentions
		_, err := b.session.ChannelMessageEditComplex(edit)
		if err == nil {
			return messageID, nil
		}
		if statusOf(err) != 404 {
			return "", errors.New("I could not update the roles message.")
		}
	}
	sent, err := b.session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content: content, Embeds: embeds, AllowedMentions: noMentions,
	})
	if err != nil {
		switch statusOf(err) {
		case 403:
			return "", errors.New("I need permission to send messages in that channel.")
		case 404:
			return "", errors.New("I cannot see that channel.")
		default:
			return "", errors.New("Discord refused the roles message.")
		}
	}
	return sent.ID, nil
}

func (b *Bot) RemoveReactionPanel(channelID, messageID string) {
	if b.session == nil || channelID == "" || messageID == "" {
		return
	}
	_ = b.session.ChannelMessageDelete(channelID, messageID)
}

func (b *Bot) RoleNames(guildID string) (map[string]string, error) {
	roles, err := b.session.GuildRoles(guildID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(roles))
	for _, role := range roles {
		names[role.ID] = role.Name
	}
	return names, nil
}

func (b *Bot) PlaceReaction(guildID, channelID, messageID, emoji, roleID string) error {
	if err := b.canAssign(guildID, roleID); err != nil {
		return err
	}
	if err := b.session.MessageReactionAdd(channelID, messageID, reactionAPIEmoji(emoji)); err != nil {
		switch statusOf(err) {
		case 403:
			return errors.New("I need Add Reactions in that channel, and my role must sit above the role you picked.")
		case 404:
			return errors.New("That message is gone, or I cannot see the channel.")
		default:
			return errors.New("Discord refused that emoji.")
		}
	}
	return nil
}

func (b *Bot) LiftReaction(channelID, messageID, emoji string) {
	if b.session == nil {
		return
	}
	_ = b.session.MessageReactionRemove(channelID, messageID, reactionAPIEmoji(emoji), "@me")
}

// reactionAPIEmoji encodes a server emoji for Discord's reaction route.
// The route treats name:id as one path segment, so the colon has to be escaped.
func reactionAPIEmoji(emoji string) string {
	if _, _, ok := domain.SplitCustomEmoji(emoji); !ok {
		return emoji
	}
	return url.QueryEscape(emoji)
}

func emojiKey(emoji discordgo.Emoji) string {
	if emoji.ID != "" {
		return emoji.Name + ":" + emoji.ID
	}
	return emoji.Name
}
