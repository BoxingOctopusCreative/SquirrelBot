package discord

import (
	"context"
	"errors"
	"fmt"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) requireTicketPlaces(guildID string, ready []domain.TicketLane) error {
	for _, lane := range ready {
		if err := b.requireLanePlaces(guildID, storeLane(lane)); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bot) requireLanePlaces(guildID string, lane store.TicketChannel) error {
	channel, found, err := b.guildChannel(guildID, lane.CategoryID)
	if err != nil {
		return errors.New("I could not read this server's channels.")
	}
	if !found || channel.Type != discordgo.ChannelTypeGuildCategory {
		return domain.Invalid("Choose a category for ticket channels.")
	}
	ok, err := b.roleExists(guildID, lane.SupportRoleID)
	if err != nil {
		return errors.New("I could not read this server's roles.")
	}
	if !ok {
		return domain.Invalid("The support role is missing. Pick it again in the dashboard.")
	}
	return nil
}

func (b *Bot) retireStaleTicket(ctx context.Context, i *discordgo.InteractionCreate, userID string, laneID int64) (int, string) {
	existing, err := b.store.OpenTicketForLane(ctx, i.GuildID, userID, laneID)
	if errors.Is(err, store.ErrNotFound) {
		return 0, ""
	}
	if err != nil {
		b.log.Error("ticket lookup", "guild", i.GuildID, "err", err)
		return 0, "I could not check your open ticket."
	}
	found, lookErr := b.channelPresent(i.GuildID, existing.ChannelID)
	if lookErr != nil {
		return 0, "I could not check your open ticket."
	}
	if found {
		return 0, fmt.Sprintf("You already have ticket %d open: <#%s>", existing.Number, existing.ChannelID)
	}
	if err := b.store.RetireMissingTicket(ctx, i.GuildID, existing.ID); err != nil {
		b.log.Error("ticket retire", "guild", i.GuildID, "err", err)
		return 0, "I could not close the ticket whose channel is gone."
	}
	return existing.Number, ""
}

func (b *Bot) createTicketChannel(guildID string, lane store.TicketChannel, item store.Ticket, openerID string) (string, error) {
	overwrites, err := b.ticketOverwrites(guildID, lane, openerID, true)
	if err != nil {
		return "", err
	}
	// Overwrites on the create call leave the channel outside the category.
	// Create it in the category first, then set who can see it, then confirm the parent.
	channel, err := b.session.GuildChannelCreateComplex(guildID, discordgo.GuildChannelCreateData{
		Name:     fmt.Sprintf("ticket-%d", item.Number),
		Type:     discordgo.ChannelTypeGuildText,
		Topic:    clipName(fmt.Sprintf("Ticket %d: %s", item.Number, item.Subject)),
		ParentID: lane.CategoryID,
	})
	if err != nil {
		return "", errors.New(channelCreateError(err))
	}
	if _, err := b.session.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{PermissionOverwrites: overwrites}); err != nil {
		_, _ = b.session.ChannelDelete(channel.ID)
		return "", errors.New(channelCreateError(err))
	}
	if lane.CategoryID == "" {
		b.syncMuteChannel(guildID, channel.ID)
		return channel.ID, nil
	}
	placed, err := b.session.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{ParentID: lane.CategoryID})
	if err != nil || placed == nil || placed.ParentID != lane.CategoryID {
		_, _ = b.session.ChannelDelete(channel.ID)
		if err != nil {
			return "", errors.New(channelCreateError(err))
		}
		return "", errors.New("Discord refused to put that ticket in its category.")
	}
	b.syncMuteChannel(guildID, channel.ID)
	return channel.ID, nil
}

func (b *Bot) sendTicketControl(cfg store.TicketConfig, item store.Ticket) (string, error) {
	content := domain.TicketChannelText(ticketView(cfg, item))
	components := ticketComponents(item)
	sent, err := b.session.ChannelMessageSendComplex(item.ChannelID, &discordgo.MessageSend{
		Content: content, Components: components, AllowedMentions: ticketMentions(item.OpenerID, item.ClaimerID, b.laneFor(cfg, item).SupportRoleID),
	})
	if err != nil {
		switch statusOf(err) {
		case 403:
			return "", errors.New("I could not post in the new ticket channel.")
		default:
			return "", errors.New("Discord refused the ticket message.")
		}
	}
	return sent.ID, nil
}

func (b *Bot) presentTicket(s *discordgo.Session, i *discordgo.InteractionCreate, cfg store.TicketConfig, item store.Ticket) error {
	content := domain.TicketChannelText(ticketView(cfg, item))
	components := ticketComponents(item)
	mentions := ticketMentions(item.OpenerID, item.ClaimerID, b.laneFor(cfg, item).SupportRoleID)
	clicked := ""
	if i != nil && i.Message != nil {
		clicked = i.Message.ID
	}
	if clicked != "" {
		_, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Content: &content, Components: &components, AllowedMentions: mentions,
		})
		if err != nil {
			b.log.Warn("ticket interaction edit", "guild", item.GuildID, "err", err)
		} else if clicked == item.ControlMessageID {
			return nil
		}
	}
	return b.syncTicketMessage(cfg, item)
}

