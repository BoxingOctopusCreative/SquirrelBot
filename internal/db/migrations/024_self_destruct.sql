CREATE TABLE self_destruct_channels (
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    preset TEXT NOT NULL,
    lifetime_seconds INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    backlog_before TEXT NOT NULL DEFAULT '',
    backlog_at TIMESTAMPTZ,
    removed_total INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, channel_id),
    CONSTRAINT self_destruct_channels_preset CHECK (preset IN ('15m', '1h', '4h', '24h', '7d')),
    CONSTRAINT self_destruct_channels_lifetime CHECK (lifetime_seconds BETWEEN 900 AND 604800),
    CONSTRAINT self_destruct_channels_status CHECK (status IN ('active', 'missing')),
    CONSTRAINT self_destruct_channels_removed CHECK (removed_total >= 0)
);

CREATE INDEX self_destruct_channels_backlog ON self_destruct_channels (backlog_at) WHERE status = 'active';

CREATE TABLE self_destruct_posts (
    guild_id TEXT NOT NULL,
    channel_id TEXT NOT NULL,
    message_id TEXT NOT NULL,
    delete_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (channel_id, message_id),
    FOREIGN KEY (guild_id, channel_id) REFERENCES self_destruct_channels (guild_id, channel_id) ON DELETE CASCADE
);

CREATE INDEX self_destruct_posts_due ON self_destruct_posts (delete_at);
