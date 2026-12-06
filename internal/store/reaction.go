package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ReactionSet is one reaction-role message and the roles it hands out.
type ReactionSet struct {
	ID           int64          `json:"id"`
	GuildID      string         `json:"guildId"`
	ChannelID    string         `json:"channelId"`
	MessageID    string         `json:"messageId"`
	Body         string         `json:"body"`
	Embed        bool           `json:"embed"`
	EmbedTitle   string         `json:"embedTitle"`
	EmbedColor   int            `json:"embedColor"`
	AllowRoleIDs []string       `json:"allowRoleIds"`
	BlockRoleIDs []string       `json:"blockRoleIds"`
	Roles        []ReactionRole `json:"roles"`
}

type ReactionRole struct {
	ID      int64  `json:"id"`
	GuildID string `json:"guildId"`
	SetID   int64  `json:"setId"`
	Emoji   string `json:"emoji"`
	RoleID  string `json:"roleId"`
}

const reactionSetColumns = `id, guild_id, channel_id, message_id, body, embed, embed_title, embed_color, allow_role_ids, block_role_ids`

func scanReactionSet(row pgx.Row) (ReactionSet, error) {
	var set ReactionSet
	var allow, block []byte
	err := row.Scan(&set.ID, &set.GuildID, &set.ChannelID, &set.MessageID, &set.Body, &set.Embed,
		&set.EmbedTitle, &set.EmbedColor, &allow, &block)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReactionSet{}, ErrNotFound
	}
	set.AllowRoleIDs = decodeIDs(allow)
	set.BlockRoleIDs = decodeIDs(block)
	set.Roles = []ReactionRole{}
	return set, err
}

func scanReaction(row pgx.Row) (ReactionRole, error) {
	var item ReactionRole
	err := row.Scan(&item.ID, &item.GuildID, &item.SetID, &item.Emoji, &item.RoleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReactionRole{}, ErrNotFound
	}
	return item, err
}

func (s *Store) ListReactionSets(ctx context.Context, guildID string) ([]ReactionSet, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+reactionSetColumns+`
		FROM reaction_sets WHERE guild_id = $1 ORDER BY id`, guildID)
	if err != nil {
		return nil, err
	}
	out := []ReactionSet{}
	index := map[int64]int{}
	for rows.Next() {
		set, err := scanReactionSet(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		index[set.ID] = len(out)
		out = append(out, set)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	roles, err := s.pool.Query(ctx, `
		SELECT id, guild_id, set_id, emoji, role_id
		FROM reaction_roles WHERE guild_id = $1 ORDER BY id`, guildID)
	if err != nil {
		return nil, err
	}
	defer roles.Close()
	for roles.Next() {
		item, err := scanReaction(roles)
		if err != nil {
			return nil, err
		}
		if i, ok := index[item.SetID]; ok {
			out[i].Roles = append(out[i].Roles, item)
		}
	}
	return out, roles.Err()
}

func (s *Store) GetReactionSet(ctx context.Context, guildID string, id int64) (ReactionSet, error) {
	set, err := scanReactionSet(s.pool.QueryRow(ctx, `SELECT `+reactionSetColumns+`
		FROM reaction_sets WHERE guild_id = $1 AND id = $2`, guildID, id))
	if err != nil {
		return ReactionSet{}, err
	}
	return s.withReactionRoles(ctx, set)
}

// ReactionSetForMessage finds the set posted as messageID.
func (s *Store) ReactionSetForMessage(ctx context.Context, messageID string) (ReactionSet, error) {
	if messageID == "" {
		return ReactionSet{}, ErrNotFound
	}
	set, err := scanReactionSet(s.pool.QueryRow(ctx, `SELECT `+reactionSetColumns+`
		FROM reaction_sets WHERE message_id = $1 ORDER BY id LIMIT 1`, messageID))
	if err != nil {
		return ReactionSet{}, err
	}
	return s.withReactionRoles(ctx, set)
}

func (s *Store) withReactionRoles(ctx context.Context, set ReactionSet) (ReactionSet, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, guild_id, set_id, emoji, role_id
		FROM reaction_roles WHERE set_id = $1 ORDER BY id`, set.ID)
	if err != nil {
		return ReactionSet{}, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanReaction(rows)
		if err != nil {
			return ReactionSet{}, err
		}
		set.Roles = append(set.Roles, item)
	}
	return set, rows.Err()
}

func (s *Store) CountReactionSets(ctx context.Context, guildID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM reaction_sets WHERE guild_id = $1`, guildID).Scan(&n)
	return n, err
}

func (s *Store) CreateReactionSet(ctx context.Context, set ReactionSet) (ReactionSet, error) {
	created, err := scanReactionSet(s.pool.QueryRow(ctx, `
		INSERT INTO reaction_sets (guild_id, channel_id, message_id, body, embed, embed_title, embed_color, allow_role_ids, block_role_ids)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+reactionSetColumns,
		set.GuildID, set.ChannelID, set.MessageID, set.Body, set.Embed, set.EmbedTitle, set.EmbedColor,
		encodeIDs(set.AllowRoleIDs), encodeIDs(set.BlockRoleIDs)))
	return created, err
}

func (s *Store) UpdateReactionSet(ctx context.Context, set ReactionSet) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE reaction_sets SET channel_id = $3, message_id = $4, body = $5, embed = $6,
			embed_title = $7, embed_color = $8, allow_role_ids = $9, block_role_ids = $10
		WHERE guild_id = $1 AND id = $2`,
		set.GuildID, set.ID, set.ChannelID, set.MessageID, set.Body, set.Embed, set.EmbedTitle, set.EmbedColor,
		encodeIDs(set.AllowRoleIDs), encodeIDs(set.BlockRoleIDs))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetReactionSetMessage(ctx context.Context, guildID string, id int64, messageID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE reaction_sets SET message_id = $3 WHERE guild_id = $1 AND id = $2`, guildID, id, messageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteReactionSet(ctx context.Context, guildID string, id int64) (ReactionSet, error) {
	return scanReactionSet(s.pool.QueryRow(ctx, `
		DELETE FROM reaction_sets WHERE guild_id = $1 AND id = $2
		RETURNING `+reactionSetColumns, guildID, id))
}

func (s *Store) AddReactionRole(ctx context.Context, item ReactionRole) (ReactionRole, error) {
	return scanReaction(s.pool.QueryRow(ctx, `
		INSERT INTO reaction_roles (guild_id, set_id, emoji, role_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (set_id, emoji) DO UPDATE SET role_id = EXCLUDED.role_id
		RETURNING id, guild_id, set_id, emoji, role_id`,
		item.GuildID, item.SetID, item.Emoji, item.RoleID))
}

func (s *Store) DeleteReactionRole(ctx context.Context, guildID string, setID, id int64) (ReactionRole, error) {
	return scanReaction(s.pool.QueryRow(ctx, `
		DELETE FROM reaction_roles WHERE guild_id = $1 AND set_id = $2 AND id = $3
		RETURNING id, guild_id, set_id, emoji, role_id`, guildID, setID, id))
}
