package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// AgentConnection is one AI agent a person let act for them through the MCP server.
// Codes and tokens are stored as hashes only.
type AgentConnection struct {
	ID         int64      `json:"id"`
	SessionID  string     `json:"-"`
	UserID     string     `json:"-"`
	ClientName string     `json:"clientName"`
	CanWrite   bool       `json:"canWrite"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// NewAgentConnection is a connection whose sign-in code has not been traded for tokens yet.
type NewAgentConnection struct {
	Session       Session
	ClientIDHash  string
	ClientName    string
	RedirectURI   string
	CanWrite      bool
	CodeHash      string
	CodeChallenge string
}

// AgentCode is what the token request has to match.
type AgentCode struct {
	ID            int64
	ClientIDHash  string
	RedirectURI   string
	CodeChallenge string
	CanWrite      bool
}

// AgentTokens are the hashes of a new token pair.
type AgentTokens struct {
	AccessHash      string
	AccessExpiresAt time.Time
	RefreshHash     string
	// SessionExpiresAt ends the connection when it is not refreshed again before then.
	SessionExpiresAt time.Time
}

// CreateAgentConnection saves the connection and its Discord sign-in. The session's
// ExpiresAt should be the code's, so a code nobody trades in cleans up after itself.
func (s *Store) CreateAgentConnection(ctx context.Context, in NewAgentConnection) error {
	if err := s.SaveSession(ctx, in.Session); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO agent_connections (
			session_id, user_id, client_id_hash, client_name, redirect_uri, can_write, code_hash, code_challenge
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		in.Session.ID, in.Session.UserID, in.ClientIDHash, in.ClientName, in.RedirectURI, in.CanWrite,
		in.CodeHash, in.CodeChallenge)
	return err
}

// UseAgentCode spends a sign-in code. A code that comes back a second time may have been
// stolen, so that ends the connection it made.
func (s *Store) UseAgentCode(ctx context.Context, codeHash string) (AgentCode, error) {
	var code AgentCode
	err := s.pool.QueryRow(ctx, `
		UPDATE agent_connections a SET code_used_at = now()
		FROM sessions s
		WHERE a.code_hash = $1 AND a.code_used_at IS NULL AND s.id = a.session_id AND s.expires_at > now()
		RETURNING a.id, a.client_id_hash, a.redirect_uri, a.code_challenge, a.can_write`, codeHash).Scan(
		&code.ID, &code.ClientIDHash, &code.RedirectURI, &code.CodeChallenge, &code.CanWrite)
	if !errors.Is(err, pgx.ErrNoRows) {
		return code, err
	}
	if _, err := s.pool.Exec(ctx, `
		DELETE FROM sessions WHERE id IN (
			SELECT session_id FROM agent_connections WHERE code_hash = $1 AND code_used_at IS NOT NULL
		)`, codeHash); err != nil {
		return AgentCode{}, err
	}
	return AgentCode{}, ErrNotFound
}

// SetAgentTokens gives a connection its first tokens.
func (s *Store) SetAgentTokens(ctx context.Context, id int64, tokens AgentTokens) error {
	tag, err := s.pool.Exec(ctx, `
		WITH a AS (
			UPDATE agent_connections
			SET access_hash = $2, access_expires_at = $3, refresh_hash = $4, refreshed_at = now()
			WHERE id = $1 RETURNING session_id
		)
		UPDATE sessions SET expires_at = $5 FROM a WHERE sessions.id = a.session_id`,
		id, tokens.AccessHash, tokens.AccessExpiresAt, tokens.RefreshHash, tokens.SessionExpiresAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RotateAgentTokens trades a refresh token for a new pair and reports whether the
// connection can make changes. The token before the current one works for grace, in case
// the last answer never arrived. After that, seeing it again ends the connection.
func (s *Store) RotateAgentTokens(ctx context.Context, refreshHash, clientIDHash string, grace time.Duration, tokens AgentTokens) (bool, error) {
	var canWrite bool
	err := s.pool.QueryRow(ctx, `
		WITH a AS (
			UPDATE agent_connections c
			SET access_hash = $4, access_expires_at = $5, refresh_hash = $6,
				previous_refresh_hash = $1,
				refreshed_at = CASE WHEN c.refresh_hash = $1 THEN now() ELSE c.refreshed_at END
			FROM sessions s
			WHERE s.id = c.session_id AND s.expires_at > now() AND c.client_id_hash = $2
				AND (c.refresh_hash = $1
					OR (c.previous_refresh_hash = $1 AND c.refreshed_at > now() - make_interval(secs => $3)))
			RETURNING c.session_id, c.can_write
		)
		UPDATE sessions SET expires_at = $7 FROM a WHERE sessions.id = a.session_id
		RETURNING a.can_write`,
		refreshHash, clientIDHash, grace.Seconds(), tokens.AccessHash, tokens.AccessExpiresAt,
		tokens.RefreshHash, tokens.SessionExpiresAt).Scan(&canWrite)
	if !errors.Is(err, pgx.ErrNoRows) {
		return canWrite, err
	}
	if _, err := s.pool.Exec(ctx, `
		DELETE FROM sessions WHERE id IN (
			SELECT session_id FROM agent_connections
			WHERE previous_refresh_hash = $1 AND client_id_hash = $2
		)`, refreshHash, clientIDHash); err != nil {
		return false, err
	}
	return false, ErrNotFound
}

// AgentByAccessToken finds the connection an access token belongs to and when the token ends.
func (s *Store) AgentByAccessToken(ctx context.Context, accessHash string) (AgentConnection, time.Time, error) {
	var agent AgentConnection
	var expires time.Time
	err := s.pool.QueryRow(ctx, `
		UPDATE agent_connections SET last_used_at = now()
		WHERE access_hash = $1 AND access_expires_at > now()
		RETURNING id, session_id, user_id, client_name, can_write, created_at, last_used_at, access_expires_at`, accessHash).Scan(
		&agent.ID, &agent.SessionID, &agent.UserID, &agent.ClientName, &agent.CanWrite,
		&agent.CreatedAt, &agent.LastUsedAt, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return AgentConnection{}, time.Time{}, ErrNotFound
	}
	return agent, expires, err
}

// ListAgentConnections lists the agents a person has connected, newest first.
func (s *Store) ListAgentConnections(ctx context.Context, userID string) ([]AgentConnection, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.session_id, a.user_id, a.client_name, a.can_write, a.created_at, a.last_used_at
		FROM agent_connections a JOIN sessions s ON s.id = a.session_id
		WHERE a.user_id = $1 AND a.access_hash IS NOT NULL AND s.expires_at > now()
		ORDER BY a.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentConnection{}
	for rows.Next() {
		var agent AgentConnection
		if err := rows.Scan(&agent.ID, &agent.SessionID, &agent.UserID, &agent.ClientName, &agent.CanWrite,
			&agent.CreatedAt, &agent.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, agent)
	}
	return out, rows.Err()
}

// DeleteAgentConnection disconnects one of a person's agents and forgets its Discord sign-in.
func (s *Store) DeleteAgentConnection(ctx context.Context, userID string, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM sessions WHERE id IN (
			SELECT session_id FROM agent_connections WHERE id = $1 AND user_id = $2
		)`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeAgentToken ends the connection that owns an access or refresh token.
func (s *Store) RevokeAgentToken(ctx context.Context, tokenHash, clientIDHash string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM sessions WHERE id IN (
			SELECT session_id FROM agent_connections
			WHERE client_id_hash = $2 AND (access_hash = $1 OR refresh_hash = $1)
		)`, tokenHash, clientIDHash)
	return err
}
