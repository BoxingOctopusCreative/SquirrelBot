package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/jackc/pgx/v5"
)

type ChannelLockConfig struct {
	GuildID           string   `json:"guildId"`
	Enabled           bool     `json:"enabled"`
	AllowedRoleIDs    []string `json:"allowedRoleIds"`
	ArchiveCategoryID string   `json:"archiveCategoryId"`
}

// ChannelLock is a channel the bot locked or archived. ParentID and Overwrites are what
// the channel had before, so the bot can put them back.
type ChannelLock struct {
	GuildID    string
	ChannelID  string
	Locked     bool
	Archived   bool
	ParentID   string
	Overwrites []domain.ChannelRule
}

func (s *Store) GetChannelLockConfig(ctx context.Context, guildID string) (ChannelLockConfig, error) {
	cfg := ChannelLockConfig{GuildID: guildID, AllowedRoleIDs: []string{}}
	var roles []byte
	err := s.pool.QueryRow(ctx, `
		SELECT enabled, allowed_role_ids, archive_category_id
		FROM channel_lock_configs WHERE guild_id = $1`, guildID).Scan(
		&cfg.Enabled, &roles, &cfg.ArchiveCategoryID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	cfg.AllowedRoleIDs = decodeIDs(roles)
	return cfg, err
}

func (s *Store) SaveChannelLockConfig(ctx context.Context, cfg ChannelLockConfig) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO channel_lock_configs (guild_id, enabled, allowed_role_ids, archive_category_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (guild_id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			allowed_role_ids = EXCLUDED.allowed_role_ids,
			archive_category_id = EXCLUDED.archive_category_id`,
		cfg.GuildID, cfg.Enabled, encodeIDs(cfg.AllowedRoleIDs), cfg.ArchiveCategoryID,
	)
	return err
}

func (s *Store) GetChannelLock(ctx context.Context, guildID, channelID string) (ChannelLock, error) {
	item := ChannelLock{GuildID: guildID, ChannelID: channelID}
	var overwrites []byte
	err := s.pool.QueryRow(ctx, `
		SELECT locked, archived, parent_id, overwrites
		FROM channel_locks WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID).Scan(
		&item.Locked, &item.Archived, &item.ParentID, &overwrites,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ChannelLock{}, ErrNotFound
	}
	if err != nil {
		return ChannelLock{}, err
	}
	return item, json.Unmarshal(overwrites, &item.Overwrites)
}

func (s *Store) SaveChannelLock(ctx context.Context, item ChannelLock) error {
	if item.Overwrites == nil {
		item.Overwrites = []domain.ChannelRule{}
	}
	overwrites, err := json.Marshal(item.Overwrites)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO channel_locks (guild_id, channel_id, locked, archived, parent_id, overwrites)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (guild_id, channel_id) DO UPDATE SET
			locked = EXCLUDED.locked,
			archived = EXCLUDED.archived,
			parent_id = EXCLUDED.parent_id,
			overwrites = EXCLUDED.overwrites`,
		item.GuildID, item.ChannelID, item.Locked, item.Archived, item.ParentID, overwrites,
	)
	return err
}

func (s *Store) DeleteChannelLock(ctx context.Context, guildID, channelID string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM channel_locks WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID)
	return err
}
