CREATE TABLE message_cache (
    message_id TEXT PRIMARY KEY,
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    author_id TEXT NOT NULL,
    author_bot BOOLEAN NOT NULL DEFAULT false,
    content TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX message_cache_created_at ON message_cache (created_at);
