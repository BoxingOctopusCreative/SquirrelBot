package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type ReleaseNoteConfig struct {
	GuildID   string `json:"guildId"`
	Enabled   bool   `json:"enabled"`
	ChannelID string `json:"channelId"`
	RoleID    string `json:"roleId"`
	// PostedThrough is when the newest release this server is done with was published.
	PostedThrough time.Time `json:"-"`
}

func (s *Store) GetReleaseNotes(ctx context.Context, guildID string) (ReleaseNoteConfig, error) {
	cfg := ReleaseNoteConfig{GuildID: guildID}
	err := s.pool.QueryRow(ctx, `
		SELECT enabled, channel_id, role_id, posted_through
		FROM release_note_configs WHERE guild_id = $1`, guildID).Scan(
		&cfg.Enabled, &cfg.ChannelID, &cfg.RoleID, &cfg.PostedThrough,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	return cfg, err
}

// SaveReleaseNotes saves the settings. Posting starts with the next release, so releases
// published before the feature was on and had a channel are never posted.
func (s *Store) SaveReleaseNotes(ctx context.Context, cfg ReleaseNoteConfig) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO release_note_configs (guild_id, enabled, channel_id, role_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (guild_id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			channel_id = EXCLUDED.channel_id,
			role_id = EXCLUDED.role_id,
			posted_through = CASE
				WHEN release_note_configs.enabled AND release_note_configs.channel_id <> ''
				THEN release_note_configs.posted_through
				ELSE now()
			END`,
		cfg.GuildID, cfg.Enabled, cfg.ChannelID, cfg.RoleID,
	)
	return err
}

// ListActiveReleaseNotes returns the servers that want release notes and have a channel for them.
func (s *Store) ListActiveReleaseNotes(ctx context.Context) ([]ReleaseNoteConfig, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT guild_id, enabled, channel_id, role_id, posted_through
		FROM release_note_configs
		WHERE enabled AND channel_id <> ''
		ORDER BY guild_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReleaseNoteConfig{}
	for rows.Next() {
		var cfg ReleaseNoteConfig
		if err := rows.Scan(&cfg.GuildID, &cfg.Enabled, &cfg.ChannelID, &cfg.RoleID, &cfg.PostedThrough); err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (s *Store) MarkReleasePosted(ctx context.Context, guildID string, publishedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE release_note_configs SET posted_through = GREATEST(posted_through, $2)
		WHERE guild_id = $1`, guildID, publishedAt)
	return err
}