func (b *Bot) syncTicketMessage(cfg store.TicketConfig, item store.Ticket) error {
	content := domain.TicketChannelText(ticketView(cfg, item))
	components := ticketComponents(item)
	mentions := ticketMentions(item.OpenerID, item.ClaimerID, b.laneFor(cfg, item).SupportRoleID)
	if item.ControlMessageID != "" {
		edit := discordgo.NewMessageEdit(item.ChannelID, item.ControlMessageID)
		edit.Content = &content
		edit.Components = &components
		edit.AllowedMentions = mentions
		if _, err := b.session.ChannelMessageEditComplex(edit); err == nil {
			return nil
		} else if statusOf(err) != 404 {
			return err
		}
	}
	sent, err := b.session.ChannelMessageSendComplex(item.ChannelID, &discordgo.MessageSend{
		Content: content, Components: components, AllowedMentions: mentions,
	})
	if err != nil {
		return err
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	return b.store.SetTicketControl(ctx, item.GuildID, item.ID, sent.ID)
}

func (b *Bot) applyTicketAccess(channelID, guildID string, lane store.TicketChannel, openerID string, chat bool) error {
	if channelID == "" {
		return nil
	}
	overwrites, err := b.ticketOverwrites(guildID, lane, openerID, chat)
	if err != nil {
		return err
	}
	_, err = b.session.ChannelEditComplex(channelID, &discordgo.ChannelEdit{PermissionOverwrites: overwrites})
	b.syncMuteChannel(guildID, channelID)
	return err
}

// onChannelUpdate keeps ticket buttons working after a channel changes category.
// Discord copies the destination category's permissions onto the channel, which
// can remove the bot's permission to see it. The click then never arrives.
func (b *Bot) onChannelUpdate(_ *discordgo.Session, event *discordgo.ChannelUpdate) {
	if event == nil || event.Channel == nil || event.GuildID == "" {
		return
	}
	if event.BeforeUpdate != nil && event.BeforeUpdate.ParentID != event.ParentID {
		b.keepMovedChannel(event.Channel)
	}
	b.muteChannelEvent(event.Channel)
}

func (b *Bot) keepMovedChannel(channel *discordgo.Channel) {
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, err := b.store.GetTicketConfig(ctx, channel.GuildID)
	if err != nil {
		b.log.Error("ticket channel move", "guild", channel.GuildID, "err", err)
		return
	}
	if channel.ID == cfg.PanelChannelID && cfg.PanelMessageID != "" {
		b.keepPanelButton(channel)
		return
	}
	item, err := b.store.TicketByChannel(ctx, channel.GuildID, channel.ID)
	if errors.Is(err, store.ErrNotFound) {
		return
	}
	if err != nil {
		b.log.Error("ticket channel move", "guild", channel.GuildID, "err", err)
		return
	}
	if err := b.restoreTicketChannel(channel, cfg, item); err != nil {
		b.log.Warn("ticket channel access", "guild", channel.GuildID, "channel", channel.ID, "err", err)
	}
	if err := b.syncTicketMessage(cfg, item); err != nil {
		b.log.Warn("ticket channel buttons", "guild", channel.GuildID, "channel", channel.ID, "err", err)
	}
}

func (b *Bot) keepPanelButton(channel *discordgo.Channel) {
	if err := b.ensureBotChannelAccess(channel); err != nil {
		b.log.Warn("ticket panel access", "guild", channel.GuildID, "err", err)
	}
	if err := b.PostTicketPanel(channel.GuildID); err != nil {
		b.log.Warn("ticket panel refresh", "guild", channel.GuildID, "err", err)
	}
}

func (b *Bot) ensureBotChannelAccess(channel *discordgo.Channel) error {
	roleID, err := b.ownRoleID(channel.GuildID)
	if err != nil {
		return err
	}
	current := channel
	if fetched, fetchErr := b.session.Channel(channel.ID); fetchErr == nil && fetched != nil {
		current = fetched
	}
	parent := current.ParentID
	if parent == "" {
		parent = channel.ParentID
	}
	_, err = b.session.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{
		ParentID:             parent,
		PermissionOverwrites: withBotChannelAccess(current.PermissionOverwrites, roleID),
	})
	b.syncMuteChannel(channel.GuildID, channel.ID)
	return err
}

func (b *Bot) restoreTicketChannel(channel *discordgo.Channel, cfg store.TicketConfig, item store.Ticket) error {
	overwrites, err := b.ticketOverwrites(channel.GuildID, b.laneFor(cfg, item), item.OpenerID, item.Status == domain.TicketOpen)
	if err != nil {
		return err
	}
	_, err = b.session.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{
		ParentID:             channel.ParentID,
		PermissionOverwrites: overwrites,
	})
	b.syncMuteChannel(channel.GuildID, channel.ID)
	return err
}

