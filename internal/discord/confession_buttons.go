package discord

import (
	"context"
	"errors"

	"github.com/BoxingOctopus/squirrelbot/internal/domain"
	"github.com/BoxingOctopus/squirrelbot/internal/store"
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

func confessionPromptEmbed() *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       "Confessions",
		Description: "Use a button to send a confession, a poll, or a reply. Your name stays off the post.",
		Color:       colorCopper,
	}
}

// PlaceConfessionButtons posts the button row in the confessions channel.
// Turning the channel off, or pointing it somewhere else, takes the buttons off the previous message.
func (b *Bot) PlaceConfessionButtons(ctx context.Context, previous, next store.ConfessionConfig) (store.ConfessionConfig, error) {
	if b == nil || b.session == nil {
		return next, nil
	}
	turnedOff := !next.Enabled || !domain.ValidSnowflake(next.ChannelID)
	if previous.ButtonMessageID != "" && (turnedOff || previous.ChannelID != next.ChannelID) {
		b.retireConfessionButton(ctx, previous)
		next.ButtonMessageID = ""
	}
	if turnedOff {
		if previous.ButtonMessageID != "" {
			next.ButtonMessageID = ""
			if err := b.store.SaveConfessionConfig(ctx, next); err != nil {
				return next, errors.New("Could not save confessions.")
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
	messageID, err := b.sendConfession(next.ChannelID, "", noMentions, confessionPromptEmbed(), confessionChannelButtons(), nil)
	if err != nil {
		return next, err
	}
	next.ButtonMessageID = messageID
	if err := b.store.SaveConfessionConfig(ctx, next); err != nil {
		_ = b.session.ChannelMessageDelete(next.ChannelID, messageID)
		return next, errors.New("Could not save confessions.")
	}
	return next, nil
}

func (b *Bot) RestoreConfessionButtons(ctx context.Context) {
	items, err := b.store.ListActiveConfessionConfigs(ctx)
	if err != nil {
		b.log.Error("list confessions", "err", err)
		return
	}
	for _, cfg := range items {
		if _, err := b.PlaceConfessionButtons(ctx, cfg, cfg); err != nil {
			b.log.Error("confession buttons", "guild", cfg.GuildID, "channel", cfg.ChannelID, "err", err)
		}
	}
}

func (b *Bot) attachConfessionButtons(ctx context.Context, cfg store.ConfessionConfig, messageID string) {
	if messageID == "" {
		return
	}
	if cfg.ButtonMessageID != "" && cfg.ButtonMessageID != messageID {
		b.retireConfessionButton(ctx, cfg)
	}
	if err := b.store.SetConfessionButtonMessage(ctx, cfg.GuildID, messageID); err != nil {
		b.log.Error("confession buttons", "guild", cfg.GuildID, "err", err)
	}
}

func (b *Bot) retireConfessionButton(ctx context.Context, cfg store.ConfessionConfig) {
	if cfg.ButtonMessageID == "" || cfg.ChannelID == "" || b.session == nil {
		return
	}
	_, posted, err := b.store.ConfessionByPublicMessage(ctx, cfg.GuildID, cfg.ButtonMessageID)
	if err != nil || posted {
		b.stripMessageButtons(cfg.ChannelID, cfg.ButtonMessageID)
		return
	}
	b.deleteOwn(b.session, cfg.ChannelID, cfg.ButtonMessageID)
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
