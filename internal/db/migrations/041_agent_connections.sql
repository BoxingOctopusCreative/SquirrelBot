-- One row per AI agent a person connected through the MCP server.
-- The sessions row holds that connection's own Discord sign-in. Deleting it ends the connection.
CREATE TABLE agent_connections (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    session_id TEXT NOT NULL UNIQUE REFERENCES sessions(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL,
    client_id_hash TEXT NOT NULL,
    client_name TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    can_write BOOLEAN NOT NULL,
    code_hash TEXT NOT NULL UNIQUE,
    code_challenge TEXT NOT NULL,
    code_used_at TIMESTAMPTZ,
    access_hash TEXT UNIQUE,
    access_expires_at TIMESTAMPTZ,
    refresh_hash TEXT UNIQUE,
    previous_refresh_hash TEXT,
    refreshed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ
);

CREATE INDEX agent_connections_user ON agent_connections (user_id);
CREATE INDEX agent_connections_previous_refresh ON agent_connections (previous_refresh_hash);
