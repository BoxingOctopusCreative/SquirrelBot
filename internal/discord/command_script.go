package discord

import (
	"errors"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func splitCommand(content, prefix string) (name string, args []string, argsText string, ok bool) {
	body := strings.TrimSpace(strings.TrimPrefix(content, prefix))
	fields := strings.Fields(body)
	if len(fields) == 0 {
		return "", nil, "", false
	}
	name = strings.ToLower(fields[0])
	if len(fields) == 1 {
		return name, []string{}, "", true
	}
	argsText = strings.TrimSpace(body[len(fields[0]):])
	return name, fields[1:], argsText, true
}

func commandAuthor(m *discordgo.MessageCreate) (name, display string, roles []string) {
	name = m.Author.Username
	display = name
	if m.Author.GlobalName != "" {
		display = m.Author.GlobalName
	}
	if m.Member != nil {
		if m.Member.Nick != "" {
			display = m.Member.Nick
		}
		roles = append([]string{}, m.Member.Roles...)
	}
	if roles == nil {
		roles = []string{}
	}
	return name, display, roles
}

func (b *Bot) commandRoles(guildID string, ids []string) ([]script.Role, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw, err := b.session.GuildRoles(guildID)
	if err != nil {
		return nil, err
	}
	want := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	out := make([]script.Role, 0, len(ids))
	for _, role := range raw {
		if role == nil || role.Managed || role.ID == guildID {
			continue
		}
		if _, ok := want[role.ID]; !ok {
			continue
		}
		out = append(out, script.Role{ID: role.ID, Name: role.Name})
	}
	return out, nil
}

func (b *Bot) applyCommandEffect(s *discordgo.Session, m *discordgo.MessageCreate, command string, effect script.Effect) error {
	switch effect.Op {
	case script.OpTimer:
		ctx, cancel := contextTimeout()
		defer cancel()
		err := b.store.AddCommandTimer(ctx, store.CommandTimer{
			GuildID: m.GuildID, CommandName: command, UserID: m.Author.ID,
			Content: effect.Value, Embeds: effect.Embeds,
			IntervalSeconds: effect.Seconds, Repeating: effect.Repeat,
		})
		if errors.Is(err, store.ErrTooManyTimers) {
			return errTooManyTimers
		}
		return err
	case script.OpStopTimers:
		ctx, cancel := contextTimeout()
		defer cancel()
		_, err := b.store.StopCommandTimers(ctx, m.GuildID, command, m.Author.ID)
		return err
	case script.OpReply:
		return sendScripted(s, m.ChannelID, effect)
	case script.OpDM:
		target := m.Author.ID
		if effect.Target != "" {
			target = effect.Target
		}
		channel, err := s.UserChannelCreate(target)
		if err == nil {
			err = sendScripted(s, channel.ID, effect)
		}
		if err != nil {
			if effect.Target != "" {
				return errDMMemberClosed
			}
			return errDMClosed
		}
		return nil
	case script.OpReact:
		if err := s.MessageReactionAdd(m.ChannelID, m.ID, effect.Value); err != nil {
			return err
		}
		return nil
	case script.OpDelete:
		if err := s.ChannelMessageDelete(m.ChannelID, m.ID); err != nil {
			return err
		}
		return nil
	case script.OpAddRole:
		if err := b.canAssign(m.GuildID, effect.Value); err != nil {
			return err
		}
		return s.GuildMemberRoleAdd(m.GuildID, m.Author.ID, effect.Value, discordgo.WithAuditLogReason(domain.AuditReason("custom command")))
	case script.OpRemoveRole:
		if err := b.canAssign(m.GuildID, effect.Value); err != nil {
			return err
		}
		return s.GuildMemberRoleRemove(m.GuildID, m.Author.ID, effect.Value, discordgo.WithAuditLogReason(domain.AuditReason("custom command")))
	default:
		return errors.New("I could not run that command.")
	}
}

var (
	errDMClosed       = errors.New("I could not DM you. Your DMs from this server may be turned off.")
	errDMMemberClosed = errors.New("I could not DM that member. Their DMs from this server may be turned off.")
	errTooManyTimers  = errors.New("You have too many timers running in this server. Stop one first.")
)

// commandBody returns the message with its trigger removed: the server prefix, or a
// mention of the bot at the start. ok is false when the message is not a command.
func commandBody(content, prefix, selfID string) (string, bool) {
	if prefix != "" && strings.HasPrefix(content, prefix) {
		return strings.TrimPrefix(content, prefix), true
	}
	if selfID == "" {
		return "", false
	}
	trimmed := strings.TrimSpace(content)
	for _, mention := range []string{"<@" + selfID + ">", "<@!" + selfID + ">"} {
		if strings.HasPrefix(trimmed, mention) {
			return strings.TrimPrefix(trimmed, mention), true
		}
	}
	return "", false
}

// commandMentions lists the members a command message mentioned, without bots.
func commandMentions(m *discordgo.MessageCreate) []script.Member {
	out := []script.Member{}
	seen := map[string]bool{}
	for _, user := range m.Mentions {
		if user == nil || user.Bot || seen[user.ID] {
			continue
		}
		seen[user.ID] = true
		display := user.Username
		if user.GlobalName != "" {
			display = user.GlobalName
		}
		out = append(out, script.Member{ID: user.ID, Name: user.Username, Display: display})
	}
	return out
}

func sendPlain(s *discordgo.Session, channelID, content string) error {
	_, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content:         content,
		AllowedMentions: noMentions,
	})
	return err
}

// sendScripted sends a reply or DM a script built: its text, its embeds, or both.
func sendScripted(s *discordgo.Session, channelID string, effect script.Effect) error {
	_, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content:         effect.Value,
		Embeds:          scriptEmbeds(effect.Embeds),
		AllowedMentions: noMentions,
	})
	return err
}

func scriptEmbeds(in []script.Embed) []*discordgo.MessageEmbed {
	if len(in) == 0 {
		return nil
	}
	out := make([]*discordgo.MessageEmbed, 0, len(in))
	for _, e := range in {
		embed := &discordgo.MessageEmbed{
			Title:       e.Title,
			Description: e.Description,
			URL:         e.URL,
			Color:       e.Color,
			Timestamp:   e.Timestamp,
		}
		if e.Footer != "" {
			embed.Footer = &discordgo.MessageEmbedFooter{Text: e.Footer, IconURL: e.FooterIcon}
		}
		if e.Author != "" {
			embed.Author = &discordgo.MessageEmbedAuthor{Name: e.Author, URL: e.AuthorURL, IconURL: e.AuthorIcon}
		}
		if e.Image != "" {
			embed.Image = &discordgo.MessageEmbedImage{URL: e.Image}
		}
		if e.Thumbnail != "" {
			embed.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: e.Thumbnail}
		}
		for _, f := range e.Fields {
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: f.Name, Value: f.Value, Inline: f.Inline})
		}
		out = append(out, embed)
	}
	return out
}

func publicEffectError(err error) string {
	message := script.ErrorText(err)
	if message == "" || strings.Contains(message, "HTTP") || strings.Contains(message, "{") {
		return "Discord refused that action."
	}
	return message
}
