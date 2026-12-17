package discord

import (
	"context"
	"errors"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

const (
	confessionPollID      = "sb:confess:poll"
	confessionPollFormID  = "sb:confess:pollform"
	confessionReplyID     = "sb:confess:reply"
	confessionReplyFormID = "sb:confess:replyform"
)

func confessionChannelButtons() []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Submit a confession!",
				Style:    discordgo.PrimaryButton,
				CustomID: confessionOpenID,
			},
			discordgo.Button{
				Label:    "Submit a poll!",
				Style:    discordgo.PrimaryButton,
				CustomID: confessionPollID,
			},
			discordgo.Button{
				Label:    "Reply",
				Style:    discordgo.SecondaryButton,
				CustomID: confessionReplyID,
			},
		}},
	}
}

func confessionPromptEmbed(roomName string) *discordgo.MessageEmbed {
	title := roomName
	if title == "" {
		title = "Confessions"
	}
	return &discordgo.MessageEmbed{
		Title:       title,
		Description: "Use a button to send a confession, a poll, or a reply. Your name stays off the post.",
		Color:       colorCopper,
	}
}

// PlaceConfessionButtons posts the button row in a room's confessions channel.
// Turning confessions off, or pointing the room somewhere else, takes the buttons off the previous message.
func (b *Bot) PlaceConfessionButtons(ctx context.Context, enabled bool, previous, next store.ConfessionRoom) (store.ConfessionRoom, error) {
	if b == nil || b.session == nil {
		return next, nil
	}
	turnedOff := !enabled || !domain.ValidSnowflake(next.ChannelID)
	if previous.ButtonMessageID != "" && (turnedOff || previous.ChannelID != next.ChannelID) {
		b.retireConfessionButton(ctx, previous)
		next.ButtonMessageID = ""
	}
	if turnedOff {
		if previous.ButtonMessageID != "" {
			next.ButtonMessageID = ""
			if err := b.store.SetConfessionRoomButtonMessage(ctx, next.GuildID, next.ID, ""); err != nil {
				return next, domain.Internal("Could not save confessions.")
			}
		}
		return next, nil
	}
	if next.ButtonMessageID != "" && !b.introMessageMissing(next.ChannelID, next.ButtonMessageID) {
		if err := b.refreshConfessionButtons(next.ChannelID, next.ButtonMessageID); err == nil {
			return next, nil
		} else if !introButtonGone(err) {
			return next, errors.New("Could not post the confession buttons.")
		}
		next.ButtonMessageID = ""
	}
	messageID, err := b.sendConfession(next.ChannelID, "", noMentions, confessionPromptEmbed(next.Name), confessionChannelButtons(), nil)
	if err != nil {
		return next, err
	}
	next.ButtonMessageID = messageID
	if err := b.store.SetConfessionRoomButtonMessage(ctx, next.GuildID, next.ID, messageID); err != nil {
		_ = b.session.ChannelMessageDelete(next.ChannelID, messageID)
		return next, domain.Internal("Could not save confessions.")
	}
	return next, nil
}

// SyncConfessionButtons places or retires buttons for every room on a guild after toggling confessions on or off.
func (b *Bot) SyncConfessionButtons(ctx context.Context, guildID string, enabled bool) error {
	if b == nil || b.session == nil {
		return nil
	}
	rooms, err := b.store.ListConfessionRooms(ctx, guildID)
	if err != nil {
		return domain.Internal("Could not load confession rooms.")
	}
	var firstErr error
	for _, room := range rooms {
		if _, err := b.PlaceConfessionButtons(ctx, enabled, room, room); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// RetireConfessionRoom removes the button row for a room that is being deleted.
func (b *Bot) RetireConfessionRoom(ctx context.Context, room store.ConfessionRoom) {
	if b == nil || b.session == nil {
		return
	}
	b.retireConfessionButton(ctx, room)
}

func (b *Bot) RestoreConfessionButtons(ctx context.Context) {
	items, err := b.store.ListActiveConfessionRooms(ctx)
	if err != nil {
		b.log.Error("list confessions", "err", err)
		return
	}
	for _, room := range items {
		if b.unknownChannel(room.ChannelID) {
			gone := room
			gone.ChannelID = ""
			gone.ButtonMessageID = ""
			if _, err := b.store.UpdateConfessionRoom(ctx, gone); err != nil {
				b.log.Error("confession buttons", "guild", room.GuildID, "room", room.ID, "channel", room.ChannelID, "err", err)
				continue
			}
			b.log.Warn("confession buttons", "guild", room.GuildID, "room", room.ID, "channel", room.ChannelID, "err", "That confession channel is gone. Pick a new one in the dashboard.")
			continue
		}
		if _, err := b.PlaceConfessionButtons(ctx, true, room, room); err != nil {
			b.log.Error("confession buttons", "guild", room.GuildID, "room", room.ID, "channel", room.ChannelID, "err", err)
		}
	}
}

// unknownChannel is true when Discord says the channel does not exist.
// A hidden channel is a different error, and the room stays as it is.
func (b *Bot) unknownChannel(channelID string) bool {
	if b == nil || b.session == nil || channelID == "" {
		return false
	}
	_, err := b.session.Channel(channelID)
	return statusOf(err) == 404 && discordCode(err) == 10003
}

func (b *Bot) attachConfessionButtons(ctx context.Context, room store.ConfessionRoom, messageID string) {
	if messageID == "" {
		return
	}
	if room.ButtonMessageID != "" && room.ButtonMessageID != messageID {
		b.retireConfessionButton(ctx, room)
	}
	if err := b.store.SetConfessionRoomButtonMessage(ctx, room.GuildID, room.ID, messageID); err != nil {
		b.log.Error("confession buttons", "guild", room.GuildID, "room", room.ID, "err", err)
	}
}

func (b *Bot) retireConfessionButton(ctx context.Context, room store.ConfessionRoom) {
	if room.ButtonMessageID == "" || room.ChannelID == "" || b.session == nil {
		return
	}
	_, posted, err := b.store.ConfessionByPublicMessage(ctx, room.GuildID, room.ButtonMessageID)
	if err != nil || posted {
		b.stripMessageButtons(room.ChannelID, room.ButtonMessageID)
		return
	}
	b.deleteOwn(b.session, room.ChannelID, room.ButtonMessageID)
}

func (b *Bot) refreshConfessionButtons(channelID, messageID string) error {
	components := confessionChannelButtons()
	edit := discordgo.NewMessageEdit(channelID, messageID)
	edit.Components = &components
	_, err := b.session.ChannelMessageEditComplex(edit)
	return err
}

func (b *Bot) stripMessageButtons(channelID, messageID string) {
	empty := []discordgo.MessageComponent{}
	edit := discordgo.NewMessageEdit(channelID, messageID)
	edit.Components = &empty
	if _, err := b.session.ChannelMessageEditComplex(edit); err != nil && statusOf(err) != 404 {
		b.log.Warn("confession buttons", "channel", channelID, "err", err)
	}
}
