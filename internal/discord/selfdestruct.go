package discord

import (
	"context"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

const (
	selfDestructBatch   = 200
	backlogBatch        = 5
	backlogPageBudget   = 10
	unknownMessageError = 10008
)

func (b *Bot) armSelfDestruct(m *discordgo.MessageCreate) {
	if m.GuildID == "" || m.Message == nil {
		return
	}
	posted := m.Timestamp
	if posted.IsZero() {
		posted = time.Now()
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	if err := b.store.ArmSelfDestruct(ctx, m.GuildID, m.ChannelID, m.ID, posted); err != nil {
		b.log.Error("arm self-destruct", "guild", m.GuildID, "channel", m.ChannelID, "err", err)
	}
}

// RunSelfDestructs deletes posts whose timers ran out, then clears posts that were
// already in a channel when self-destruct was turned on.
// The scheduler calls this. Tests call it directly.
func (b *Bot) RunSelfDestructs(ctx context.Context) {
	posts, err := b.store.ClaimDueSelfDestructs(ctx, selfDestructBatch)
	if err != nil {
		b.log.Error("claim self-destructs", "err", err)
	} else {
		type channelKey struct{ guildID, channelID string }
		var order []channelKey
		groups := map[channelKey][]string{}
		for _, post := range posts {
			key := channelKey{post.GuildID, post.ChannelID}
			if _, ok := groups[key]; !ok {
				order = append(order, key)
			}
			groups[key] = append(groups[key], post.MessageID)
		}
		for _, key := range order {
			b.destroyPosts(ctx, key.guildID, key.channelID, groups[key])
		}
	}
	backlogs, err := b.store.ClaimDueBacklogs(ctx, backlogBatch)
	if err != nil {
		b.log.Error("claim self-destruct backlogs", "err", err)
		return
	}
	for _, item := range backlogs {
		b.clearBacklog(ctx, item)
	}
}

// destroyPosts tries one bulk delete. If that fails, it deletes each post alone,
// so one post someone already removed does not hold up the rest.
func (b *Bot) destroyPosts(ctx context.Context, guildID, channelID string, ids []string) {
	for _, id := range ids {
		b.muted.mark(id)
	}
	err := deleteMessageIDs(b.session, channelID, ids)
	if err == nil {
		b.finishPosts(ctx, guildID, channelID, ids)
		return
	}
	if missing, _ := purgeFailure(err); missing || statusOf(err) == 403 {
		b.stopSelfDestruct(ctx, guildID, channelID, err)
		return
	}
	gone := make([]string, 0, len(ids))
	for _, id := range ids {
		err := b.session.ChannelMessageDelete(channelID, id)
		if err == nil || discordCode(err) == unknownMessageError {
			gone = append(gone, id)
			continue
		}
		b.finishPosts(ctx, guildID, channelID, gone)
		b.stopSelfDestruct(ctx, guildID, channelID, err)
		return
	}
	b.finishPosts(ctx, guildID, channelID, gone)
}

func (b *Bot) finishPosts(ctx context.Context, guildID, channelID string, ids []string) {
	if err := b.store.FinishSelfDestructs(ctx, guildID, channelID, ids); err != nil {
		b.log.Error("finish self-destructs", "guild", guildID, "channel", channelID, "err", err)
	}
}

// clearBacklog deletes posts older than the moment self-destruct was turned on.
// Pages come newest first, so the first post past the bulk-delete window ends it.
func (b *Bot) clearBacklog(ctx context.Context, item store.SelfDestructChannel) {
	now := time.Now()
	before := item.BacklogBefore
	removed := 0
	for page := 0; page < backlogPageBudget; page++ {
		messages, err := b.session.ChannelMessages(item.ChannelID, 100, before, "", "")
		if err != nil {
			b.saveBacklog(ctx, item, before, removed)
			b.stopSelfDestruct(ctx, item.GuildID, item.ChannelID, err)
			return
		}
		done := len(messages) < 100
		ids := make([]string, 0, len(messages))
		for _, message := range messages {
			if domain.TooOldToBulkDelete(message.Timestamp, now) {
				done = true
				break
			}
			ids = append(ids, message.ID)
			b.muted.mark(message.ID)
		}
		if err := deleteMessageIDs(b.session, item.ChannelID, ids); err != nil {
			b.saveBacklog(ctx, item, before, removed)
			b.stopSelfDestruct(ctx, item.GuildID, item.ChannelID, err)
			return
		}
		removed += len(ids)
		if done {
			b.saveBacklog(ctx, item, "", removed)
			return
		}
		before = messages[len(messages)-1].ID
	}
	b.saveBacklog(ctx, item, before, removed)
}

func (b *Bot) saveBacklog(ctx context.Context, item store.SelfDestructChannel, cursor string, removed int) {
	if err := b.store.SaveBacklogProgress(ctx, item.GuildID, item.ChannelID, cursor, removed); err != nil {
		b.log.Error("save self-destruct backlog", "guild", item.GuildID, "channel", item.ChannelID, "err", err)
	}
}

func (b *Bot) stopSelfDestruct(ctx context.Context, guildID, channelID string, cause error) {
	missing, text := purgeFailure(cause)
	var err error
	if missing {
		err = b.store.MissSelfDestruct(ctx, guildID, channelID)
	} else {
		err = b.store.FailSelfDestruct(ctx, guildID, channelID, text)
	}
	if err != nil {
		b.log.Error("record self-destruct failure", "guild", guildID, "channel", channelID, "err", err)
		return
	}
	b.log.Warn("self-destruct", "guild", guildID, "channel", channelID, "err", cause)
}
