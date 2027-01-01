package store

import (
	"context"
	"errors"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/jackc/pgx/v5"
)

type MuteConfig struct {
	GuildID string `json:"guildId"`
	Enabled bool   `json:"enabled"`
	RoleID  string `json:"roleId"`
}

// Mute is one member kept quiet in one place. An empty ChannelID is the whole server.
// A mute gets a new ID each time someone sets it again.
type Mute struct {
	ID            int64
	GuildID       string
	UserID        string
	ChannelID     string
	UserName      string
	ModeratorID   string
	ModeratorName string
	Reason        string
	RoleID        string
	CreatedAt     time.Time
	EndsAt        *time.Time
	EndedAt       *time.Time
	SyncAt        *time.Time
	Attempts      int
	Notify        bool
}

// Active reports whether the mute still counts.
func (m Mute) Active(now time.Time) bool {
	return m.EndedAt == nil && (m.EndsAt == nil || m.EndsAt.After(now))
}

const muteColumns = `id, guild_id, user_id, channel_id, user_name, moderator_id, moderator_name,
	reason, role_id, created_at, ends_at, ended_at, sync_at, attempts, notify`

func scanMute(row pgx.CollectableRow) (Mute, error) {
	var m Mute
	err := row.Scan(&m.ID, &m.GuildID, &m.UserID, &m.ChannelID, &m.UserName, &m.ModeratorID, &m.ModeratorName,
		&m.Reason, &m.RoleID, &m.CreatedAt, &m.EndsAt, &m.EndedAt, &m.SyncAt, &m.Attempts, &m.Notify)
	return m, err
}

func (s *Store) mutes(ctx context.Context, sql string, args ...any) ([]Mute, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMute)
}

func (s *Store) GetMuteConfig(ctx context.Context, guildID string) (MuteConfig, error) {
	cfg := MuteConfig{GuildID: guildID}
	err := s.pool.QueryRow(ctx, `
		SELECT enabled, role_id FROM mute_configs WHERE guild_id = $1`, guildID).Scan(&cfg.Enabled, &cfg.RoleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	return cfg, err
}

func (s *Store) SaveMuteConfig(ctx context.Context, cfg MuteConfig) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mute_configs (guild_id, enabled, role_id) VALUES ($1, $2, $3)
		ON CONFLICT (guild_id) DO UPDATE SET enabled = EXCLUDED.enabled, role_id = EXCLUDED.role_id`,
		cfg.GuildID, cfg.Enabled, cfg.RoleID)
	return err
}

// ListMutes returns every mute in a server, with the ended ones Discord still has to forget.
func (s *Store) ListMutes(ctx context.Context, guildID string) ([]Mute, error) {
	return s.mutes(ctx, `SELECT `+muteColumns+` FROM mutes WHERE guild_id = $1 ORDER BY id`, guildID)
}

// UserMutes returns one member's mutes, with the ended ones Discord still has to forget.
func (s *Store) UserMutes(ctx context.Context, guildID, userID string) ([]Mute, error) {
	return s.mutes(ctx, `
		SELECT `+muteColumns+` FROM mutes WHERE guild_id = $1 AND user_id = $2 ORDER BY channel_id`, guildID, userID)
}

// SaveMute records a mute, replacing one for the same member and place.
func (s *Store) SaveMute(ctx context.Context, m Mute) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mutes (guild_id, user_id, channel_id, user_name, moderator_id, moderator_name, reason, role_id, ends_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (guild_id, user_id, channel_id) DO UPDATE SET
			id = EXCLUDED.id, user_name = EXCLUDED.user_name,
			moderator_id = EXCLUDED.moderator_id, moderator_name = EXCLUDED.moderator_name,
			reason = EXCLUDED.reason, role_id = EXCLUDED.role_id, ends_at = EXCLUDED.ends_at,
			created_at = now(), ended_at = NULL, sync_at = now(), attempts = 0, notify = false`,
		m.GuildID, m.UserID, m.ChannelID, m.UserName, m.ModeratorID, m.ModeratorName, m.Reason, m.RoleID, m.EndsAt)
	return err
}