func withBotChannelAccess(existing []*discordgo.PermissionOverwrite, roleID string) []*discordgo.PermissionOverwrite {
	allow := int64(discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionReadMessageHistory | discordgo.PermissionEmbedLinks | discordgo.PermissionAttachFiles | discordgo.PermissionAddReactions)
	out := make([]*discordgo.PermissionOverwrite, 0, len(existing)+1)
	found := false
	for _, item := range existing {
		if item == nil {
			continue
		}
		copy := *item
		if roleID != "" && copy.ID == roleID && copy.Type == discordgo.PermissionOverwriteTypeRole {
			copy.Allow |= allow
			copy.Deny &^= allow
			found = true
		}
		out = append(out, &copy)
	}
	if !found && roleID != "" {
		out = append(out, &discordgo.PermissionOverwrite{
			ID: roleID, Type: discordgo.PermissionOverwriteTypeRole, Allow: allow,
		})
	}
	return out
}

func (b *Bot) ticketOverwrites(guildID string, lane store.TicketChannel, openerID string, chat bool) ([]*discordgo.PermissionOverwrite, error) {
	botRoleID, err := b.ownRoleID(guildID)
	if err != nil {
		return nil, err
	}
	view := int64(discordgo.PermissionViewChannel)
	read := int64(discordgo.PermissionReadMessageHistory)
	send := int64(discordgo.PermissionSendMessages)
	files := int64(discordgo.PermissionAttachFiles | discordgo.PermissionEmbedLinks)
	talk := view | read | files
	var deny int64
	if chat {
		talk |= send
	} else {
		deny = send
	}
	overwrites := []*discordgo.PermissionOverwrite{{
		ID: guildID, Type: discordgo.PermissionOverwriteTypeRole, Deny: view,
	}}
	seen := map[string]bool{guildID: true}
	add := func(id string, kind discordgo.PermissionOverwriteType, allow, denyBits int64) {
		if id == "" || seen[id] || !domain.ValidSnowflake(id) {
			return
		}
		seen[id] = true
		overwrites = append(overwrites, &discordgo.PermissionOverwrite{
			ID: id, Type: kind, Allow: allow, Deny: denyBits,
		})
	}
	add(botRoleID, discordgo.PermissionOverwriteTypeRole, talk|send|int64(discordgo.PermissionManageChannels), 0)
	add(lane.SupportRoleID, discordgo.PermissionOverwriteTypeRole, talk, deny)
	ctx, cancel := contextTimeout()
	defer cancel()
	if guild, err := b.store.GetGuild(ctx, guildID); err == nil {
		add(guild.ModRoleID, discordgo.PermissionOverwriteTypeRole, talk, deny)
		add(guild.AdminRoleID, discordgo.PermissionOverwriteTypeRole, talk, deny)
	}
	add(openerID, discordgo.PermissionOverwriteTypeMember, talk, deny)
	return overwrites, nil
}

func (b *Bot) channelPresent(guildID, channelID string) (bool, error) {
	_, found, err := b.guildChannel(guildID, channelID)
	return found, err
}

func (b *Bot) guildChannel(guildID, id string) (*discordgo.Channel, bool, error) {
	if !domain.ValidSnowflake(id) {
		return nil, false, nil
	}
	channels, err := b.session.GuildChannels(guildID)
	if err != nil {
		return nil, false, err
	}
	for _, channel := range channels {
		if channel != nil && channel.ID == id {
			return channel, true, nil
		}
	}
	return nil, false, nil
}

func (b *Bot) roleExists(guildID, roleID string) (bool, error) {
	if !domain.ValidSnowflake(roleID) {
		return false, nil
	}
	roles, err := b.session.GuildRoles(guildID)
	if err != nil {
		return false, err
	}
	for _, role := range roles {
		if role != nil && role.ID == roleID {
			return true, nil
		}
	}
	return false, nil
}

func channelCreateError(err error) string {
	if statusOf(err) == 403 {
		return "I need Manage Channels, and my role should sit above the support role."
	}
	var rest *discordgo.RESTError
	if errors.As(err, &rest) && rest.Message != nil && (rest.Message.Code == 30011 || rest.Message.Code == 30013) {
		return "This category is full. Discord allows 50 channels in a category. Close or delete a ticket, then try again."
	}
	return "Discord refused that channel."
}

func (b *Bot) categoryFull(guildID, categoryID string) (bool, error) {
	channels, err := b.session.GuildChannels(guildID)
	if err != nil {
		return false, errors.New("I could not read this server's channels.")
	}
	count := 0
	for _, channel := range channels {
		if channel != nil && channel.ParentID == categoryID {
			count++
		}
	}
	return count >= 50, nil
}
