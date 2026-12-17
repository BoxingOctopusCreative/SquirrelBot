package store

import (
	"context"
	"errors"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const ticketColumns = `id, guild_id, number, opener_id, opener_name, subject, body, status,
	channel_id, control_message_id, claimer_id, claimer_name, closed_by_id, closed_by_name,
	close_reason, transcript, created_at, closed_at, ticket_channel_id, channel_name, channel_purpose`

var (
	// ErrTicketChannelUnknown means a saved lane id is not on this server.
	ErrTicketChannelUnknown = errors.New("That ticket channel is not on this server.")
	// ErrTicketChannelNames means two lanes share a name.
	ErrTicketChannelNames = errors.New("Ticket channel names have to be different.")
	// ErrTicketChannelBusy means a lane still has an open ticket.
	ErrTicketChannelBusy = errors.New("Close the open tickets on this channel before removing it.")
	// ErrTicketAlreadyOpen means this member already has an open ticket on the lane.
	ErrTicketAlreadyOpen = errors.New("open ticket exists")
)

// TicketConfig is how one server runs support tickets.
type TicketConfig struct {
	GuildID        string          `json:"guildId"`
	Enabled        bool            `json:"enabled"`
	PanelChannelID string          `json:"panelChannelId"`
	PanelMessageID string          `json:"-"`
	PanelTitle     string          `json:"panelTitle"`
	PanelBody      string          `json:"panelBody"`
	Channels       []TicketChannel `json:"channels"`
}

// TicketChannel is one named way to ask for help.
type TicketChannel struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Purpose       string `json:"purpose"`
	Enabled       bool   `json:"enabled"`
	CategoryID    string `json:"categoryId"`
	SupportRoleID string `json:"supportRoleId"`
	LogChannelID  string `json:"logChannelId"`
}

// Ticket is one support request.
type Ticket struct {
	ID               int64      `json:"id"`
	GuildID          string     `json:"-"`
	Number           int        `json:"number"`
	OpenerID         string     `json:"openerId"`
	OpenerName       string     `json:"openerName"`
	Subject          string     `json:"subject"`
	Body             string     `json:"body"`
	Status           string     `json:"status"`
	ChannelID        string     `json:"channelId"`
	ControlMessageID string     `json:"-"`
	ClaimerID        string     `json:"claimerId"`
	ClaimerName      string     `json:"claimerName"`
	ClosedByID       string     `json:"closedById"`
	ClosedByName     string     `json:"closedByName"`
	CloseReason      string     `json:"closeReason"`
	Transcript       string     `json:"transcript"`
	CreatedAt        time.Time  `json:"createdAt"`
	ClosedAt         *time.Time `json:"closedAt,omitempty"`
	TicketChannelID  int64      `json:"-"`
	ChannelName      string     `json:"channelName"`
	ChannelPurpose   string     `json:"channelPurpose"`
}

func (s *Store) GetTicketConfig(ctx context.Context, guildID string) (TicketConfig, error) {
	cfg := TicketConfig{
		GuildID: guildID, Enabled: true, PanelTitle: domain.DefaultTicketTitle, PanelBody: domain.DefaultTicketBody,
		Channels: []TicketChannel{},
	}
	err := s.pool.QueryRow(ctx, `
		SELECT guild_id, enabled, panel_channel_id, panel_message_id, panel_title, panel_body
		FROM ticket_configs WHERE guild_id = $1`, guildID).Scan(
		&cfg.GuildID, &cfg.Enabled, &cfg.PanelChannelID, &cfg.PanelMessageID, &cfg.PanelTitle, &cfg.PanelBody,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return TicketConfig{}, err
	}
	if cfg.PanelTitle == "" {
		cfg.PanelTitle = domain.DefaultTicketTitle
	}
	if cfg.PanelBody == "" {
		cfg.PanelBody = domain.DefaultTicketBody
	}
	channels, err := s.ticketChannels(ctx, guildID)
	if err != nil {
		return TicketConfig{}, err
	}
	cfg.Channels = channels
	return cfg, nil
}

