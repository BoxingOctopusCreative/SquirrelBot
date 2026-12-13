package store

import (
	"context"
	"errors"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrConfessionClosed means a moderator already approved or rejected it.
var ErrConfessionClosed = errors.New("that confession was already reviewed")

// ErrConfessionRoomTaken means another room on the server has that name or confessions channel.
var ErrConfessionRoomTaken = errors.New("another room uses that name or confessions channel")

type ConfessionConfig struct {
	GuildID string `json:"guildId"`
	Enabled bool   `json:"enabled"`
}

// ConfessionRoom is one review channel, confessions channel, and log channel.
type ConfessionRoom struct {
	ID              int64  `json:"id"`
	GuildID         string `json:"guildId"`
	Name            string `json:"name"`
	ReviewChannelID string `json:"reviewChannelId"`
	ChannelID       string `json:"channelId"`
	LogChannelID    string `json:"logChannelId"`
	ButtonMessageID string `json:"-"`
}

type Confession struct {
	ID              int64
	GuildID         string
	RoomID          int64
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
		SELECT guild_id, enabled
		FROM confession_configs WHERE guild_id = $1`, guildID).Scan(&cfg.GuildID, &cfg.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfessionConfig{GuildID: guildID, Enabled: true}, nil
	}
	return cfg, err
}

func (s *Store) SaveConfessionConfig(ctx context.Context, cfg ConfessionConfig) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO confession_configs (guild_id, enabled)
		VALUES ($1, $2)
		ON CONFLICT (guild_id) DO UPDATE SET enabled = EXCLUDED.enabled`,
		cfg.GuildID, cfg.Enabled,
	)
	return err
}

func scanConfessionRoom(row pgx.Row) (ConfessionRoom, error) {
	var room ConfessionRoom
	err := row.Scan(
		&room.ID, &room.GuildID, &room.Name,
		&room.ReviewChannelID, &room.ChannelID, &room.LogChannelID, &room.ButtonMessageID,
	)
	return room, err
}

func (s *Store) ListConfessionRooms(ctx context.Context, guildID string) ([]ConfessionRoom, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id
		FROM confession_rooms
		WHERE guild_id = $1
		ORDER BY id`, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConfessionRoom{}
	for rows.Next() {
		room, err := scanConfessionRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, room)
	}
	return out, rows.Err()
}

func (s *Store) GetConfessionRoom(ctx context.Context, guildID string, id int64) (ConfessionRoom, error) {
	room, err := scanConfessionRoom(s.pool.QueryRow(ctx, `
		SELECT id, guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id
		FROM confession_rooms
		WHERE guild_id = $1 AND id = $2`, guildID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfessionRoom{}, ErrNotFound
	}
	return room, err
}

func (s *Store) ConfessionRoomByName(ctx context.Context, guildID, name string) (ConfessionRoom, bool, error) {
	room, err := scanConfessionRoom(s.pool.QueryRow(ctx, `
		SELECT id, guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id
		FROM confession_rooms
		WHERE guild_id = $1 AND lower(name) = lower($2)`, guildID, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfessionRoom{}, false, nil
	}
	if err != nil {
		return ConfessionRoom{}, false, err
	}
	return room, true, nil
}

func (s *Store) ConfessionRoomByChannel(ctx context.Context, guildID, channelID string) (ConfessionRoom, bool, error) {
	if channelID == "" {
		return ConfessionRoom{}, false, nil
	}
	room, err := scanConfessionRoom(s.pool.QueryRow(ctx, `
		SELECT id, guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id
		FROM confession_rooms
		WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfessionRoom{}, false, nil
	}
	if err != nil {
		return ConfessionRoom{}, false, err
	}
	return room, true, nil
}

func (s *Store) CreateConfessionRoom(ctx context.Context, room ConfessionRoom) (ConfessionRoom, error) {
	created, err := scanConfessionRoom(s.pool.QueryRow(ctx, `
		INSERT INTO confession_rooms (guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id`,
		room.GuildID, room.Name, room.ReviewChannelID, room.ChannelID, room.LogChannelID, room.ButtonMessageID,
	))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ConfessionRoom{}, ErrConfessionRoomTaken
	}
	return created, err
}

func (s *Store) UpdateConfessionRoom(ctx context.Context, room ConfessionRoom) (ConfessionRoom, error) {
	updated, err := scanConfessionRoom(s.pool.QueryRow(ctx, `
		UPDATE confession_rooms SET
			name = $3,
			review_channel_id = $4,
			channel_id = $5,
			log_channel_id = $6,
			button_message_id = $7
		WHERE guild_id = $1 AND id = $2
		RETURNING id, guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id`,
		room.GuildID, room.ID, room.Name, room.ReviewChannelID, room.ChannelID, room.LogChannelID, room.ButtonMessageID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfessionRoom{}, ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ConfessionRoom{}, ErrConfessionRoomTaken
	}
	return updated, err
}

func (s *Store) DeleteConfessionRoom(ctx context.Context, guildID string, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM confession_rooms WHERE guild_id = $1 AND id = $2`, guildID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetConfessionRoomButtonMessage(ctx context.Context, guildID string, roomID int64, messageID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE confession_rooms SET button_message_id = $3
		WHERE guild_id = $1 AND id = $2`, guildID, roomID, messageID)
	return err
}

func (s *Store) ListActiveConfessionRooms(ctx context.Context) ([]ConfessionRoom, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.guild_id, r.name, r.review_channel_id, r.channel_id, r.log_channel_id, r.button_message_id
		FROM confession_rooms r
		LEFT JOIN confession_configs c ON c.guild_id = r.guild_id
		WHERE COALESCE(c.enabled, true) AND r.channel_id <> ''
		ORDER BY r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfessionRoom
	for rows.Next() {
		room, err := scanConfessionRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, room)
	}
	return out, rows.Err()
}

func (s *Store) ConfessionByPublicMessage(ctx context.Context, guildID, messageID string) (Confession, bool, error) {
	if messageID == "" {
		return Confession{}, false, nil
	}
	item, err := scanConfession(s.pool.QueryRow(ctx, `
		SELECT id, guild_id, COALESCE(room_id, 0), author_id, author_name, body, status,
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
		&item.ID, &item.GuildID, &item.RoomID, &item.AuthorID, &item.AuthorName, &item.Body, &item.Status,
		&item.ReviewChannelID, &item.ReviewMessageID, &item.PublicChannelID, &item.PublicMessageID,
		&item.ReviewerID, &item.ReviewerName,
	)
	return item, err
}

func (s *Store) CreateConfession(ctx context.Context, item Confession) (Confession, error) {
	return scanConfession(s.pool.QueryRow(ctx, `
		INSERT INTO confessions (guild_id, room_id, author_id, author_name, body, status)
		VALUES ($1, NULLIF($2, 0), $3, $4, $5, 'pending')
		RETURNING id, guild_id, COALESCE(room_id, 0), author_id, author_name, body, status,
		          review_channel_id, review_message_id, public_channel_id, public_message_id,
		          reviewer_id, reviewer_name`,
		item.GuildID, item.RoomID, item.AuthorID, item.AuthorName, item.Body,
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
		SELECT id, guild_id, COALESCE(room_id, 0), author_id, author_name, body, status,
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
		RETURNING id, guild_id, COALESCE(room_id, 0), author_id, author_name, body, status,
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
