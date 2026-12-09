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

func (s *Store) CacheMessage(ctx context.Context, msg CachedMessage) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO message_cache (message_id, guild_id, channel_id, author_id, author_bot, content)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (message_id) DO UPDATE SET
			content = EXCLUDED.content`,
		msg.MessageID, msg.GuildID, msg.ChannelID, msg.AuthorID, msg.AuthorBot, msg.Content)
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
