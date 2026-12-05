package store

import (
	"context"
	"time"
)

type SelfDestructChannel struct {
	GuildID         string
	ChannelID       string
	Preset          string
	LifetimeSeconds int
	Status          string
	BacklogBefore   string
	BacklogAt       *time.Time
	RemovedTotal    int
	Error           string
	Waiting         int
}

type SelfDestructPost struct {
	GuildID   string
	ChannelID string
	MessageID string
}

const selfDestructSelect = `guild_id, channel_id, preset, lifetime_seconds, status, backlog_before, backlog_at, removed_total, error`

func scanSelfDestruct(row scanner, withWaiting bool) (SelfDestructChannel, error) {
	var item SelfDestructChannel
	dest := []any{&item.GuildID, &item.ChannelID, &item.Preset, &item.LifetimeSeconds, &item.Status,
		&item.BacklogBefore, &item.BacklogAt, &item.RemovedTotal, &item.Error}
	if withWaiting {
		dest = append(dest, &item.Waiting)
	}
	err := row.Scan(dest...)
	return item, err
}

func (s *Store) ListSelfDestructChannels(ctx context.Context, guildID string) ([]SelfDestructChannel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+selfDestructSelect+`,
			(SELECT count(*) FROM self_destruct_posts p WHERE p.guild_id = c.guild_id AND p.channel_id = c.channel_id)::int
		FROM self_destruct_channels c WHERE guild_id = $1 ORDER BY channel_id`, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SelfDestructChannel{}
	for rows.Next() {
		item, err := scanSelfDestruct(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SaveSelfDestructChannel arms posts already in the channel only on the first save.
// A later save changes the lifetime for new posts and leaves every running timer alone.
func (s *Store) SaveSelfDestructChannel(ctx context.Context, guildID, channelID, preset string, seconds int, backlogBefore string) (SelfDestructChannel, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO self_destruct_channels (guild_id, channel_id, preset, lifetime_seconds, backlog_before, backlog_at)
		VALUES ($1, $2, $3, $4::int, $5, now() + make_interval(secs => $4::int))
		ON CONFLICT (guild_id, channel_id) DO UPDATE SET
			preset = EXCLUDED.preset,
			lifetime_seconds = EXCLUDED.lifetime_seconds,
			status = 'active',
			error = '',
			updated_at = now()
		RETURNING `+selfDestructSelect,
		guildID, channelID, preset, seconds, backlogBefore)
	return scanSelfDestruct(row, false)
}

func (s *Store) DeleteSelfDestructChannel(ctx context.Context, guildID, channelID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM self_destruct_channels WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ArmSelfDestruct starts one post's timer. It does nothing unless the channel
// self-destructs and timed purge is on.
func (s *Store) ArmSelfDestruct(ctx context.Context, guildID, channelID, messageID string, posted time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO self_destruct_posts (guild_id, channel_id, message_id, delete_at)
		SELECT c.guild_id, c.channel_id, $3, $4::timestamptz + make_interval(secs => c.lifetime_seconds)
		FROM self_destruct_channels c
		JOIN guilds g ON g.id = c.guild_id
		WHERE c.guild_id = $1 AND c.channel_id = $2 AND c.status = 'active' AND g.purge_enabled
		ON CONFLICT DO NOTHING`,
		guildID, channelID, messageID, posted)
	return err
}

// ClaimDueSelfDestructs leases due posts for five minutes, so a failed delete retries later.
func (s *Store) ClaimDueSelfDestructs(ctx context.Context, limit int) ([]SelfDestructPost, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE self_destruct_posts SET delete_at = now() + interval '5 minutes'
		WHERE (channel_id, message_id) IN (
			SELECT p.channel_id, p.message_id
			FROM self_destruct_posts p
			JOIN self_destruct_channels c ON c.guild_id = p.guild_id AND c.channel_id = p.channel_id
			JOIN guilds g ON g.id = p.guild_id
			WHERE p.delete_at <= now() AND c.status = 'active' AND g.purge_enabled
			ORDER BY p.delete_at
			FOR UPDATE OF p SKIP LOCKED
			LIMIT $1
		)
		RETURNING guild_id, channel_id, message_id`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SelfDestructPost{}
	for rows.Next() {
		var item SelfDestructPost
		if err := rows.Scan(&item.GuildID, &item.ChannelID, &item.MessageID); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// FinishSelfDestructs drops timers for posts that are gone and counts them.
func (s *Store) FinishSelfDestructs(ctx context.Context, guildID, channelID string, messageIDs []string) error {
	if len(messageIDs) == 0 {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `DELETE FROM self_destruct_posts WHERE channel_id = $1 AND message_id = ANY($2)`, channelID, messageIDs)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE self_destruct_channels SET removed_total = removed_total + $3, error = '', updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2`,
		guildID, channelID, int(tag.RowsAffected())); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ClaimDueBacklogs leases each due backlog for a minute while the bot clears it.
func (s *Store) ClaimDueBacklogs(ctx context.Context, limit int) ([]SelfDestructChannel, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE self_destruct_channels SET backlog_at = now() + interval '1 minute'
		WHERE (guild_id, channel_id) IN (
			SELECT c.guild_id, c.channel_id
			FROM self_destruct_channels c
			JOIN guilds g ON g.id = c.guild_id
			WHERE c.status = 'active' AND c.backlog_at <= now() AND g.purge_enabled
			ORDER BY c.backlog_at
			FOR UPDATE OF c SKIP LOCKED
			LIMIT $1
		)
		RETURNING `+selfDestructSelect, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SelfDestructChannel{}
	for rows.Next() {
		item, err := scanSelfDestruct(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SaveBacklogProgress records a backlog page. An empty cursor means the backlog is done.
func (s *Store) SaveBacklogProgress(ctx context.Context, guildID, channelID, cursor string, removed int) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE self_destruct_channels SET
			backlog_before = $3,
			backlog_at = CASE WHEN $3 = '' THEN NULL ELSE backlog_at END,
			removed_total = removed_total + $4,
			error = '',
			updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2`,
		guildID, channelID, cursor, removed)
	return err
}

func (s *Store) FailSelfDestruct(ctx context.Context, guildID, channelID, reason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE self_destruct_channels SET
			error = $3,
			backlog_at = CASE WHEN backlog_at IS NULL THEN NULL ELSE now() + interval '15 minutes' END,
			updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2`,
		guildID, channelID, reason)
	return err
}

func (s *Store) MissSelfDestruct(ctx context.Context, guildID, channelID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE self_destruct_channels SET status = 'missing', error = 'That channel is gone.', backlog_at = NULL, updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM self_destruct_posts WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
