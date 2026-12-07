package store

import (
	"context"
	"errors"

	"github.com/BoxingOctopus/squirrelbot/internal/domain"
	"github.com/jackc/pgx/v5"
)

// ErrConfessionClosed means a moderator already approved or rejected it.
var ErrConfessionClosed = errors.New("that confession was already reviewed")

type ConfessionConfig struct {
	GuildID         string `json:"guildId"`
	Enabled         bool   `json:"enabled"`
	ReviewChannelID string `json:"reviewChannelId"`
	ChannelID       string `json:"channelId"`
	LogChannelID    string `json:"logChannelId"`
	ButtonMessageID string `json:"-"`
}

type Confession struct {
	ID              int64
	GuildID         string
	AuthorID        string
	AuthorName      string
	Body            string
	Status          string
	ReviewChannelID string
	ReviewMessageID string
	PublicChannelID string
	PublicMessageID string
	ReviewerID      string
	ReviewerName    string
}

func (s *Store) GetConfessionConfig(ctx context.Context, guildID string) (ConfessionConfig, error) {
	var cfg ConfessionConfig
	err := s.pool.QueryRow(ctx, `
		SELECT guild_id, enabled, review_channel_id, channel_id, log_channel_id, button_message_id
		FROM confession_configs WHERE guild_id = $1`, guildID).Scan(
		&cfg.GuildID, &cfg.Enabled, &cfg.ReviewChannelID, &cfg.ChannelID, &cfg.LogChannelID, &cfg.ButtonMessageID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfessionConfig{GuildID: guildID, Enabled: true}, nil
	}
	return cfg, err
}

func (s *Store) SaveConfessionConfig(ctx context.Context, cfg ConfessionConfig) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO confession_configs (guild_id, enabled, review_channel_id, channel_id, log_channel_id, button_message_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (guild_id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			review_channel_id = EXCLUDED.review_channel_id,
			channel_id = EXCLUDED.channel_id,
			log_channel_id = EXCLUDED.log_channel_id,
			button_message_id = EXCLUDED.button_message_id`,
		cfg.GuildID, cfg.Enabled, cfg.ReviewChannelID, cfg.ChannelID, cfg.LogChannelID, cfg.ButtonMessageID,
	)
	return err
}

func (s *Store) SetConfessionButtonMessage(ctx context.Context, guildID, messageID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE confession_configs SET button_message_id = $2 WHERE guild_id = $1`, guildID, messageID)
	return err
}

func (s *Store) ListActiveConfessionConfigs(ctx context.Context) ([]ConfessionConfig, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT guild_id, enabled, review_channel_id, channel_id, log_channel_id, button_message_id
		FROM confession_configs
		WHERE enabled AND channel_id <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfessionConfig
	for rows.Next() {
		var cfg ConfessionConfig
		if err := rows.Scan(&cfg.GuildID, &cfg.Enabled, &cfg.ReviewChannelID, &cfg.ChannelID, &cfg.LogChannelID, &cfg.ButtonMessageID); err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (s *Store) ConfessionByPublicMessage(ctx context.Context, guildID, messageID string) (Confession, bool, error) {
	if messageID == "" {
		return Confession{}, false, nil
	}
	item, err := scanConfession(s.pool.QueryRow(ctx, `
		SELECT id, guild_id, author_id, author_name, body, status,
		       review_channel_id, review_message_id, public_channel_id, public_message_id,
		       reviewer_id, reviewer_name
		FROM confessions
		WHERE guild_id = $1 AND public_message_id = $2`, guildID, messageID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Confession{}, false, nil
	}
	if err != nil {
		return Confession{}, false, err
	}
	return item, true, nil
}

func (s *Store) CountPendingConfessions(ctx context.Context, guildID, authorID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM confessions
		WHERE guild_id = $1 AND author_id = $2 AND status = 'pending'`, guildID, authorID).Scan(&n)
	return n, err
}

func scanConfession(row pgx.Row) (Confession, error) {
	var item Confession
	err := row.Scan(
		&item.ID, &item.GuildID, &item.AuthorID, &item.AuthorName, &item.Body, &item.Status,
		&item.ReviewChannelID, &item.ReviewMessageID, &item.PublicChannelID, &item.PublicMessageID,
		&item.ReviewerID, &item.ReviewerName,
	)
	return item, err
}

func (s *Store) CreateConfession(ctx context.Context, item Confession) (Confession, error) {
	return scanConfession(s.pool.QueryRow(ctx, `
		INSERT INTO confessions (guild_id, author_id, author_name, body, status)
		VALUES ($1, $2, $3, $4, 'pending')
		RETURNING id, guild_id, author_id, author_name, body, status,
		          review_channel_id, review_message_id, public_channel_id, public_message_id,
		          reviewer_id, reviewer_name`,
		item.GuildID, item.AuthorID, item.AuthorName, item.Body,
	))
}

func (s *Store) AttachConfessionReview(ctx context.Context, id int64, channelID, messageID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE confessions SET review_channel_id = $2, review_message_id = $3 WHERE id = $1`,
		id, channelID, messageID,
	)
	return err
}

func (s *Store) DeleteConfession(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM confessions WHERE id = $1`, id)
	return err
}

func (s *Store) GetConfession(ctx context.Context, guildID string, id int64) (Confession, error) {
	item, err := scanConfession(s.pool.QueryRow(ctx, `
		SELECT id, guild_id, author_id, author_name, body, status,
		       review_channel_id, review_message_id, public_channel_id, public_message_id,
		       reviewer_id, reviewer_name
		FROM confessions WHERE id = $1 AND guild_id = $2`, id, guildID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Confession{}, ErrNotFound
	}
	return item, err
}

// ClaimConfession moves a pending confession to approved or rejected.
// A second moderator gets ErrConfessionClosed.
func (s *Store) ClaimConfession(ctx context.Context, guildID string, id int64, status, reviewerID, reviewerName, publicChannelID string) (Confession, error) {
	if status != domain.ConfessionApproved && status != domain.ConfessionRejected {
		return Confession{}, errors.New("choose approve or reject")
	}
	item, err := scanConfession(s.pool.QueryRow(ctx, `
		UPDATE confessions SET
			status = $3,
			reviewer_id = $4,
			reviewer_name = $5,
			public_channel_id = $6,
			decided_at = now()
		WHERE id = $1 AND guild_id = $2 AND status = 'pending'
		RETURNING id, guild_id, author_id, author_name, body, status,
		          review_channel_id, review_message_id, public_channel_id, public_message_id,
		          reviewer_id, reviewer_name`,
		id, guildID, status, reviewerID, reviewerName, publicChannelID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Confession{}, ErrConfessionClosed
	}
	return item, err
}

func (s *Store) SetConfessionPublicMessage(ctx context.Context, id int64, channelID, messageID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE confessions SET public_channel_id = $2, public_message_id = $3 WHERE id = $1`,
		id, channelID, messageID,
	)
	return err
}

// ReleaseConfession puts an approved confession back to pending when the public post failed.
func (s *Store) ReleaseConfession(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE confessions SET
			status = 'pending',
			reviewer_id = '',
			reviewer_name = '',
			public_channel_id = '',
			public_message_id = '',
			decided_at = NULL
		WHERE id = $1 AND public_message_id = ''`, id)
	return err
}
