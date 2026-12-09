package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type BirthdayConfig struct {
	GuildID   string `json:"guildId"`
	Enabled   bool   `json:"enabled"`
	ChannelID string `json:"channelId"`
	Message   string `json:"message"`
	Timezone  string `json:"timezone"`
}

type Birthday struct {
	GuildID          string    `json:"guildId"`
	UserID           string    `json:"userId"`
	UserName         string    `json:"userName"`
	Month            int       `json:"month"`
	Day              int       `json:"day"`
	BirthYear        *int      `json:"birthYear"`
	LastNotifiedYear int       `json:"lastNotifiedYear"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

func defaultBirthdayConfig(guildID string) BirthdayConfig {
	return BirthdayConfig{
		GuildID:  guildID,
		Timezone: "UTC",
	}
}

func (s *Store) GetBirthdayConfig(ctx context.Context, guildID string) (BirthdayConfig, error) {
	var cfg BirthdayConfig
	err := s.pool.QueryRow(ctx, `
		SELECT guild_id, enabled, channel_id, message, timezone
		FROM birthday_configs WHERE guild_id = $1`, guildID).Scan(
		&cfg.GuildID, &cfg.Enabled, &cfg.ChannelID, &cfg.Message, &cfg.Timezone,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultBirthdayConfig(guildID), nil
	}
	if err != nil {
		return BirthdayConfig{}, err
	}
	if cfg.Timezone == "" {
		cfg.Timezone = "UTC"
	}
	return cfg, nil
}

func (s *Store) SaveBirthdayConfig(ctx context.Context, cfg BirthdayConfig) error {
	if cfg.Timezone == "" {
		cfg.Timezone = "UTC"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO birthday_configs (guild_id, enabled, channel_id, message, timezone)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (guild_id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			channel_id = EXCLUDED.channel_id,
			message = EXCLUDED.message,
			timezone = EXCLUDED.timezone`,
		cfg.GuildID, cfg.Enabled, cfg.ChannelID, cfg.Message, cfg.Timezone,
	)
	return err
}

func (s *Store) ListEnabledBirthdayConfigs(ctx context.Context) ([]BirthdayConfig, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT guild_id, enabled, channel_id, message, timezone
		FROM birthday_configs
		WHERE enabled = TRUE AND channel_id <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BirthdayConfig{}
	for rows.Next() {
		var cfg BirthdayConfig
		if err := rows.Scan(&cfg.GuildID, &cfg.Enabled, &cfg.ChannelID, &cfg.Message, &cfg.Timezone); err != nil {
			return nil, err
		}
		if cfg.Timezone == "" {
			cfg.Timezone = "UTC"
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (s *Store) UpsertBirthday(ctx context.Context, b Birthday) (Birthday, error) {
	var out Birthday
	err := s.pool.QueryRow(ctx, `
		INSERT INTO birthdays (guild_id, user_id, user_name, month, day, birth_year, last_notified_year, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 0, NOW())
		ON CONFLICT (guild_id, user_id) DO UPDATE SET
			user_name = EXCLUDED.user_name,
			month = EXCLUDED.month,
			day = EXCLUDED.day,
			birth_year = EXCLUDED.birth_year,
			last_notified_year = CASE
				WHEN birthdays.month <> EXCLUDED.month OR birthdays.day <> EXCLUDED.day THEN 0
				ELSE birthdays.last_notified_year
			END,
			updated_at = NOW()
		RETURNING guild_id, user_id, user_name, month, day, birth_year, last_notified_year, updated_at`,
		b.GuildID, b.UserID, b.UserName, b.Month, b.Day, b.BirthYear,
	).Scan(&out.GuildID, &out.UserID, &out.UserName, &out.Month, &out.Day, &out.BirthYear, &out.LastNotifiedYear, &out.UpdatedAt)
	return out, err
}

func (s *Store) GetBirthday(ctx context.Context, guildID, userID string) (Birthday, bool, error) {
	var out Birthday
	err := s.pool.QueryRow(ctx, `
		SELECT guild_id, user_id, user_name, month, day, birth_year, last_notified_year, updated_at
		FROM birthdays WHERE guild_id = $1 AND user_id = $2`, guildID, userID).Scan(
		&out.GuildID, &out.UserID, &out.UserName, &out.Month, &out.Day, &out.BirthYear, &out.LastNotifiedYear, &out.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Birthday{}, false, nil
	}
	if err != nil {
		return Birthday{}, false, err
	}
	return out, true, nil
}

func (s *Store) ListBirthdays(ctx context.Context, guildID string) ([]Birthday, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT guild_id, user_id, user_name, month, day, birth_year, last_notified_year, updated_at
		FROM birthdays
		WHERE guild_id = $1
		ORDER BY month ASC, day ASC, user_name ASC, user_id ASC`, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Birthday{}
	for rows.Next() {
		var b Birthday
		if err := rows.Scan(&b.GuildID, &b.UserID, &b.UserName, &b.Month, &b.Day, &b.BirthYear, &b.LastNotifiedYear, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) DeleteBirthday(ctx context.Context, guildID, userID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM birthdays WHERE guild_id = $1 AND user_id = $2`, guildID, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ResetBirthdays(ctx context.Context, guildID string) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM birthdays WHERE guild_id = $1`, guildID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) DueBirthdays(ctx context.Context, guildID string, month, day, year int, includeFeb29 bool) ([]Birthday, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT guild_id, user_id, user_name, month, day, birth_year, last_notified_year, updated_at
		FROM birthdays
		WHERE guild_id = $1
		  AND last_notified_year < $4
		  AND ((month = $2 AND day = $3) OR ($5 AND month = 2 AND day = 29))
		ORDER BY user_id ASC`,
		guildID, month, day, year, includeFeb29,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Birthday{}
	for rows.Next() {
		var b Birthday
		if err := rows.Scan(&b.GuildID, &b.UserID, &b.UserName, &b.Month, &b.Day, &b.BirthYear, &b.LastNotifiedYear, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) MarkBirthdayNotified(ctx context.Context, guildID, userID string, year int) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE birthdays SET last_notified_year = $3
		WHERE guild_id = $1 AND user_id = $2`,
		guildID, userID, year,
	)
	return err
}
