CREATE TABLE mute_configs (
    guild_id TEXT PRIMARY KEY REFERENCES guilds (id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    role_id TEXT NOT NULL DEFAULT ''
);

-- One row per member and place. An empty channel_id is the whole server. A mute that ended
-- keeps its row until Discord is back to how it was. sync_at is when to check Discord next,
-- and is null when nothing is left to do. notify means the end still has to be logged.
CREATE TABLE mutes (
    id BIGSERIAL PRIMARY KEY,
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    user_id TEXT NOT NULL,
    channel_id TEXT NOT NULL DEFAULT '',
    user_name TEXT NOT NULL,
    moderator_id TEXT NOT NULL,
    moderator_name TEXT NOT NULL,
    reason TEXT NOT NULL,
    role_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ends_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    sync_at TIMESTAMPTZ DEFAULT now(),
    attempts INTEGER NOT NULL DEFAULT 0,
    notify BOOLEAN NOT NULL DEFAULT false,
    UNIQUE (guild_id, user_id, channel_id)
);

CREATE INDEX mutes_sync_idx ON mutes (sync_at) WHERE sync_at IS NOT NULL;
CREATE INDEX mutes_ends_idx ON mutes (ends_at) WHERE ended_at IS NULL;

-- What a member's own permissions said in a channel before a mute changed them.
CREATE TABLE mute_overwrites (
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    existed BOOLEAN NOT NULL,
    allow BIGINT NOT NULL,
    deny BIGINT NOT NULL,
    PRIMARY KEY (channel_id, user_id)
);

CREATE INDEX mute_overwrites_guild_idx ON mute_overwrites (guild_id);
