package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
)

// Limits on running timers, so one member or one server cannot fill the scheduler.
const (
	MaxTimersPerMember = 10
	MaxTimersPerGuild  = 500
)

// ErrTooManyTimers means the member or the server already has as many timers as allowed.
var ErrTooManyTimers = errors.New("too many timers")

// CommandTimer is one DM a custom command scheduled for the member who ran it.
type CommandTimer struct {
	ID              int64
	GuildID         string
	CommandName     string
	UserID          string
	Content         string
	Embeds          []script.Embed
	IntervalSeconds int
	Repeating       bool
	NextAt          time.Time
	SentCount       int
}

// CountCommandTimers counts a member's running timers for one command.
func (s *Store) CountCommandTimers(ctx context.Context, guildID, command, userID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*)::int FROM command_timers
		WHERE guild_id = $1 AND command_name = $2 AND user_id = $3`, guildID, command, userID).Scan(&n)
	return n, err
}

// AddCommandTimer saves a timer unless the member or the server is at its limit.
func (s *Store) AddCommandTimer(ctx context.Context, t CommandTimer) error {
	embeds := t.Embeds
	if embeds == nil {
		embeds = []script.Embed{}
	}
	raw, err := json.Marshal(embeds)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO command_timers (guild_id, command_name, user_id, content, embeds, interval_seconds, repeating, next_at)
		SELECT $1, $2, $3, $4, $5::jsonb, $6::int, $7, now() + make_interval(secs => $6::int)
		WHERE (SELECT count(*) FROM command_timers WHERE guild_id = $1 AND user_id = $3) < $8
		  AND (SELECT count(*) FROM command_timers WHERE guild_id = $1) < $9`,
		t.GuildID, t.CommandName, t.UserID, t.Content, raw, t.IntervalSeconds, t.Repeating,
		MaxTimersPerMember, MaxTimersPerGuild)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrTooManyTimers
	}
	return nil
}

// StopCommandTimers removes a member's timers for one command. An empty userID stops
// every member's timers for that command.
func (s *Store) StopCommandTimers(ctx context.Context, guildID, command, userID string) (int, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM command_timers
		WHERE guild_id = $1 AND command_name = $2 AND ($3 = '' OR user_id = $3)`, guildID, command, userID)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// DeleteCommandTimer removes one timer, as when its member can no longer get DMs.
func (s *Store) DeleteCommandTimer(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM command_timers WHERE id = $1`, id)
	return err
}

// ClaimDueCommandTimers takes timers whose time has come. A one-off timer is removed as
// it is claimed, so it is sent at most once. A repeating one moves to its next time; after
// downtime it skips the missed DMs rather than sending them in a burst.
func (s *Store) ClaimDueCommandTimers(ctx context.Context, limit int) ([]CommandTimer, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT id, guild_id, command_name, user_id, content, embeds, interval_seconds, repeating, next_at, sent_count
		FROM command_timers WHERE next_at <= now()
		ORDER BY next_at LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	out := []CommandTimer{}
	for rows.Next() {
		var t CommandTimer
		var raw []byte
		if err := rows.Scan(&t.ID, &t.GuildID, &t.CommandName, &t.UserID, &t.Content, &raw,
			&t.IntervalSeconds, &t.Repeating, &t.NextAt, &t.SentCount); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal(raw, &t.Embeds); err != nil {
			t.Embeds = nil
		}
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, t := range out {
		if t.Repeating {
			_, err = tx.Exec(ctx, `
				UPDATE command_timers SET
					sent_count = sent_count + 1,
					next_at = CASE
						WHEN next_at + make_interval(secs => interval_seconds) > now() THEN next_at + make_interval(secs => interval_seconds)
						ELSE now() + make_interval(secs => interval_seconds)
					END
				WHERE id = $1`, t.ID)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM command_timers WHERE id = $1`, t.ID)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}
