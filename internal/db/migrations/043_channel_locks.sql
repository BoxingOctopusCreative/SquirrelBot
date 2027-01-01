CREATE TABLE channel_lock_configs (
    guild_id TEXT PRIMARY KEY REFERENCES guilds (id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    allowed_role_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    archive_category_id TEXT NOT NULL DEFAULT ''
);

-- overwrites and parent_id are the channel as it was before SquirrelBot changed it.
CREATE TABLE channel_locks (
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    locked BOOLEAN NOT NULL,
    archived BOOLEAN NOT NULL,
    parent_id TEXT NOT NULL,
    overwrites JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, channel_id)
);
