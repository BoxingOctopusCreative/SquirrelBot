-- A release published after posted_through still has to be posted.
CREATE TABLE release_note_configs (
    guild_id TEXT PRIMARY KEY REFERENCES guilds (id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    channel_id TEXT NOT NULL DEFAULT '',
    role_id TEXT NOT NULL DEFAULT '',
    posted_through TIMESTAMPTZ NOT NULL DEFAULT now()
);
