package discord

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) confess(s *discordgo.Session, i *discordgo.InteractionCreate) {
	body, err := domain.CleanConfession(optionString(i, "text"))
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	room, ok := b.beginConfession(s, i, optionString(i, "room"))
	if !ok {
		return
	}
	b.postConfession(s, i, room, body, nil)
}

func (b *Bot) resolveConfessionRoom(ctx context.Context, guildID, channelID, roomName string) (store.ConfessionRoom, string) {
	roomName = strings.TrimSpace(roomName)
	if roomName != "" {
		room, found, err := b.store.ConfessionRoomByName(ctx, guildID, roomName)
		if err != nil {
			b.log.Error("confession room", "guild", guildID, "err", err)
			return store.ConfessionRoom{}, "I could not load confessions for this server."
		}
		if !found {
			return store.ConfessionRoom{}, "I could not find that confession room."
		}
		if !domain.ValidSnowflake(room.ReviewChannelID) {
			return store.ConfessionRoom{}, "A moderator has not chosen a review channel for that room yet."
		}
		return room, ""
	}
	if channelID != "" {
		room, found, err := b.store.ConfessionRoomByChannel(ctx, guildID, channelID)
		if err != nil {
			b.log.Error("confession room", "guild", guildID, "err", err)
			return store.ConfessionRoom{}, "I could not load confessions for this server."
		}
		if found {
			if !domain.ValidSnowflake(room.ReviewChannelID) {
				return store.ConfessionRoom{}, "A moderator has not chosen a review channel for this room yet."
			}
			return room, ""
		}
	}
	rooms, err := b.store.ListConfessionRooms(ctx, guildID)
	if err != nil {
		b.log.Error("confession rooms", "guild", guildID, "err", err)
		return store.ConfessionRoom{}, "I could not load confessions for this server."
	}
	var ready []store.ConfessionRoom
	for _, room := range rooms {
		if domain.ValidSnowflake(room.ReviewChannelID) {
			ready = append(ready, room)
		}
	}
	if len(ready) == 0 {
		return store.ConfessionRoom{}, "A moderator has not chosen a review channel yet."
	}
	if len(ready) == 1 {
		return ready[0], ""
	}
	return store.ConfessionRoom{}, "This server has more than one confession room. Pick one with the room option, or use the buttons in that room's channel."
}

