package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

type Guild struct {
	ID                   string    `json:"id"`
	Name                 string    `json:"name"`
	Icon                 string    `json:"icon"`
	ModLogChannelID      string    `json:"modLogChannelId"`
	ModRoleID            string    `json:"modRoleId"`
	AdminRoleID          string    `json:"adminRoleId"`
	WelcomeChannelID     string    `json:"welcomeChannelId"`
	WelcomeMessage       string    `json:"welcomeMessage"`
	LeaveChannelID       string    `json:"leaveChannelId"`
	LeaveMessage         string    `json:"leaveMessage"`
	AutoroleID           string    `json:"autoroleId"`
	Prefix               string    `json:"prefix"`
	WelcomeEnabled       bool      `json:"welcomeEnabled"`
	FirecallEnabled      bool      `json:"firecallEnabled"`
	AnnouncementsEnabled bool      `json:"announcementsEnabled"`
	ReactionsEnabled     bool      `json:"reactionsEnabled"`
	PurgeEnabled         bool      `json:"purgeEnabled"`
	ThreadCleanupEnabled bool      `json:"threadCleanupEnabled"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

func (s *Store) EnsureGuild(ctx context.Context, id, name, icon string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO guilds (id, name, icon)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET
			name = CASE WHEN EXCLUDED.name <> '' THEN EXCLUDED.name ELSE guilds.name END,
			icon = CASE WHEN EXCLUDED.icon <> '' THEN EXCLUDED.icon ELSE guilds.icon END,
			updated_at = now()`, id, name, icon)
	return err
}

func (s *Store) GetGuild(ctx context.Context, id string) (Guild, error) {
	var g Guild
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, icon, mod_log_channel_id, mod_role_id, admin_role_id,
		       welcome_channel_id, welcome_message, leave_channel_id, leave_message,
		       autorole_id, prefix, welcome_enabled, firecall_enabled, announcements_enabled,
		       reactions_enabled, purge_enabled, thread_cleanup_enabled, updated_at
		FROM guilds WHERE id = $1`, id).Scan(
		&g.ID, &g.Name, &g.Icon, &g.ModLogChannelID, &g.ModRoleID, &g.AdminRoleID,
		&g.WelcomeChannelID, &g.WelcomeMessage, &g.LeaveChannelID, &g.LeaveMessage, &g.AutoroleID, &g.Prefix,
		&g.WelcomeEnabled, &g.FirecallEnabled, &g.AnnouncementsEnabled, &g.ReactionsEnabled, &g.PurgeEnabled,
		&g.ThreadCleanupEnabled, &g.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Guild{}, ErrNotFound
	}
	return g, err
}

func (s *Store) ManagerRoleIDs(ctx context.Context, guildID string) ([]string, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT manager_role_ids FROM guilds WHERE id = $1`, guildID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return decodeIDs(raw), nil
}

func (s *Store) SetManagerRoleIDs(ctx context.Context, guildID string, ids []string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE guilds SET manager_role_ids = $2, updated_at = now() WHERE id = $1`,
		guildID, encodeIDs(ids),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateGuildSettings(ctx context.Context, g Guild) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE guilds SET
			mod_log_channel_id = $2,
			mod_role_id = $3,
			admin_role_id = $4,
			welcome_channel_id = $5,
			welcome_message = $6,
			leave_channel_id = $7,
			leave_message = $8,
			autorole_id = $9,
			prefix = $10,
			welcome_enabled = $11,
			updated_at = now()
		WHERE id = $1`,
		g.ID, g.ModLogChannelID, g.ModRoleID, g.AdminRoleID,
		g.WelcomeChannelID, g.WelcomeMessage, g.LeaveChannelID, g.LeaveMessage, g.AutoroleID, g.Prefix,
		g.WelcomeEnabled,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	// The mod log is where logs go when logging has no channel of its own.
	if err := clearUnusedMessages(ctx, tx, g.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) setGuildBool(ctx context.Context, query, guildID string, on bool) error {
	tag, err := s.pool.Exec(ctx, query, guildID, on)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetFirecallEnabled(ctx context.Context, guildID string, on bool) error {
	return s.setGuildBool(ctx, `UPDATE guilds SET firecall_enabled = $2, updated_at = now() WHERE id = $1`, guildID, on)
}

func (s *Store) SetAnnouncementsEnabled(ctx context.Context, guildID string, on bool) error {
	return s.setGuildBool(ctx, `UPDATE guilds SET announcements_enabled = $2, updated_at = now() WHERE id = $1`, guildID, on)
}

func (s *Store) SetReactionsEnabled(ctx context.Context, guildID string, on bool) error {
	return s.setGuildBool(ctx, `UPDATE guilds SET reactions_enabled = $2, updated_at = now() WHERE id = $1`, guildID, on)
}

type Counts struct {
	ScheduledAnnouncements int `json:"scheduledAnnouncements"`
	ActiveEscalations      int `json:"activeEscalations"`
	PendingGate            int `json:"pendingGate"`
	Cases                  int `json:"cases"`
	OpenTickets            int `json:"openTickets"`
}

func (s *Store) Counts(ctx context.Context, guildID string) (Counts, error) {
	var c Counts
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM announcements WHERE guild_id = $1 AND status = 'scheduled'),
			(SELECT count(*) FROM escalations WHERE guild_id = $1 AND status = 'active'),
			(SELECT count(*) FROM gate_members WHERE guild_id = $1 AND status = 'pending'),
			(SELECT count(*) FROM mod_cases WHERE guild_id = $1),
			(SELECT count(*) FROM tickets WHERE guild_id = $1 AND status = 'open')`, guildID).Scan(
		&c.ScheduledAnnouncements, &c.ActiveEscalations, &c.PendingGate, &c.Cases, &c.OpenTickets,
	)
	return c, err
}

func decodeIDs(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil || ids == nil {
		return []string{}
	}
	return ids
}

func encodeIDs(ids []string) []byte {
	if ids == nil {
		ids = []string{}
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return []byte("[]")
	}
	return raw
}
