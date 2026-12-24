package store

import (
	"context"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
)

type ThreadCleanup struct {
	GuildID      string
	ChannelID    string
	Action       string
	IdleSeconds  int
	Status       string
	NextSweepAt  time.Time
	LastSweepAt  *time.Time
	HandledTotal int
	ScanPrivate  bool
	ScanBefore   *time.Time
	Error        string
}

// ThreadSweep is the outcome of one pass over a channel's threads.
type ThreadSweep struct {
	Handled     int
	More        bool
	ScanPrivate bool
	ScanBefore  *time.Time
	Error       string
}

const threadCleanupSelect = `guild_id, channel_id, action, idle_seconds, status, next_sweep_at, last_sweep_at, handled_total,
	scan_private, scan_before, error`

func scanThreadCleanup(row scanner) (ThreadCleanup, error) {
	var item ThreadCleanup
	err := row.Scan(&item.GuildID, &item.ChannelID, &item.Action, &item.IdleSeconds, &item.Status, &item.NextSweepAt,
		&item.LastSweepAt, &item.HandledTotal, &item.ScanPrivate, &item.ScanBefore, &item.Error)
	return item, err
}

func (s *Store) queryThreadCleanups(ctx context.Context, query string, args ...any) ([]ThreadCleanup, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ThreadCleanup{}
	for rows.Next() {
		item, err := scanThreadCleanup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListThreadCleanups(ctx context.Context, guildID string) ([]ThreadCleanup, error) {
	return s.queryThreadCleanups(ctx, `SELECT `+threadCleanupSelect+` FROM thread_cleanups WHERE guild_id = $1 ORDER BY channel_id`, guildID)
}

// SaveThreadCleanup sets a channel's rule and starts its count over.
// A delete rule waits domain.ThreadDeleteGrace before its first sweep.
func (s *Store) SaveThreadCleanup(ctx context.Context, guildID, channelID, action string, idle time.Duration) (ThreadCleanup, error) {
	first := time.Now()
	if action == domain.ThreadDelete {
		first = first.Add(domain.ThreadDeleteGrace)
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO thread_cleanups (guild_id, channel_id, action, idle_seconds, next_sweep_at)
		VALUES ($1, $2, $3, $4::int, $5)
		ON CONFLICT (guild_id, channel_id) DO UPDATE SET
			action = EXCLUDED.action,
			idle_seconds = EXCLUDED.idle_seconds,
			status = 'active',
			next_sweep_at = EXCLUDED.next_sweep_at,
			last_sweep_at = NULL,
			handled_total = 0,
			scan_private = false,
			scan_before = NULL,
			error = '',
			updated_at = now()
		RETURNING `+threadCleanupSelect,
		guildID, channelID, action, int(idle/time.Second), first)
	return scanThreadCleanup(row)
}

func (s *Store) DeleteThreadCleanup(ctx context.Context, guildID, channelID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM thread_cleanups WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetThreadCleanupEnabled(ctx context.Context, guildID string, on bool) error {
	return s.setGuildBool(ctx, `UPDATE guilds SET thread_cleanup_enabled = $2, updated_at = now() WHERE id = $1`, guildID, on)
}

// ClaimDueThreadCleanups pushes each claimed channel's next sweep out before the bot
// touches Discord, so a slow sweep is not claimed twice.
func (s *Store) ClaimDueThreadCleanups(ctx context.Context, limit int) ([]ThreadCleanup, error) {
	return s.queryThreadCleanups(ctx, `
		UPDATE thread_cleanups SET next_sweep_at = now() + interval '10 minutes'
		WHERE (guild_id, channel_id) IN (
			SELECT thread_cleanups.guild_id, thread_cleanups.channel_id
			FROM thread_cleanups
			JOIN guilds ON guilds.id = thread_cleanups.guild_id
			WHERE thread_cleanups.status = 'active'
				AND thread_cleanups.next_sweep_at <= now()
				AND guilds.thread_cleanup_enabled
			ORDER BY thread_cleanups.next_sweep_at, thread_cleanups.channel_id
			FOR UPDATE OF thread_cleanups SKIP LOCKED
			LIMIT $1
		)
		RETURNING `+threadCleanupSelect, limit)
}

// ThreadCleanupStands reports whether a claimed rule is still saved, unchanged, and turned on.
// A sweep asks before each thread, so removing or pausing a rule stops it part way.
func (s *Store) ThreadCleanupStands(ctx context.Context, item ThreadCleanup) (bool, error) {
	var stands bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM thread_cleanups
			JOIN guilds ON guilds.id = thread_cleanups.guild_id
			WHERE thread_cleanups.guild_id = $1 AND thread_cleanups.channel_id = $2
				AND thread_cleanups.action = $3 AND thread_cleanups.idle_seconds = $4
				AND thread_cleanups.status = 'active' AND guilds.thread_cleanup_enabled
		)`, item.GuildID, item.ChannelID, item.Action, item.IdleSeconds).Scan(&stands)
	return stands, err
}

// FinishThreadSweep records a sweep, unless the rule changed while it ran. Unfinished work
// goes on in a minute. A failed sweep waits 15 minutes before the next try.
func (s *Store) FinishThreadSweep(ctx context.Context, item ThreadCleanup, sweep ThreadSweep) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE thread_cleanups SET
			last_sweep_at = now(),
			handled_total = handled_total + $5,
			error = $6,
			scan_private = $7,
			scan_before = $8,
			next_sweep_at = CASE
				WHEN $6 <> '' THEN now() + interval '15 minutes'
				WHEN $9 THEN now() + interval '1 minute'
				ELSE next_sweep_at END,
			updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2 AND action = $3 AND idle_seconds = $4 AND status = 'active'`,
		item.GuildID, item.ChannelID, item.Action, item.IdleSeconds,
		sweep.Handled, sweep.Error, sweep.ScanPrivate, sweep.ScanBefore, sweep.More)
	return err
}

func (s *Store) MissThreadCleanup(ctx context.Context, guildID, channelID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE thread_cleanups SET status = 'missing', error = 'That channel is gone.', last_sweep_at = now(), updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2 AND status = 'active'`,
		guildID, channelID)
	return err
}