func (b *Bot) beginConfession(s *discordgo.Session, i *discordgo.InteractionCreate, roomName string) (store.ConfessionRoom, bool) {
	if i.GuildID == "" || i.Member == nil || i.Member.User == nil {
		_ = respondEphemeral(s, i, "Use this command in a server.")
		return store.ConfessionRoom{}, false
	}
	// Discord drops the click after 3 seconds. Answer before the database work.
	if err := deferReply(s, i, true); err != nil {
		if discordCode(err) != 40060 {
			b.log.Warn("confession defer", "guild", i.GuildID, "err", err)
		}
		return store.ConfessionRoom{}, false
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	if _, err := b.touchGuild(ctx, i.GuildID); err != nil {
		b.log.Error("confession guild", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not load this server.")
		return store.ConfessionRoom{}, false
	}
	cfg, err := b.store.GetConfessionConfig(ctx, i.GuildID)
	if err != nil {
		b.log.Error("confession config", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not load confessions for this server.")
		return store.ConfessionRoom{}, false
	}
	if !cfg.Enabled {
		editReply(s, i, "Confessions are off. Turn them on in the dashboard.")
		return store.ConfessionRoom{}, false
	}
	room, problem := b.resolveConfessionRoom(ctx, i.GuildID, i.ChannelID, roomName)
	if problem != "" {
		editReply(s, i, problem)
		return store.ConfessionRoom{}, false
	}
	if b.mutedIn(ctx, i.GuildID, i.Member.User.ID, i.ChannelID, room.ChannelID) {
		editReply(s, i, "You are muted, so you can't send a confession right now.")
		return store.ConfessionRoom{}, false
	}
	waiting, err := b.store.CountPendingConfessions(ctx, i.GuildID, i.Member.User.ID)
	if err != nil {
		b.log.Error("confession count", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not check your waiting confessions.")
		return store.ConfessionRoom{}, false
	}
	if waiting >= domain.MaxPendingConfessions {
		editReply(s, i, "You already have confessions waiting. A moderator needs to review those first.")
		return store.ConfessionRoom{}, false
	}
	return room, true
}

func (b *Bot) postConfession(s *discordgo.Session, i *discordgo.InteractionCreate, room store.ConfessionRoom, body string, file *confessionFile) {
	ctx, cancel := contextTimeout()
	defer cancel()
	guild, err := b.store.GetGuild(ctx, i.GuildID)
	if err != nil {
		editReply(s, i, "I could not load this server.")
		return
	}
	if !domain.ValidSnowflake(room.ReviewChannelID) {
		editReply(s, i, "I could not load confessions for this server.")
		return
	}
	created, err := b.store.CreateConfession(ctx, store.Confession{
		GuildID: i.GuildID, RoomID: room.ID, AuthorID: i.Member.User.ID, AuthorName: clipName(display(i.Member.User, i.Member)), Body: body,
	})
	if err != nil {
		b.log.Error("confession save", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not save that confession.")
		return
	}
	content, mentions := reviewMention(guild.ModRoleID)
	messageID, err := b.sendConfession(room.ReviewChannelID, content, mentions, reviewConfessionEmbed(created), confessionButtons(created.ID), file)
	if err != nil {
		b.log.Error("confession review post", "guild", i.GuildID, "channel", room.ReviewChannelID, "err", err)
		_ = b.store.DeleteConfession(ctx, created.ID)
		editReply(s, i, err.Error())
		return
	}
	if err := b.store.AttachConfessionReview(ctx, created.ID, room.ReviewChannelID, messageID); err != nil {
		b.log.Error("confession review id", "guild", i.GuildID, "err", err)
		_ = b.session.ChannelMessageDelete(room.ReviewChannelID, messageID)
		_ = b.store.DeleteConfession(ctx, created.ID)
		editReply(s, i, "I could not save that confession.")
		return
	}
	editReply(s, i, "Sent to the moderators. They will post it if they approve it.")
}

func (b *Bot) setConfessionReview(s *discordgo.Session, i *discordgo.InteractionCreate) {
	b.setConfessionChannel(s, i, "review")
}

func (b *Bot) setConfessionBoard(s *discordgo.Session, i *discordgo.InteractionCreate) {
	b.setConfessionChannel(s, i, "public")
}

func (b *Bot) setConfessionLog(s *discordgo.Session, i *discordgo.InteractionCreate) {
	b.setConfessionChannel(s, i, "log")
}

func (b *Bot) setConfessionChannel(s *discordgo.Session, i *discordgo.InteractionCreate, kind string) {
	if _, ok := b.permit(i, access{perm: domain.PermModerateMembers, mod: true, admin: true}); !ok {
		return
	}
	channel := optionChannel(i, "channel")
	if channel == nil || !domain.ValidSnowflake(channel.ID) {
		_ = respondEphemeral(s, i, "Choose a channel.")
		return
	}
	if err := deferReply(s, i, true); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	if _, err := b.touchGuild(ctx, i.GuildID); err != nil {
		editReply(s, i, "I could not load this server.")
		return
	}
	cfg, err := b.store.GetConfessionConfig(ctx, i.GuildID)
	if err != nil {
		b.log.Error("confession config", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not load confessions for this server.")
		return
	}
	rooms, err := b.store.ListConfessionRooms(ctx, i.GuildID)
	if err != nil {
		b.log.Error("confession rooms", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not load confessions for this server.")
		return
	}
	roomName := strings.TrimSpace(optionString(i, "room"))
	var room store.ConfessionRoom
	creating := false
	if roomName != "" {
		cleanName, err := domain.CleanConfessionRoomName(roomName)
		if err != nil {
			editReply(s, i, err.Error())
			return
		}
		found, ok, err := b.store.ConfessionRoomByName(ctx, i.GuildID, cleanName)
		if err != nil {
			b.log.Error("confession room", "guild", i.GuildID, "err", err)
			editReply(s, i, "I could not load confessions for this server.")
			return
		}
		if ok {
			room = found
		} else {
			if len(rooms) >= domain.MaxConfessionRooms {
				editReply(s, i, fmt.Sprintf("A server can have up to %d confession rooms.", domain.MaxConfessionRooms))
				return
			}
			room = store.ConfessionRoom{GuildID: i.GuildID, Name: cleanName}
			creating = true
		}
	} else {
		switch len(rooms) {
		case 0:
			room = store.ConfessionRoom{GuildID: i.GuildID, Name: "Confessions"}
			creating = true
		case 1:
			room = rooms[0]
		default:
			editReply(s, i, "This server has more than one confession room. Pass the room option to pick which one to update.")
			return
		}
	}
	previous := room
	switch kind {
	case "review":
		room.ReviewChannelID = channel.ID
	case "log":
		room.LogChannelID = channel.ID
	default:
		room.ChannelID = channel.ID
	}
	if err := domain.ValidateConfessionChannels(room.ReviewChannelID, room.ChannelID, room.LogChannelID); err != nil {
		editReply(s, i, err.Error())
		return
	}
	var saved store.ConfessionRoom
	if creating {
		saved, err = b.store.CreateConfessionRoom(ctx, room)
	} else {
		saved, err = b.store.UpdateConfessionRoom(ctx, room)
	}
	if err != nil {
		if errors.Is(err, store.ErrConfessionRoomTaken) {
			editReply(s, i, "Another confession room already uses that name or confessions channel.")
			return
		}
		b.log.Error("confession save room", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not save that channel.")
		return
	}
	name := channel.Name
	if name == "" {
		name = "that channel"
	} else {
		name = "#" + name
	}
	if kind == "review" {
		editReply(s, i, "Moderators will review confessions for "+saved.Name+" in "+name+". Only moderators should be able to read it.")
		return
	}
	if kind == "log" {
		editReply(s, i, "Approved and rejected confessions for "+saved.Name+" will be recorded in "+name+". Only moderators should be able to read it.")
		return
	}
	if _, err := b.PlaceConfessionButtons(ctx, cfg.Enabled, previous, saved); err != nil {
		b.log.Error("confession buttons", "guild", i.GuildID, "room", saved.ID, "err", err)
		editReply(s, i, err.Error())
		return
	}
	if !cfg.Enabled {
		editReply(s, i, "Approved confessions for "+saved.Name+" will be posted in "+name+" once confessions are on.")
		return
	}
	editReply(s, i, "Approved confessions for "+saved.Name+" will be posted in "+name+". I put Submit a confession!, Submit a poll!, and Reply in that channel.")
}

func (b *Bot) reviewConfession(s *discordgo.Session, i *discordgo.InteractionCreate) {
	action, id, ok := domain.ParseConfessionAction(i.MessageComponentData().CustomID)
	if !ok {
		_ = respondEphemeral(s, i, "That button is not a confession.")
		return
	}
	if _, allowed := b.permit(i, access{perm: domain.PermModerateMembers, mod: true, admin: true}); !allowed {
		return
	}
	if err := deferComponent(s, i); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	item, err := b.store.GetConfession(ctx, i.GuildID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			followupEphemeral(s, i, "That confession is gone.")
			return
		}
		b.log.Error("confession load", "guild", i.GuildID, "err", err)
		followupEphemeral(s, i, "I could not load that confession.")
		return
	}
	if item.Status != domain.ConfessionPending {
		followupEphemeral(s, i, "That confession was already reviewed.")
		return
	}
	var room store.ConfessionRoom
	if item.RoomID > 0 {
		loaded, err := b.store.GetConfessionRoom(ctx, i.GuildID, item.RoomID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			b.log.Error("confession room", "guild", i.GuildID, "room", item.RoomID, "err", err)
			followupEphemeral(s, i, "I could not load confessions for this server.")
			return
		}
		room = loaded
	}
	reviewerID, reviewerName := actor(i)
	status := domain.ConfessionRejected
	publicChannel := ""
	if action == "approve" {
		if !domain.ValidSnowflake(room.ChannelID) {
			followupEphemeral(s, i, "Set the confessions channel first.")
			return
		}
		status = domain.ConfessionApproved
		publicChannel = room.ChannelID
	}
	claimed, err := b.store.ClaimConfession(ctx, i.GuildID, id, status, reviewerID, clipName(reviewerName), publicChannel)
	if err != nil {
		if errors.Is(err, store.ErrConfessionClosed) {
			followupEphemeral(s, i, "That confession was already reviewed.")
			return
		}
		b.log.Error("confession claim", "guild", i.GuildID, "err", err)
		followupEphemeral(s, i, "I could not record that decision.")
		return
	}
	if status == domain.ConfessionApproved {
		var file *confessionFile
		if ref, ok := firstAttachment(i.Message); ok {
			downloaded, err := b.downloadConfessionFile(ref)
			if err != nil {
				if releaseErr := b.store.ReleaseConfession(ctx, claimed.ID); releaseErr != nil {
					b.log.Error("confession release", "guild", i.GuildID, "err", releaseErr)
				}
				followupEphemeral(s, i, err.Error())
				return
			}
			file = downloaded
		}
		messageID, err := b.sendConfession(publicChannel, "", noMentions, publicConfessionEmbed(claimed.Body), confessionChannelButtons(), file)
		if err != nil {
			if releaseErr := b.store.ReleaseConfession(ctx, claimed.ID); releaseErr != nil {
				b.log.Error("confession release", "guild", i.GuildID, "err", releaseErr)
			}
			followupEphemeral(s, i, err.Error())
			return
		}
		if err := b.store.SetConfessionPublicMessage(ctx, claimed.ID, publicChannel, messageID); err != nil {
			b.log.Error("confession public id", "guild", i.GuildID, "err", err)
			_ = b.session.ChannelMessageDelete(publicChannel, messageID)
			_ = b.store.ReleaseConfession(ctx, claimed.ID)
			followupEphemeral(s, i, "I posted it, then could not save the record, so I removed the post.")
			return
		}
		b.attachConfessionButtons(ctx, room, messageID)
		claimed.PublicMessageID = messageID
	}
	b.finishConfessionReview(i, claimed)
	note := b.logConfessionDecision(room, claimed, i.Message)
	if status == domain.ConfessionApproved {
		followupEphemeral(s, i, "Posted."+note)
		return
	}
	followupEphemeral(s, i, "Rejected."+note)
}

func (b *Bot) finishConfessionReview(i *discordgo.InteractionCreate, item store.Confession) {
	channelID := item.ReviewChannelID
	messageID := item.ReviewMessageID
	if i.Message != nil {
		if i.Message.ChannelID != "" {
			channelID = i.Message.ChannelID
		}
		if i.Message.ID != "" {
			messageID = i.Message.ID
		}
	}
	if channelID == "" || messageID == "" {
		return
	}
	empty := []discordgo.MessageComponent{}
	embeds := []*discordgo.MessageEmbed{reviewConfessionEmbed(item)}
	edit := discordgo.NewMessageEdit(channelID, messageID)
	edit.Components = &empty
	edit.Embeds = &embeds
	edit.AllowedMentions = noMentions
	if _, err := b.session.ChannelMessageEditComplex(edit); err != nil {
		b.log.Warn("confession review edit", "guild", i.GuildID, "err", err)
	}
}

func reviewMention(modRoleID string) (string, *discordgo.MessageAllowedMentions) {
	if !domain.ValidSnowflake(modRoleID) {
		return "", noMentions
	}
	return "<@&" + modRoleID + ">", &discordgo.MessageAllowedMentions{
		Parse: []discordgo.AllowedMentionType{},
		Roles: []string{modRoleID},
	}
}

func (b *Bot) sendConfession(channelID, content string, mentions *discordgo.MessageAllowedMentions, embed *discordgo.MessageEmbed, components []discordgo.MessageComponent, file *confessionFile) (string, error) {
	if components == nil {
		components = []discordgo.MessageComponent{}
	}
	if mentions == nil {
		mentions = noMentions
	}
	payload := &discordgo.MessageSend{
		Content:         content,
		Embeds:          []*discordgo.MessageEmbed{embed},
		Components:      components,
		AllowedMentions: mentions,
	}
	if file != nil && len(file.Data) > 0 {
		payload.Files = []*discordgo.File{{
			Name:        file.Name,
			ContentType: file.ContentType,
			Reader:      bytes.NewReader(file.Data),
		}}
	}
	sent, err := b.session.ChannelMessageSendComplex(channelID, payload)
	if err != nil {
		switch statusOf(err) {
		case 403:
			return "", errors.New("I need permission to send messages and files in that channel.")
		case 404:
			return "", errors.New("I cannot see that channel.")
		default:
			return "", errors.New("Discord refused that confession.")
		}
	}
	if sent == nil || sent.ID == "" {
		return "", errors.New("Discord refused that confession.")
	}
	return sent.ID, nil
}

func reviewConfessionEmbed(item store.Confession) *discordgo.MessageEmbed {
	title := "Confession waiting"
	color := 0xD08A4A
	decision := ""
	switch item.Status {
	case domain.ConfessionApproved:
		title = "Confession approved"
		color = 0x3C8F62
		decision = "Approved by " + item.ReviewerName
	case domain.ConfessionRejected:
		title = "Confession rejected"
		color = 0xC4483F
		decision = "Rejected by " + item.ReviewerName
	}
	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: item.Body,
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{{
			Name:  "From",
			Value: fmt.Sprintf("%s (<@%s>)", item.AuthorName, item.AuthorID),
		}},
	}
	if decision != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  "Decision",
			Value: decision,
		})
	}
	return embed
}

func confessionLogEmbed(item store.Confession, hasFile bool) *discordgo.MessageEmbed {
	embed := reviewConfessionEmbed(item)
	if hasFile {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  "File",
			Value: "The review message has the file.",
		})
	}
	if item.PublicMessageID != "" && domain.ValidSnowflake(item.PublicChannelID) && domain.ValidSnowflake(item.GuildID) {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  "Post",
			Value: fmt.Sprintf("https://discord.com/channels/%s/%s/%s", item.GuildID, item.PublicChannelID, item.PublicMessageID),
		})
	}
	return embed
}

