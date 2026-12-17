package discord

import (
	"context"
	"fmt"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
)

// discordCannotDM is Discord's error code for a user who does not take DMs from the bot.
const discordCannotDM = 50007

// RunDueCommandTimers sends every custom command timer that is due now.
func (b *Bot) RunDueCommandTimers(ctx context.Context) { b.sendDueCommandTimers(ctx) }

// sendDueCommandTimers DMs each member whose custom command timer is due. A timer
// stops for good when its member left the server or does not take DMs.
func (b *Bot) sendDueCommandTimers(ctx context.Context) {
	items, err := b.store.ClaimDueCommandTimers(ctx, 25)
	if err != nil {
		b.log.Error("claim command timers", "err", err)
		return
	}
	for _, item := range items {
		if err := b.deliverCommandTimer(ctx, item); err != nil {
			b.log.Warn("command timer", "id", item.ID, "guild", item.GuildID, "command", item.CommandName, "err", err)
		}
	}
}

func (b *Bot) deliverCommandTimer(ctx context.Context, item store.CommandTimer) error {
	if _, err := b.session.GuildMember(item.GuildID, item.UserID); err != nil {
		if statusOf(err) == 404 {
			return b.store.DeleteCommandTimer(ctx, item.ID)
		}
		return err
	}
	channel, err := b.session.UserChannelCreate(item.UserID)
	if err == nil {
		err = sendScripted(b.session, channel.ID, script.Effect{
			Value:  timerContent(item, b.commandPrefix(ctx, item.GuildID), b.guildName(item.GuildID)),
			Embeds: item.Embeds,
		})
	}
	if err != nil {
		if statusOf(err) == 403 || discordCode(err) == discordCannotDM {
			return b.store.DeleteCommandTimer(ctx, item.ID)
		}
		return err
	}
	return nil
}

// timerContent adds a small line under the message saying where it came from, so a
// member who forgot about a timer knows which command to stop.
func timerContent(item store.CommandTimer, prefix, guildName string) string {
	note := fmt.Sprintf("-# Reminder from %s%s in %s.", prefix, item.CommandName, guildName)
	if item.Repeating {
		note = fmt.Sprintf("-# Repeating reminder from %s%s in %s.", prefix, item.CommandName, guildName)
	}
	if item.Content == "" {
		return note
	}
	return item.Content + "\n" + note
}

func (b *Bot) commandPrefix(ctx context.Context, guildID string) string {
	if guild, err := b.store.GetGuild(ctx, guildID); err == nil && guild.Prefix != "" {
		return guild.Prefix
	}
	return "!"
}
