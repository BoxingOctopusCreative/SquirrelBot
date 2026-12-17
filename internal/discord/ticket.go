package discord

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

const maxTicketFiles = 4

func (b *Bot) PostTicketPanel(guildID string) error {
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, err := b.store.GetTicketConfig(ctx, guildID)
	if err != nil {
		return errors.New("I could not load tickets for this server.")
	}
	ready := domain.ReadyLanes(domainLanes(cfg.Channels))
	if err := domain.TicketPanelReady(cfg.PanelChannelID, domainLanes(cfg.Channels)); err != nil {
		return err
	}
	if err := b.requireTicketPlaces(guildID, ready); err != nil {
		return err
	}
	view, err := domain.TicketPanelView(cfg.PanelTitle, cfg.PanelBody, ready)
	if err != nil {
		return err
	}
	content := view.Text
	embeds := []*discordgo.MessageEmbed{}
	if view.Embed {
		content = ""
		embeds = []*discordgo.MessageEmbed{{Description: view.Text}}
	}
	components := ticketPanelComponents(domain.TicketPanelButtons(ready))
	messageID := ""
	if cfg.PanelMessageID != "" {
		edit := discordgo.NewMessageEdit(cfg.PanelChannelID, cfg.PanelMessageID)
		edit.Content = &content
		edit.Embeds = &embeds
		edit.Components = &components
		edit.AllowedMentions = noMentions
		if _, err := b.session.ChannelMessageEditComplex(edit); err == nil {
			messageID = cfg.PanelMessageID
		} else if statusOf(err) != 404 {
			return errors.New("I could not update the panel message.")
		}
	}
	fresh := false
	if messageID == "" {
		sent, err := b.session.ChannelMessageSendComplex(cfg.PanelChannelID, &discordgo.MessageSend{
			Content: content, Embeds: embeds, Components: components, AllowedMentions: noMentions,
		})
		if err != nil {
			switch statusOf(err) {
			case 403:
				return errors.New("I need permission to send messages in that channel.")
			case 404:
				return errors.New("I cannot see that channel.")
			default:
				return errors.New("Discord refused the panel message.")
			}
		}
		messageID = sent.ID
		fresh = true
	}
	if err := b.store.SaveTicketPanelMessage(ctx, guildID, messageID); err != nil {
		if fresh {
			_ = b.session.ChannelMessageDelete(cfg.PanelChannelID, messageID)
		}
		b.log.Error("ticket panel id", "guild", guildID, "err", err)
		return errors.New("I could not save the panel.")
	}
	return nil
}

func (b *Bot) DeleteChannelMessage(channelID, messageID string) {
	if channelID == "" || messageID == "" {
		return
	}
	_ = b.session.ChannelMessageDelete(channelID, messageID)
}

func (b *Bot) ticketComponent(s *discordgo.Session, i *discordgo.InteractionCreate) {
	action, id, ok := domain.ParseTicketAction(i.MessageComponentData().CustomID)
	if !ok {
		_ = respondEphemeral(s, i, "That button is not a ticket.")
		return
	}
	switch action {
	case "open":
		b.openTicketForm(s, i, id)
	case "pick":
		b.pickTicketLane(s, i)
	case "close":
		b.promptCloseTicket(s, i, id)
	case "delete":
		b.deleteTicket(s, i, id)
	case "claim", "release", "reopen":
		b.ticketButton(s, i, action, id)
	default:
		_ = respondEphemeral(s, i, "That button is not a ticket.")
	}
}

func (b *Bot) ticketModal(s *discordgo.Session, i *discordgo.InteractionCreate) {
	action, id, ok := domain.ParseTicketAction(i.ModalSubmitData().CustomID)
	if !ok {
		_ = respondEphemeral(s, i, "That form is not a ticket.")
		return
	}
	values := modalValues(i.ModalSubmitData())
	switch action {
	case "form":
		b.submitTicket(s, i, id, values, ticketFormFiles{})
	case "close-form":
		b.submitCloseTicket(s, i, id, values)
	case "delete-form":
		b.submitDeleteTicket(s, i, id, values)
	default:
		_ = respondEphemeral(s, i, "That form is not a ticket.")
	}
}

