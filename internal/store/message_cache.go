package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type CachedMessage struct {
	MessageID string
	GuildID   string
	ChannelID string
	AuthorID  string
	AuthorBot bool
	Content   string
}

// guildLogsMessages finds a server that can post a delete or edit log: one of
// those logs is on and there is a channel to post it in. A server with no
// log_configs row has every log on, as in GetLogConfig. $1 is the guild id.
const guildLogsMessages = `
	SELECT 1 FROM guilds g
	LEFT JOIN log_configs l ON l.guild_id = g.id
	WHERE g.id = $1
		AND COALESCE(l.enabled AND (l.message_delete OR l.message_edit), true)
		AND (COALESCE(l.channel_id, '') <> '' OR g.mod_log_channel_id <> '')`

// CacheMessage saves a copy of a message for the delete and edit logs. It saves
// nothing when the server has no use for the copy.
func (s *Store) CacheMessage(ctx context.Context, msg CachedMessage) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO message_cache (guild_id, message_id, channel_id, author_id, author_bot, content)
		SELECT $1::text, $2::text, $3::text, $4::text, $5::boolean, $6::text
		WHERE EXISTS (`+guildLogsMessages+`)
		ON CONFLICT (message_id) DO UPDATE SET
			content = EXCLUDED.content`,
		msg.GuildID, msg.MessageID, msg.ChannelID, msg.AuthorID, msg.AuthorBot, msg.Content)
	return err
}

// clearUnusedMessages deletes a server's copies once its settings stop using them.
func clearUnusedMessages(ctx context.Context, tx pgx.Tx, guildID string) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM message_cache
		WHERE guild_id = $1 AND NOT EXISTS (`+guildLogsMessages+`)`, guildID)
	return err
}

func (s *Store) GetCachedMessage(ctx context.Context, messageID string) (CachedMessage, error) {
	var msg CachedMessage
	err := s.pool.QueryRow(ctx, `
		SELECT message_id, guild_id, channel_id, author_id, author_bot, content
		FROM message_cache WHERE message_id = $1`, messageID).Scan(
		&msg.MessageID, &msg.GuildID, &msg.ChannelID, &msg.AuthorID, &msg.AuthorBot, &msg.Content,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CachedMessage{}, ErrNotFound
	}
	return msg, err
}

func (s *Store) UpdateCachedMessage(ctx context.Context, messageID, content string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE message_cache SET content = $2 WHERE message_id = $1`,
		messageID, content)
	return err
}

func (s *Store) PopCachedMessage(ctx context.Context, messageID string) (CachedMessage, error) {
	var msg CachedMessage
	err := s.pool.QueryRow(ctx, `
		DELETE FROM message_cache WHERE message_id = $1
		RETURNING message_id, guild_id, channel_id, author_id, author_bot, content`, messageID).Scan(
		&msg.MessageID, &msg.GuildID, &msg.ChannelID, &msg.AuthorID, &msg.AuthorBot, &msg.Content,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CachedMessage{}, ErrNotFound
	}
	return msg, err
}

func (s *Store) DeleteCachedMessages(ctx context.Context, messageIDs []string) error {
	if len(messageIDs) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM message_cache WHERE message_id = ANY($1)`, messageIDs)
	return err
}

func (s *Store) PruneMessageCache(ctx context.Context, maxAge time.Duration) error {
	seconds := int(maxAge.Seconds())
	if seconds <= 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		DELETE FROM message_cache WHERE created_at < now() - make_interval(secs => $1::int)`,
		seconds)
	return err
}
