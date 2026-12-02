package discord

import (
	"errors"
	"strings"

	"github.com/BoxingOctopus/squirrelbot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

// errChannelParent means Discord left the new channel outside the category.
var errChannelParent = errors.New("Discord refused to put that channel in its category.")

func (b *Bot) EnsureTextChannel(guildID string, spec domain.SetupChannel, staffRoleIDs []string, userID, parentID string) (id, name string, created bool, err error) {
	channels, err := b.session.GuildChannels(guildID)
	if err != nil {
		return "", "", false, errors.New("I could not read this server's channels.")
	}
	for _, channel := range channels {
		if channel.Type != discordgo.ChannelTypeGuildText && channel.Type != discordgo.ChannelTypeGuildNews {
			continue
		}
		if strings.EqualFold(channel.Name, spec.Name) {
			return channel.ID, channel.Name, false, nil
		}
	}
	var overwrites []*discordgo.PermissionOverwrite
	if spec.Private {
		overwrites, err = b.privateOverwrites(guildID, staffRoleIDs, userID)
		if err != nil {
			return "", "", false, err
		}
	}
	channel, err := b.createPlacedChannel(guildID, discordgo.GuildChannelCreateData{
		Name: spec.Name, Type: discordgo.ChannelTypeGuildText, Topic: spec.Topic, ParentID: parentID,
	}, overwrites)
	if err != nil {
		if errors.Is(err, errChannelParent) {
			return "", "", false, err
		}
		if statusOf(err) == 403 {
			return "", "", false, errors.New("I need Manage Channels to create that channel.")
		}
		return "", "", false, errors.New("Discord refused that channel.")
	}
	return channel.ID, channel.Name, true, nil
}

// createPlacedChannel creates a text channel in its category, then sets overwrites.
// Overwrites on the create call leave the channel outside the category.
func (b *Bot) createPlacedChannel(guildID string, data discordgo.GuildChannelCreateData, overwrites []*discordgo.PermissionOverwrite) (*discordgo.Channel, error) {
	parentID := data.ParentID
	data.PermissionOverwrites = nil
	channel, err := b.session.GuildChannelCreateComplex(guildID, data)
	if err != nil {
		return nil, err
	}
	if len(overwrites) > 0 {
		if _, err := b.session.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{PermissionOverwrites: overwrites}); err != nil {
			_, _ = b.session.ChannelDelete(channel.ID)
			return nil, err
		}
	}
	if parentID == "" {
		return channel, nil
	}
	placed, err := b.session.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{ParentID: parentID})
	if err != nil || placed == nil || placed.ParentID != parentID {
		_, _ = b.session.ChannelDelete(channel.ID)
		if err != nil {
			return nil, err
		}
		return nil, errChannelParent
	}
	return placed, nil
}

func (b *Bot) EnsureCategory(guildID, name string) (id, nameOut string, created bool, err error) {
	channels, err := b.session.GuildChannels(guildID)
	if err != nil {
		return "", "", false, errors.New("I could not read this server's channels.")
	}
	for _, channel := range channels {
		if channel.Type != discordgo.ChannelTypeGuildCategory {
			continue
		}
		if strings.EqualFold(channel.Name, name) {
			return channel.ID, channel.Name, false, nil
		}
	}
	channel, err := b.session.GuildChannelCreateComplex(guildID, discordgo.GuildChannelCreateData{
		Name: name,
		Type: discordgo.ChannelTypeGuildCategory,
	})
	if err != nil {
		if statusOf(err) == 403 {
			return "", "", false, errors.New("I need Manage Channels to create that category.")
		}
		return "", "", false, errors.New("Discord refused that category.")
	}
	return channel.ID, channel.Name, true, nil
}

func (b *Bot) restoreSetupPrivacy(channel *discordgo.Channel) error {
	ctx, cancel := contextTimeout()
	defer cancel()
	guild, err := b.store.GetGuild(ctx, channel.GuildID)
	if err != nil {
		return err
	}
	overwrites, err := b.privateOverwrites(channel.GuildID, []string{guild.ModRoleID, guild.AdminRoleID}, "")
	if err != nil {
		return err
	}
	_, err = b.session.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{
		ParentID: channel.ParentID, PermissionOverwrites: overwrites,
	})
	return err
}

func (b *Bot) editMessageComponents(channelID, messageID string, components []discordgo.MessageComponent) error {
	if channelID == "" || messageID == "" {
		return nil
	}
	edit := discordgo.NewMessageEdit(channelID, messageID)
	edit.Components = &components
	edit.AllowedMentions = noMentions
	_, err := b.session.ChannelMessageEditComplex(edit)
	return err
}

func (b *Bot) privateOverwrites(guildID string, staffRoleIDs []string, userID string) ([]*discordgo.PermissionOverwrite, error) {
	botRoleID, err := b.ownRoleID(guildID)
	if err != nil {
		return nil, err
	}
	view := int64(discordgo.PermissionViewChannel)
	read := int64(discordgo.PermissionReadMessageHistory)
	botAllow := view | int64(discordgo.PermissionSendMessages) | int64(discordgo.PermissionEmbedLinks) | read
	overwrites := []*discordgo.PermissionOverwrite{{
		ID:   guildID,
		Type: discordgo.PermissionOverwriteTypeRole,
		Deny: view,
	}}
	seen := map[string]bool{guildID: true}
	add := func(id string, kind discordgo.PermissionOverwriteType, allow int64) {
		if id == "" || seen[id] || !domain.ValidSnowflake(id) {
			return
		}
		seen[id] = true
		overwrites = append(overwrites, &discordgo.PermissionOverwrite{
			ID: id, Type: kind, Allow: allow,
		})
	}
	add(botRoleID, discordgo.PermissionOverwriteTypeRole, botAllow)
	for _, id := range staffRoleIDs {
		add(id, discordgo.PermissionOverwriteTypeRole, view|read)
	}
	add(userID, discordgo.PermissionOverwriteTypeMember, view|read)
	return overwrites, nil
}

func (b *Bot) ownRoleID(guildID string) (string, error) {
	if b.session.State.User == nil {
		return "", errors.New("I am not connected.")
	}
	member, err := b.session.GuildMember(guildID, b.session.State.User.ID)
	if err != nil {
		return "", errors.New("I could not read my own roles.")
	}
	roles, err := b.session.GuildRoles(guildID)
	if err != nil {
		return "", errors.New("I could not read this server's roles.")
	}
	positions := map[string]int{}
	for _, role := range roles {
		positions[role.ID] = role.Position
	}
	best := ""
	bestPos := -1
	for _, id := range member.Roles {
		if positions[id] > bestPos {
			best = id
			bestPos = positions[id]
		}
	}
	if best == "" {
		return "", errors.New("Give me a role before creating a private log channel.")
	}
	return best, nil
}