// logConfessionDecision copies a finished confession into the room's log channel.
// The decision stands even when the log post fails. The returned note is empty on success.
func (b *Bot) logConfessionDecision(room store.ConfessionRoom, item store.Confession, review *discordgo.Message) string {
	if b == nil || b.session == nil || !domain.ValidSnowflake(room.LogChannelID) {
		return ""
	}
	_, hasFile := firstAttachment(review)
	_, err := b.session.ChannelMessageSendComplex(room.LogChannelID, &discordgo.MessageSend{
		Embeds:          []*discordgo.MessageEmbed{confessionLogEmbed(item, hasFile)},
		AllowedMentions: noMentions,
	})
	if err != nil {
		b.log.Warn("confession log", "guild", item.GuildID, "room", room.ID, "err", err)
		return " I could not write the confession log."
	}
	return ""
}

func publicConfessionEmbed(body string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       "Anonymous confession",
		Description: body,
		Color:       0xD08A4A,
		Footer:      &discordgo.MessageEmbedFooter{Text: "SquirrelBot"},
	}
}

func confessionButtons(id int64) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Approve",
				Style:    discordgo.SuccessButton,
				CustomID: domain.ConfessionCustomID("approve", id),
			},
			discordgo.Button{
				Label:    "Reject",
				Style:    discordgo.DangerButton,
				CustomID: domain.ConfessionCustomID("reject", id),
			},
		}},
	}
}

func deferComponent(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredMessageUpdate,
	})
}

func followupEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	_, _ = s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{
		Content:         content,
		Flags:           discordgo.MessageFlagsEphemeral,
		AllowedMentions: noMentions,
	})
}

func clipName(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "\n", " "))
	if name == "" {
		return "unknown"
	}
	if utf8.RuneCountInString(name) <= 80 {
		return name
	}
	return string([]rune(name)[:80])
}