func (s *Store) ticketChannels(ctx context.Context, guildID string) ([]TicketChannel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, purpose, enabled, category_id, support_role_id, log_channel_id
		FROM ticket_channels WHERE guild_id = $1 ORDER BY position, id`, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []TicketChannel{}
	for rows.Next() {
		var item TicketChannel
		if err := rows.Scan(&item.ID, &item.Name, &item.Purpose, &item.Enabled, &item.CategoryID, &item.SupportRoleID, &item.LogChannelID); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SaveTicketConfig(ctx context.Context, cfg TicketConfig) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO ticket_configs (
			guild_id, enabled, panel_channel_id, panel_message_id, panel_title, panel_body
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (guild_id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			panel_channel_id = EXCLUDED.panel_channel_id,
			panel_message_id = EXCLUDED.panel_message_id,
			panel_title = EXCLUDED.panel_title,
			panel_body = EXCLUDED.panel_body`,
		cfg.GuildID, cfg.Enabled, cfg.PanelChannelID, cfg.PanelMessageID, cfg.PanelTitle, cfg.PanelBody,
	); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM ticket_channels WHERE guild_id = $1`, cfg.GuildID)
	if err != nil {
		return err
	}
	existing := map[int64]struct{}{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		existing[id] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	kept := map[int64]struct{}{}
	for _, lane := range cfg.Channels {
		if lane.ID == 0 {
			continue
		}
		if _, ok := existing[lane.ID]; !ok {
			return ErrTicketChannelUnknown
		}
		kept[lane.ID] = struct{}{}
	}
	for id := range existing {
		if _, ok := kept[id]; ok {
			continue
		}
		var open int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM tickets WHERE guild_id = $1 AND ticket_channel_id = $2 AND status = 'open'`,
			cfg.GuildID, id).Scan(&open); err != nil {
			return err
		}
		if open > 0 {
			return ErrTicketChannelBusy
		}
		if _, err := tx.Exec(ctx, `
			UPDATE tickets SET ticket_channel_id = NULL WHERE guild_id = $1 AND ticket_channel_id = $2`, cfg.GuildID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM ticket_channels WHERE id = $1 AND guild_id = $2`, id, cfg.GuildID); err != nil {
			return err
		}
	}
	for position, lane := range cfg.Channels {
		if lane.ID == 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO ticket_channels (
					guild_id, position, name, purpose, enabled, category_id, support_role_id, log_channel_id
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				cfg.GuildID, position, lane.Name, lane.Purpose, lane.Enabled, lane.CategoryID, lane.SupportRoleID, lane.LogChannelID,
			); err != nil {
				if ticketConstraint(err) == "ticket_channels_guild_name" {
					return ErrTicketChannelNames
				}
				return err
			}
			continue
		}
		tag, err := tx.Exec(ctx, `
			UPDATE ticket_channels
			SET position = $3, name = $4, purpose = $5, enabled = $6, category_id = $7, support_role_id = $8, log_channel_id = $9
			WHERE id = $1 AND guild_id = $2`,
			lane.ID, cfg.GuildID, position, lane.Name, lane.Purpose, lane.Enabled, lane.CategoryID, lane.SupportRoleID, lane.LogChannelID,
		)
		if err != nil {
			if ticketConstraint(err) == "ticket_channels_guild_name" {
				return ErrTicketChannelNames
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrTicketChannelUnknown
		}
	}
	if err := tx.Commit(ctx); err != nil {
		if ticketConstraint(err) == "ticket_channels_guild_name" {
			return ErrTicketChannelNames
		}
		return err
	}
	return nil
}

func (s *Store) SaveTicketPanelMessage(ctx context.Context, guildID, messageID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE ticket_configs SET panel_message_id = $2 WHERE guild_id = $1`, guildID, messageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SaveTicketPanelLocation records the channel and message where the Open a ticket button lives.
func (s *Store) SaveTicketPanelLocation(ctx context.Context, guildID, channelID, messageID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE ticket_configs
		SET panel_channel_id = $2, panel_message_id = $3
		WHERE guild_id = $1`, guildID, channelID, messageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanTicket(row pgx.Row) (Ticket, error) {
	var item Ticket
	var laneID *int64
	err := row.Scan(
		&item.ID, &item.GuildID, &item.Number, &item.OpenerID, &item.OpenerName, &item.Subject, &item.Body, &item.Status,
		&item.ChannelID, &item.ControlMessageID, &item.ClaimerID, &item.ClaimerName, &item.ClosedByID, &item.ClosedByName,
		&item.CloseReason, &item.Transcript, &item.CreatedAt, &item.ClosedAt, &laneID, &item.ChannelName, &item.ChannelPurpose,
	)
	if laneID != nil {
		item.TicketChannelID = *laneID
	}
	return item, err
}

func (s *Store) CreateTicket(ctx context.Context, item Ticket) (Ticket, error) {
	var last error
	for range 3 {
		created, err := s.insertTicket(ctx, item)
		if err == nil {
			return created, nil
		}
		if errors.Is(err, ErrTicketAlreadyOpen) || !isUniqueViolation(err) {
			return Ticket{}, err
		}
		last = err
	}
	if last == nil {
		last = errors.New("could not number that ticket")
	}
	return Ticket{}, last
}

func (s *Store) insertTicket(ctx context.Context, item Ticket) (Ticket, error) {
	var laneID any
	if item.TicketChannelID > 0 {
		laneID = item.TicketChannelID
	}
	item, err := scanTicket(s.pool.QueryRow(ctx, `
		INSERT INTO tickets (
			guild_id, number, opener_id, opener_name, subject, body, ticket_channel_id, channel_name, channel_purpose
		)
		VALUES (
			$1,
			(SELECT COALESCE(MAX(number), 0) + 1 FROM tickets WHERE guild_id = $1),
			$2, $3, $4, $5, $6, $7, $8
		)
		RETURNING `+ticketColumns,
		item.GuildID, item.OpenerID, item.OpenerName, item.Subject, item.Body, laneID, item.ChannelName, item.ChannelPurpose,
	))
	if ticketConstraint(err) == "tickets_one_open_per_channel" {
		return Ticket{}, ErrTicketAlreadyOpen
	}
	return item, err
}

func (s *Store) AttachTicketChannel(ctx context.Context, guildID string, id int64, channelID, messageID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET channel_id = $3, control_message_id = $4
		WHERE id = $1 AND guild_id = $2`, id, guildID, channelID, messageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetTicketControl(ctx context.Context, guildID string, id int64, messageID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE tickets SET control_message_id = $3 WHERE id = $1 AND guild_id = $2`, id, guildID, messageID)
	return err
}

// DeleteUnopenedTicket removes a row that never got a channel.
func (s *Store) DeleteUnopenedTicket(ctx context.Context, guildID string, id int64) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM tickets WHERE id = $1 AND guild_id = $2 AND channel_id = ''`, id, guildID)
	return err
}

// TicketByChannel returns the live ticket whose private channel is channelID.
func (s *Store) TicketByChannel(ctx context.Context, guildID, channelID string) (Ticket, error) {
	if channelID == "" {
		return Ticket{}, ErrNotFound
	}
	item, err := scanTicket(s.pool.QueryRow(ctx, `
		SELECT `+ticketColumns+`
		FROM tickets
		WHERE guild_id = $1 AND channel_id = $2 AND status <> 'deleted'
		ORDER BY id DESC
		LIMIT 1`, guildID, channelID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Ticket{}, ErrNotFound
	}
	return item, err
}

func (s *Store) GetTicket(ctx context.Context, guildID string, id int64) (Ticket, error) {
	item, err := scanTicket(s.pool.QueryRow(ctx, `
		SELECT `+ticketColumns+` FROM tickets WHERE id = $1 AND guild_id = $2`, id, guildID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Ticket{}, ErrNotFound
	}
	return item, err
}

func (s *Store) OpenTicketForLane(ctx context.Context, guildID, openerID string, laneID int64) (Ticket, error) {
	item, err := scanTicket(s.pool.QueryRow(ctx, `
		SELECT `+ticketColumns+`
		FROM tickets
		WHERE guild_id = $1 AND opener_id = $2 AND ticket_channel_id = $3 AND status = 'open'
		ORDER BY number DESC
		LIMIT 1`, guildID, openerID, laneID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Ticket{}, ErrNotFound
	}
	return item, err
}

func (s *Store) RetireMissingTicket(ctx context.Context, guildID string, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE tickets
		SET status = 'deleted', close_reason = 'The channel was already gone.', closed_at = COALESCE(closed_at, now())
		WHERE id = $1 AND guild_id = $2 AND status = 'open'`, id, guildID)
	return err
}

func (s *Store) ClaimTicket(ctx context.Context, guildID string, id int64, userID, name string) (Ticket, bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET claimer_id = $3, claimer_name = $4
		WHERE id = $1 AND guild_id = $2 AND status = 'open' AND claimer_id = ''`,
		id, guildID, userID, name)
	if err != nil {
		return Ticket{}, false, err
	}
	item, err := s.GetTicket(ctx, guildID, id)
	if err != nil {
		return Ticket{}, false, err
	}
	return item, tag.RowsAffected() > 0, nil
}

func (s *Store) ReleaseTicket(ctx context.Context, guildID string, id int64) (Ticket, bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET claimer_id = '', claimer_name = ''
		WHERE id = $1 AND guild_id = $2 AND status = 'open' AND claimer_id <> ''`, id, guildID)
	if err != nil {
		return Ticket{}, false, err
	}
	item, err := s.GetTicket(ctx, guildID, id)
	if err != nil {
		return Ticket{}, false, err
	}
	return item, tag.RowsAffected() > 0, nil
}

func (s *Store) CloseTicket(ctx context.Context, guildID string, id int64, byID, byName, reason, transcript string) (Ticket, bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET
			status = 'closed',
			closed_by_id = $3,
			closed_by_name = $4,
			close_reason = $5,
			transcript = $6,
			closed_at = now()
		WHERE id = $1 AND guild_id = $2 AND status = 'open'`,
		id, guildID, byID, byName, reason, transcript)
	if err != nil {
		return Ticket{}, false, err
	}
	item, err := s.GetTicket(ctx, guildID, id)
	if err != nil {
		return Ticket{}, false, err
	}
	return item, tag.RowsAffected() > 0, nil
}

func (s *Store) ReopenTicket(ctx context.Context, guildID string, id int64) (Ticket, bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET
			status = 'open',
			closed_by_id = '',
			closed_by_name = '',
			close_reason = '',
			transcript = '',
			closed_at = NULL
		WHERE id = $1 AND guild_id = $2 AND status = 'closed'`, id, guildID)
	if err != nil {
		return Ticket{}, false, err
	}
	item, err := s.GetTicket(ctx, guildID, id)
	if err != nil {
		return Ticket{}, false, err
	}
	return item, tag.RowsAffected() > 0, nil
}

func (s *Store) MarkTicketDeleted(ctx context.Context, guildID string, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET status = 'deleted'
		WHERE id = $1 AND guild_id = $2 AND status = 'closed'`, id, guildID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) UnmarkTicketDeleted(ctx context.Context, guildID string, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tickets SET status = 'closed'
		WHERE id = $1 AND guild_id = $2 AND status = 'deleted'`, id, guildID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ListTickets(ctx context.Context, guildID string) (open []Ticket, closed []Ticket, err error) {
	open = []Ticket{}
	closed = []Ticket{}
	open, err = s.queryTickets(ctx, `
		SELECT `+ticketColumns+`
		FROM tickets WHERE guild_id = $1 AND status = 'open'
		ORDER BY number`, guildID)
	if err != nil {
		return nil, nil, err
	}
	closed, err = s.queryTickets(ctx, `
		SELECT `+ticketColumns+`
		FROM tickets WHERE guild_id = $1 AND status <> 'open'
		ORDER BY closed_at DESC NULLS LAST, number DESC
		LIMIT 40`, guildID)
	if err != nil {
		return nil, nil, err
	}
	return open, closed, nil
}

func (s *Store) queryTickets(ctx context.Context, query, guildID string) ([]Ticket, error) {
	rows, err := s.pool.Query(ctx, query, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Ticket{}
	for rows.Next() {
		item, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func ticketConstraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName
	}
	return ""
}
