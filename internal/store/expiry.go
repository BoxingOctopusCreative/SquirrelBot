package store

import (
	"context"
	"time"
)

type ChannelExpiry struct {
	GuildID         string
	ChannelID       string
	Preset          string
	LifetimeSeconds int
	Status          string
	LastSweepAt     *time.Time
	RemovedTotal    int
	Error           string
}

const expirySelect = `guild_id, channel_id, preset, lifetime_seconds, status, last_sweep_at, removed_total, error`

func scanExpiry(row scanner) (ChannelExpiry, error) {
	var item ChannelExpiry
	err := row.Scan(&item.GuildID, &item.ChannelID, &item.Preset, &item.LifetimeSeconds, &item.Status,
		&item.LastSweepAt, &item.RemovedTotal, &item.Error)
	return item, err
}

func (s *Store) ListChannelExpiries(ctx context.Context, guildID string) ([]ChannelExpiry, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+expirySelect+` FROM channel_expiries WHERE guild_id = $1 ORDER BY channel_id`, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChannelExpiry{}
	for rows.Next() {
		item, err := scanExpiry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) SaveChannelExpiry(ctx context.Context, guildID, channelID, preset string, seconds int) (ChannelExpiry, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO channel_expiries (guild_id, channel_id, preset, lifetime_seconds)
		VALUES ($1, $2, $3, $4::int)
		ON CONFLICT (guild_id, channel_id) DO UPDATE SET
			preset = EXCLUDED.preset,
			lifetime_seconds = EXCLUDED.lifetime_seconds,
			status = 'active',
			next_sweep_at = now(),
			removed_total = 0,
			error = '',
			updated_at = now()
		RETURNING `+expirySelect,
		guildID, channelID, preset, seconds)
	return scanExpiry(row)
}

func (s *Store) DeleteChannelExpiry(ctx context.Context, guildID, channelID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM channel_expiries WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClaimDueExpiries pushes each claimed channel's next sweep a minute out before
// the bot touches Discord, so a slow sweep is not claimed twice.
func (s *Store) ClaimDueExpiries(ctx context.Context, limit int) ([]ChannelExpiry, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE channel_expiries SET next_sweep_at = now() + interval '1 minute'
		WHERE (guild_id, channel_id) IN (
			SELECT channel_expiries.guild_id, channel_expiries.channel_id
			FROM channel_expiries
			JOIN guilds ON guilds.id = channel_expiries.guild_id
			WHERE channel_expiries.status = 'active'
				AND channel_expiries.next_sweep_at <= now()
				AND guilds.purge_enabled
			ORDER BY channel_expiries.next_sweep_at, channel_expiries.channel_id
			FOR UPDATE OF channel_expiries SKIP LOCKED
			LIMIT $1
		)
		RETURNING `+expirySelect, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChannelExpiry{}
	for rows.Next() {
		item, err := scanExpiry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// FinishExpirySweep records a sweep. A failed sweep waits 15 minutes before the next try.
func (s *Store) FinishExpirySweep(ctx context.Context, guildID, channelID string, removed int, reason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE channel_expiries SET
			last_sweep_at = now(),
			removed_total = removed_total + $3,
			error = $4,
			next_sweep_at = CASE WHEN $4 = '' THEN next_sweep_at ELSE now() + interval '15 minutes' END,
			updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2 AND status = 'active'`,
		guildID, channelID, removed, reason)
	return err
}

func (s *Store) MissExpiry(ctx context.Context, guildID, channelID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE channel_expiries SET status = 'missing', error = 'That channel is gone.', last_sweep_at = now(), updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2 AND status = 'active'`,
		guildID, channelID)
	return err
}