// EndMute ends a mute now. It returns ErrNotFound when there is none to end.
func (s *Store) EndMute(ctx context.Context, guildID, userID, channelID string) (Mute, error) {
	items, err := s.mutes(ctx, `
		UPDATE mutes SET ended_at = now(), sync_at = now(), attempts = 0
		WHERE guild_id = $1 AND user_id = $2 AND channel_id = $3 AND ended_at IS NULL
			AND (ends_at IS NULL OR ends_at > now())
		RETURNING `+muteColumns, guildID, userID, channelID)
	if err != nil {
		return Mute{}, err
	}
	if len(items) == 0 {
		return Mute{}, ErrNotFound
	}
	return items[0], nil
}

// ExpireMutes ends every mute whose time is up.
func (s *Store) ExpireMutes(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mutes SET ended_at = now(), sync_at = now(), attempts = 0, notify = true
		WHERE ended_at IS NULL AND ends_at <= now()`)
	return err
}

// DueMuteGuilds returns the servers with a mute Discord has to be checked against.
func (s *Store) DueMuteGuilds(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT guild_id FROM mutes WHERE sync_at <= now()`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// RecheckMutes queues every mute that still counts, in one server or in all of them.
func (s *Store) RecheckMutes(ctx context.Context, guildID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mutes SET sync_at = now(), attempts = 0
		WHERE ended_at IS NULL AND ($1 = '' OR guild_id = $1)`, guildID)
	return err
}

func (s *Store) RecheckUserMutes(ctx context.Context, guildID, userID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mutes SET sync_at = now(), attempts = 0
		WHERE guild_id = $1 AND user_id = $2 AND ended_at IS NULL`, guildID, userID)
	return err
}

// SettleMute records that Discord matches a mute. One that ended is gone for good.
func (s *Store) SettleMute(ctx context.Context, m Mute) error {
	if m.EndedAt != nil {
		_, err := s.pool.Exec(ctx, `DELETE FROM mutes WHERE id = $1 AND ended_at IS NOT NULL`, m.ID)
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE mutes SET sync_at = NULL, attempts = 0 WHERE id = $1 AND ended_at IS NULL`, m.ID)
	return err
}

// RetryMute checks a mute again later, waiting longer each time and at most an hour.
func (s *Store) RetryMute(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mutes SET attempts = attempts + 1,
			sync_at = now() + LEAST(interval '1 hour', interval '15 seconds' * power(2, LEAST(attempts, 10)))
		WHERE id = $1`, id)
	return err
}

func (s *Store) SetMuteRole(ctx context.Context, id int64, roleID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE mutes SET role_id = $2 WHERE id = $1`, id, roleID)
	return err
}

// ClaimMuteNotice reports whether the caller is the one to log that a mute ended.
func (s *Store) ClaimMuteNotice(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE mutes SET notify = false WHERE id = $1 AND notify`, id)
	return err == nil && tag.RowsAffected() == 1, err
}

// MutePriors returns what members' own rules said before mutes, by channel. An empty
// channelID reads the whole server.
func (s *Store) MutePriors(ctx context.Context, guildID, channelID string) (map[string][]domain.MutePrior, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT channel_id, user_id, existed, allow, deny FROM mute_overwrites
		WHERE guild_id = $1 AND ($2 = '' OR channel_id = $2) ORDER BY user_id`, guildID, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]domain.MutePrior{}
	for rows.Next() {
		var channel string
		var prior domain.MutePrior
		if err := rows.Scan(&channel, &prior.UserID, &prior.Existed, &prior.Allow, &prior.Deny); err != nil {
			return nil, err
		}
		out[channel] = append(out[channel], prior)
	}
	return out, rows.Err()
}

// SaveMutePriors replaces everything saved for one channel.
func (s *Store) SaveMutePriors(ctx context.Context, guildID, channelID string, priors []domain.MutePrior) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM mute_overwrites WHERE channel_id = $1`, channelID); err != nil {
			return err
		}
		for _, prior := range priors {
			if _, err := tx.Exec(ctx, `
				INSERT INTO mute_overwrites (guild_id, channel_id, user_id, existed, allow, deny)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				guildID, channelID, prior.UserID, prior.Existed, prior.Allow, prior.Deny); err != nil {
				return err
			}
		}
		return nil
	})
}

// ForgetMuteChannel drops everything about a channel that is gone.
func (s *Store) ForgetMuteChannel(ctx context.Context, guildID, channelID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM mute_overwrites WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM mutes WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID)
		return err
	})
}
