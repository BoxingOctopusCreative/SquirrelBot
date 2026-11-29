package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// IntroductionConfig is one server's introductions channel.
type IntroductionConfig struct {
	GuildID         string
	Enabled         bool
	ChannelName     string
	ChannelID       string
	Template        string
	ButtonMessageID string
}

// Introduction is one member's current bio message.
type Introduction struct {
	GuildID     string
	UserID      string
	MessageID   string
	SubmittedAt time.Time
}

func (s *Store) GetIntroductionConfig(ctx context.Context, guildID string) (IntroductionConfig, error) {
	var cfg IntroductionConfig
	err := s.pool.QueryRow(ctx, `
		SELECT guild_id, enabled, channel_name, channel_id, template, button_message_id
		FROM introduction_configs WHERE guild_id = $1`, guildID).Scan(
		&cfg.GuildID, &cfg.Enabled, &cfg.ChannelName, &cfg.ChannelID, &cfg.Template, &cfg.ButtonMessageID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return IntroductionConfig{GuildID: guildID}, nil
	}
	if err != nil {
		return IntroductionConfig{}, err
	}
	return cfg, nil
}

func (s *Store) SaveIntroductionConfig(ctx context.Context, cfg IntroductionConfig) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO introduction_configs (guild_id, enabled, channel_name, channel_id, template, button_message_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (guild_id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			channel_name = EXCLUDED.channel_name,
			channel_id = EXCLUDED.channel_id,
			template = EXCLUDED.template,
			button_message_id = EXCLUDED.button_message_id`,
		cfg.GuildID, cfg.Enabled, cfg.ChannelName, cfg.ChannelID, cfg.Template, cfg.ButtonMessageID,
	)
	return err
}

func (s *Store) ListEnabledIntroductions(ctx context.Context) ([]IntroductionConfig, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT guild_id, enabled, channel_name, channel_id, template, button_message_id
		FROM introduction_configs WHERE enabled`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IntroductionConfig
	for rows.Next() {
		var cfg IntroductionConfig
		if err := rows.Scan(&cfg.GuildID, &cfg.Enabled, &cfg.ChannelName, &cfg.ChannelID, &cfg.Template, &cfg.ButtonMessageID); err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (s *Store) IntroductionByButton(ctx context.Context, messageID string) (IntroductionConfig, bool, error) {
	if messageID == "" {
		return IntroductionConfig{}, false, nil
	}
	var cfg IntroductionConfig
	err := s.pool.QueryRow(ctx, `
		SELECT guild_id, enabled, channel_name, channel_id, template, button_message_id
		FROM introduction_configs WHERE button_message_id = $1`, messageID).Scan(
		&cfg.GuildID, &cfg.Enabled, &cfg.ChannelName, &cfg.ChannelID, &cfg.Template, &cfg.ButtonMessageID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return IntroductionConfig{}, false, nil
	}
	if err != nil {
		return IntroductionConfig{}, false, err
	}
	return cfg, true, nil
}

func (s *Store) GetIntroduction(ctx context.Context, guildID, userID string) (Introduction, bool, error) {
	var item Introduction
	err := s.pool.QueryRow(ctx, `
		SELECT guild_id, user_id, message_id, submitted_at
		FROM introductions WHERE guild_id = $1 AND user_id = $2`, guildID, userID).Scan(
		&item.GuildID, &item.UserID, &item.MessageID, &item.SubmittedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Introduction{}, false, nil
	}
	if err != nil {
		return Introduction{}, false, err
	}
	return item, true, nil
}

func (s *Store) SaveIntroduction(ctx context.Context, item Introduction) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO introductions (guild_id, user_id, message_id, submitted_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (guild_id, user_id) DO UPDATE SET
			message_id = EXCLUDED.message_id,
			submitted_at = now()`,
		item.GuildID, item.UserID, item.MessageID,
	)
	return err
}
