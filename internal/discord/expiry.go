package discord

import (
	"context"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
)

const (
	expiryBatch      = 5
	expiryPageBudget = 10
)

// RunDueExpiries deletes messages that have outlived their channel's message lifetime.
// The scheduler calls this. Tests call it directly.
func (b *Bot) RunDueExpiries(ctx context.Context) {
	items, err := b.store.ClaimDueExpiries(ctx, expiryBatch)
	if err != nil {
		b.log.Error("claim message lifetimes", "err", err)
		return
	}
	for _, item := range items {
		b.sweepExpiry(ctx, item)
	}
}

// sweepExpiry asks Discord only for messages posted before the cutoff. Pages come
// newest first, so the first message past the bulk-delete window ends the sweep.
func (b *Bot) sweepExpiry(ctx context.Context, item store.ChannelExpiry) {
	now := time.Now()
	cutoff := now.Add(-time.Duration(item.LifetimeSeconds) * time.Second)
	before := domain.SnowflakeAt(cutoff)
	removed := 0
	for page := 0; page < expiryPageBudget; page++ {
		messages, err := b.session.ChannelMessages(item.ChannelID, 100, before, "", "")
		if err != nil {
			b.failExpiry(ctx, item, removed, err)
			return
		}
		done := len(messages) < 100
		ids := make([]string, 0, len(messages))
		for _, message := range messages {
			if domain.TooOldToBulkDelete(message.Timestamp, now) {
				done = true
				break
			}
			if message.Timestamp.After(cutoff) {
				continue
			}
			ids = append(ids, message.ID)
			b.muted.mark(message.ID)
		}
		if err := deleteMessageIDs(b.session, item.ChannelID, ids); err != nil {
			b.failExpiry(ctx, item, removed, err)
			return
		}
		removed += len(ids)
		if done {
			break
		}
		before = messages[len(messages)-1].ID
	}
	if err := b.store.FinishExpirySweep(ctx, item.GuildID, item.ChannelID, removed, ""); err != nil {
		b.log.Error("finish message lifetime sweep", "guild", item.GuildID, "channel", item.ChannelID, "err", err)
	}
}

func (b *Bot) failExpiry(ctx context.Context, item store.ChannelExpiry, removed int, cause error) {
	missing, text := purgeFailure(cause)
	var err error
	if missing {
		err = b.store.MissExpiry(ctx, item.GuildID, item.ChannelID)
	} else {
		err = b.store.FinishExpirySweep(ctx, item.GuildID, item.ChannelID, removed, text)
	}
	if err != nil {
		b.log.Error("record message lifetime failure", "guild", item.GuildID, "channel", item.ChannelID, "err", err)
		return
	}
	b.log.Warn("message lifetime", "guild", item.GuildID, "channel", item.ChannelID, "err", cause)
}