func (b *Bot) openTicketForm(s *discordgo.Session, i *discordgo.InteractionCreate, laneID int64) {
	if _, _, ok := ticketMember(i); !ok {
		_ = respondEphemeral(s, i, "Use this button in a server.")
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, err := b.loadTicketConfig(ctx, i.GuildID)
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	lane, msg, choose := resolveOpenLane(cfg, laneID)
	if choose {
		b.replyLaneSelect(s, i, domain.ReadyLanes(domainLanes(cfg.Channels)))
		return
	}
	if msg != "" {
		_ = respondEphemeral(s, i, msg)
		return
	}
	b.rememberTicketPanel(ctx, i, cfg)
	if blocked := b.openTicketBlocked(ctx, i, i.Member.User.ID, lane.ID); blocked != "" {
		_ = respondEphemeral(s, i, blocked)
		return
	}
	if err := s.InteractionRespond(i.Interaction, ticketOpenModal(lane.ID)); err != nil {
		b.log.Warn("ticket form", "guild", i.GuildID, "err", err)
	}
}

func (b *Bot) pickTicketLane(s *discordgo.Session, i *discordgo.InteractionCreate) {
	values := i.MessageComponentData().Values
	if len(values) == 0 {
		_ = respondEphemeral(s, i, "That ticket channel is not available. Use the latest panel.")
		return
	}
	laneID, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || laneID <= 0 {
		_ = respondEphemeral(s, i, "That ticket channel is not available. Use the latest panel.")
		return
	}
	b.openTicketForm(s, i, laneID)
}

func (b *Bot) submitTicket(s *discordgo.Session, i *discordgo.InteractionCreate, laneID int64, values map[string]string, files ticketFormFiles) {
	userID, name, ok := ticketMember(i)
	if !ok {
		_ = respondEphemeral(s, i, "Use this form in a server.")
		return
	}
	if files.MissingFile {
		_ = respondEphemeral(s, i, "I could not read that file.")
		return
	}
	if len(files.Files) > maxTicketFiles {
		_ = respondEphemeral(s, i, "Attach up to 4 files.")
		return
	}
	subject, err := domain.CleanTicketField(values["subject"], domain.MaxTicketSubject, "Write a subject.", true)
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	body, err := domain.CleanTicketField(values["details"], domain.MaxTicketBody, "Say what you need help with.", false)
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	if err := deferReply(s, i, true); err != nil {
		return
	}
	downloaded, err := b.downloadTicketFiles(files.Files)
	if err != nil {
		editReply(s, i, err.Error())
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, err := b.loadTicketConfig(ctx, i.GuildID)
	if err != nil {
		editReply(s, i, err.Error())
		return
	}
	lane, msg, choose := resolveOpenLane(cfg, laneID)
	if choose || msg != "" {
		if choose {
			msg = "That ticket channel is not available. Use the latest panel."
		}
		editReply(s, i, msg)
		return
	}
	if err := b.requireLanePlaces(i.GuildID, lane); err != nil {
		editReply(s, i, err.Error())
		return
	}
	if full, err := b.categoryFull(i.GuildID, lane.CategoryID); err != nil {
		editReply(s, i, err.Error())
		return
	} else if full {
		editReply(s, i, "This category is full. Discord allows 50 channels in a category. Close or delete a ticket, then try again.")
		return
	}
	retired, blocked := b.retireStaleTicket(ctx, i, userID, lane.ID)
	if blocked != "" {
		editReply(s, i, blocked)
		return
	}
	created, err := b.store.CreateTicket(ctx, store.Ticket{
		GuildID: i.GuildID, OpenerID: userID, OpenerName: name, Subject: subject, Body: body,
		TicketChannelID: lane.ID, ChannelName: lane.Name, ChannelPurpose: lane.Purpose,
	})
	if errors.Is(err, store.ErrTicketAlreadyOpen) {
		if blocked := b.openTicketBlocked(ctx, i, userID, lane.ID); blocked != "" {
			editReply(s, i, blocked)
			return
		}
		editReply(s, i, "You already have a ticket open on that channel.")
		return
	}
	if err != nil {
		b.log.Error("ticket save", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not save that ticket.")
		return
	}
	channelID, err := b.createTicketChannel(i.GuildID, lane, created, userID)
	if err != nil {
		_ = b.store.DeleteUnopenedTicket(ctx, i.GuildID, created.ID)
		editReply(s, i, err.Error())
		return
	}
	created.ChannelID = channelID
	messageID, err := b.sendTicketControl(cfg, created)
	if err != nil {
		_, _ = b.session.ChannelDelete(channelID)
		_ = b.store.DeleteUnopenedTicket(ctx, i.GuildID, created.ID)
		editReply(s, i, err.Error())
		return
	}
	if err := b.postTicketFiles(channelID, "Attached with the request.", downloaded); err != nil {
		_, _ = b.session.ChannelDelete(channelID)
		_ = b.store.DeleteUnopenedTicket(ctx, i.GuildID, created.ID)
		b.log.Warn("ticket files", "guild", i.GuildID, "err", err)
		editReply(s, i, err.Error())
		return
	}
	if err := b.store.AttachTicketChannel(ctx, i.GuildID, created.ID, channelID, messageID); err != nil {
		_, _ = b.session.ChannelDelete(channelID)
		_ = b.store.DeleteUnopenedTicket(ctx, i.GuildID, created.ID)
		b.log.Error("ticket attach", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not save that ticket.")
		return
	}
	reply := fmt.Sprintf("Opened ticket %d in <#%s>.", created.Number, channelID)
	if retired > 0 {
		reply = fmt.Sprintf("Opened ticket %d in <#%s>. Ticket %d was already gone, so that one is closed.", created.Number, channelID, retired)
	}
	editReply(s, i, reply)
}

func (b *Bot) ticketButton(s *discordgo.Session, i *discordgo.InteractionCreate, action string, id int64) {
	userID, name, ok := ticketMember(i)
	if !ok {
		_ = respondEphemeral(s, i, "Use this button in a server.")
		return
	}
	if err := deferComponent(s, i); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, item, errText := b.ticketForButton(ctx, i, id)
	if errText != "" {
		followupEphemeral(s, i, errText)
		return
	}
	staff := b.memberIsTicketStaff(ctx, i, b.laneFor(cfg, item).SupportRoleID)
	switch action {
	case "claim":
		if !staff {
			followupEphemeral(s, i, "You don't have permission to do that.")
			return
		}
		claimedItem, claimed, err := b.store.ClaimTicket(ctx, i.GuildID, id, userID, name)
		if err != nil {
			b.log.Error("ticket claim", "guild", i.GuildID, "err", err)
			followupEphemeral(s, i, "I could not claim that ticket.")
			return
		}
		if !claimed {
			followupEphemeral(s, i, claimBlocked(claimedItem, userID))
			return
		}
		item = claimedItem
	case "release":
		if !staff {
			followupEphemeral(s, i, "You don't have permission to do that.")
			return
		}
		releasedItem, released, err := b.store.ReleaseTicket(ctx, i.GuildID, id)
		if err != nil {
			b.log.Error("ticket release", "guild", i.GuildID, "err", err)
			followupEphemeral(s, i, "I could not release that ticket.")
			return
		}
		if !released {
			if releasedItem.Status != domain.TicketOpen {
				followupEphemeral(s, i, "This ticket is already closed.")
				return
			}
			followupEphemeral(s, i, "Nobody has claimed this ticket.")
			return
		}
		item = releasedItem
	case "reopen":
		if !staff && !(userID == item.OpenerID && userID == item.ClosedByID) {
			if item.Status == domain.TicketClosed && userID == item.OpenerID {
				followupEphemeral(s, i, "A member of the support team closed this ticket.")
				return
			}
			followupEphemeral(s, i, "You don't have permission to do that.")
			return
		}
		openedItem, opened, err := b.store.ReopenTicket(ctx, i.GuildID, id)
		if err != nil {
			b.log.Error("ticket reopen", "guild", i.GuildID, "err", err)
			followupEphemeral(s, i, "I could not reopen that ticket.")
			return
		}
		if !opened {
			followupEphemeral(s, i, reopenBlocked(openedItem))
			return
		}
		item = openedItem
		if err := b.applyTicketAccess(item.ChannelID, i.GuildID, b.laneFor(cfg, item), item.OpenerID, true); err != nil {
			b.log.Warn("ticket access", "guild", i.GuildID, "err", err)
			followupEphemeral(s, i, "Reopened ticket "+fmt.Sprint(item.Number)+", but I could not restore channel access. Check that my role can manage channels.")
		}
	}
	if err := b.presentTicket(s, i, cfg, item); err != nil {
		b.log.Warn("ticket message", "guild", i.GuildID, "err", err)
		followupEphemeral(s, i, "I updated the ticket, but I could not update the message in the channel.")
	}
}

func (b *Bot) promptCloseTicket(s *discordgo.Session, i *discordgo.InteractionCreate, id int64) {
	userID, _, ok := ticketMember(i)
	if !ok {
		_ = respondEphemeral(s, i, "Use this button in a server.")
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, item, errText := b.ticketForButton(ctx, i, id)
	if errText != "" {
		_ = respondEphemeral(s, i, errText)
		return
	}
	if item.Status != domain.TicketOpen {
		_ = respondEphemeral(s, i, "This ticket is already closed.")
		return
	}
	if !b.memberIsTicketStaff(ctx, i, b.laneFor(cfg, item).SupportRoleID) && userID != item.OpenerID {
		_ = respondEphemeral(s, i, "You don't have permission to do that.")
		return
	}
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID: domain.TicketCustomID("close-form", id),
			Title:    clipModalTitle(fmt.Sprintf("Close ticket %d", item.Number)),
			Components: []discordgo.MessageComponent{
				modalLabel{Label: "Reason", Component: modalText{
					CustomID: "reason", Style: discordgo.TextInputShort,
					Placeholder: "What was the outcome?", Required: true, MinLength: 1, MaxLength: domain.MaxTicketReason,
				}},
			},
		},
	})
	if err != nil {
		b.log.Warn("ticket close form", "guild", i.GuildID, "err", err)
	}
}

func (b *Bot) submitCloseTicket(s *discordgo.Session, i *discordgo.InteractionCreate, id int64, values map[string]string) {
	userID, name, ok := ticketMember(i)
	if !ok {
		_ = respondEphemeral(s, i, "Use this form in a server.")
		return
	}
	reason, err := domain.CleanTicketField(values["reason"], domain.MaxTicketReason, "Write a reason. It is saved with the transcript.", true)
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	if err := deferReply(s, i, true); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, item, errText := b.ticketForButton(ctx, i, id)
	if errText != "" {
		editReply(s, i, errText)
		return
	}
	if item.Status != domain.TicketOpen {
		editReply(s, i, "This ticket is already closed.")
		return
	}
	lane := b.laneFor(cfg, item)
	if !b.memberIsTicketStaff(ctx, i, lane.SupportRoleID) && userID != item.OpenerID {
		editReply(s, i, "You don't have permission to do that.")
		return
	}
	transcript, copied := b.ticketTranscript(item, name, reason, domain.ValidSnowflake(lane.LogChannelID))
	item, closed, err := b.store.CloseTicket(ctx, i.GuildID, id, userID, name, reason, transcript)
	if err != nil {
		b.log.Error("ticket close", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not close that ticket.")
		return
	}
	if !closed {
		editReply(s, i, "This ticket is already closed.")
		return
	}
	if err := b.syncTicketMessage(cfg, item); err != nil {
		b.log.Warn("ticket message", "guild", i.GuildID, "err", err)
	}
	if err := b.applyTicketAccess(item.ChannelID, i.GuildID, lane, item.OpenerID, false); err != nil {
		b.log.Warn("ticket lock", "guild", i.GuildID, "err", err)
	}
	reply := fmt.Sprintf("Closed ticket %d. The transcript is saved. This channel will be deleted in %d seconds.", item.Number, domain.TicketDeleteSeconds)
	if domain.ValidSnowflake(lane.LogChannelID) {
		if err := b.postTicketTranscript(lane.LogChannelID, item, transcript, copied); err != nil {
			b.log.Warn("ticket transcript", "guild", i.GuildID, "err", err)
			reply = fmt.Sprintf("Closed ticket %d. The transcript is saved in the dashboard. I could not post it to the transcript channel. This channel will be deleted in %d seconds.", item.Number, domain.TicketDeleteSeconds)
		}
	}
	editReply(s, i, reply)
	b.goSafe("remove closed ticket", func() { b.removeClosedTicket(i.GuildID, id, item.ChannelID) })
}

func (b *Bot) removeClosedTicket(guildID string, id int64, channelID string) {
	timer := time.NewTimer(time.Duration(domain.TicketDeleteSeconds) * time.Second)
	defer timer.Stop()
	<-timer.C
	ctx, cancel := contextTimeout()
	defer cancel()
	if _, err := b.finishClosedTicket(ctx, guildID, id, channelID); err != nil {
		b.log.Warn("ticket channel delete", "guild", guildID, "ticket", id, "channel", channelID, "err", err)
	}
}

func (b *Bot) deleteTicket(s *discordgo.Session, i *discordgo.InteractionCreate, id int64) {
	if _, _, ok := ticketMember(i); !ok {
		_ = respondEphemeral(s, i, "Use this button in a server.")
		return
	}
	if err := deferComponent(s, i); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, item, errText := b.ticketForButton(ctx, i, id)
	if errText != "" {
		followupEphemeral(s, i, errText)
		return
	}
	if !b.memberIsTicketStaff(ctx, i, b.laneFor(cfg, item).SupportRoleID) {
		followupEphemeral(s, i, "You don't have permission to do that.")
		return
	}
	if item.Status != domain.TicketClosed {
		if item.Status == domain.TicketOpen {
			followupEphemeral(s, i, "Close the ticket first. Closing saves the transcript.")
			return
		}
		followupEphemeral(s, i, "That ticket channel was already deleted.")
		return
	}
	removed, err := b.finishClosedTicket(ctx, i.GuildID, id, item.ChannelID)
	if err != nil {
		if statusOf(err) == 0 {
			b.log.Error("ticket delete", "guild", i.GuildID, "ticket", id, "err", err)
			followupEphemeral(s, i, "I could not delete that ticket.")
			return
		}
		followupEphemeral(s, i, "Discord refused to delete that channel. The transcript is still saved.")
		return
	}
	if !removed {
		current, getErr := b.store.GetTicket(ctx, i.GuildID, id)
		if getErr == nil && current.Status == domain.TicketOpen {
			followupEphemeral(s, i, "This ticket is already open.")
			return
		}
		followupEphemeral(s, i, "That ticket channel was already deleted.")
		return
	}
	followupEphemeral(s, i, fmt.Sprintf("Deleted ticket %d. The transcript stays in the dashboard.", item.Number))
}

func (b *Bot) finishClosedTicket(ctx context.Context, guildID string, id int64, channelID string) (bool, error) {
	deleted, err := b.store.MarkTicketDeleted(ctx, guildID, id)
	if err != nil || !deleted {
		return false, err
	}
	if channelID == "" {
		return true, nil
	}
	if _, err := b.session.ChannelDelete(channelID); err != nil && statusOf(err) != 404 {
		if _, restoreErr := b.store.UnmarkTicketDeleted(ctx, guildID, id); restoreErr != nil {
			b.log.Error("ticket delete restore", "guild", guildID, "ticket", id, "err", restoreErr)
		}
		return false, err
	}
	return true, nil
}

func (b *Bot) submitDeleteTicket(s *discordgo.Session, i *discordgo.InteractionCreate, id int64, values map[string]string) {
	if _, _, ok := ticketMember(i); !ok {
		_ = respondEphemeral(s, i, "Use this form in a server.")
		return
	}
	if err := deferReply(s, i, true); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, item, errText := b.ticketForButton(ctx, i, id)
	if errText != "" {
		editReply(s, i, errText)
		return
	}
	if !b.memberIsTicketStaff(ctx, i, b.laneFor(cfg, item).SupportRoleID) {
		editReply(s, i, "You don't have permission to do that.")
		return
	}
	if item.Status != domain.TicketClosed {
		if item.Status == domain.TicketOpen {
			editReply(s, i, "Close the ticket first. Closing saves the transcript.")
			return
		}
		editReply(s, i, "That ticket channel was already deleted.")
		return
	}
	typed := values["number"]
	if !domain.TicketNumberMatches(typed, item.Number) {
		editReply(s, i, fmt.Sprintf("Type %d to delete this ticket. The channel is still there.", item.Number))
		return
	}
	removed, err := b.finishClosedTicket(ctx, i.GuildID, id, item.ChannelID)
	if err != nil {
		if statusOf(err) == 0 {
			b.log.Error("ticket delete", "guild", i.GuildID, "ticket", id, "err", err)
			editReply(s, i, "I could not delete that ticket.")
			return
		}
		editReply(s, i, "Discord refused to delete that channel. The transcript is still saved.")
		return
	}
	if !removed {
		editReply(s, i, "That ticket channel was already deleted.")
		return
	}
	editReply(s, i, fmt.Sprintf("Deleted ticket %d. The transcript stays in the dashboard.", item.Number))
}

func (b *Bot) loadTicketConfig(ctx context.Context, guildID string) (store.TicketConfig, error) {
	if _, err := b.touchGuild(ctx, guildID); err != nil {
		b.log.Error("ticket guild", "guild", guildID, "err", err)
		return store.TicketConfig{}, errors.New("I could not load this server.")
	}
	cfg, err := b.store.GetTicketConfig(ctx, guildID)
	if err != nil {
		b.log.Error("ticket config", "guild", guildID, "err", err)
		return store.TicketConfig{}, errors.New("I could not load tickets for this server.")
	}
	return cfg, nil
}

func (b *Bot) rememberTicketPanel(ctx context.Context, i *discordgo.InteractionCreate, cfg store.TicketConfig) {
	if i.Message == nil {
		return
	}
	channelID := i.ChannelID
	messageID := i.Message.ID
	if !domain.ValidSnowflake(channelID) || !domain.ValidSnowflake(messageID) {
		return
	}
	if cfg.PanelChannelID == channelID && cfg.PanelMessageID == messageID {
		return
	}
	if err := b.store.SaveTicketPanelLocation(ctx, i.GuildID, channelID, messageID); err != nil {
		b.log.Warn("ticket panel location", "guild", i.GuildID, "err", err)
	}
}

func (b *Bot) ticketForButton(ctx context.Context, i *discordgo.InteractionCreate, id int64) (store.TicketConfig, store.Ticket, string) {
	cfg, err := b.store.GetTicketConfig(ctx, i.GuildID)
	if err != nil {
		b.log.Error("ticket config", "guild", i.GuildID, "err", err)
		return store.TicketConfig{}, store.Ticket{}, "I could not load tickets for this server."
	}
	item, err := b.store.GetTicket(ctx, i.GuildID, id)
	if errors.Is(err, store.ErrNotFound) {
		return cfg, store.Ticket{}, "That ticket is gone."
	}
	if err != nil {
		b.log.Error("ticket load", "guild", i.GuildID, "err", err)
		return cfg, store.Ticket{}, "I could not load that ticket."
	}
	if item.ChannelID != "" && i.ChannelID != "" && item.ChannelID != i.ChannelID {
		return cfg, item, "Use the buttons in the ticket channel."
	}
	return cfg, item, ""
}

func (b *Bot) memberIsTicketStaff(ctx context.Context, i *discordgo.InteractionCreate, supportRoleID string) bool {
	if i.Member == nil {
		return false
	}
	if domain.HasPermission(i.Member.Permissions, domain.PermAdministrator) {
		return true
	}
	if domain.ContainsID(i.Member.Roles, supportRoleID) {
		return true
	}
	guild, err := b.store.GetGuild(ctx, i.GuildID)
	if err != nil {
		return false
	}
	if guild.ModRoleID != "" && domain.ContainsID(i.Member.Roles, guild.ModRoleID) {
		return true
	}
	if guild.AdminRoleID != "" && domain.ContainsID(i.Member.Roles, guild.AdminRoleID) {
		return true
	}
	return false
}

func claimBlocked(item store.Ticket, userID string) string {
	if item.Status != domain.TicketOpen {
		return "This ticket is already closed."
	}
	if item.ClaimerID == userID {
		return "You already claimed this ticket."
	}
	if item.ClaimerName != "" {
		return item.ClaimerName + " claimed this ticket. Release it if you are taking over."
	}
	return "Someone already claimed this ticket. Release it if you are taking over."
}

func reopenBlocked(item store.Ticket) string {
	if item.Status == domain.TicketDeleted {
		return "That ticket channel was already deleted."
	}
	if item.Status == domain.TicketOpen {
		return "This ticket is already open."
	}
	return "I could not reopen that ticket."
}
