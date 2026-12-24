ALTER TABLE guilds
    ADD COLUMN thread_cleanup_enabled BOOLEAN NOT NULL DEFAULT true;

CREATE TABLE thread_cleanups (
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    action TEXT NOT NULL,
    idle_seconds INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    next_sweep_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_sweep_at TIMESTAMPTZ,
    handled_total INTEGER NOT NULL DEFAULT 0,
    -- Where a scan of already archived threads stopped, so a long list is read a few pages at a time.
    scan_private BOOLEAN NOT NULL DEFAULT false,
    scan_before TIMESTAMPTZ,
    error TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, channel_id),
    CONSTRAINT thread_cleanups_action CHECK (action IN ('archive', 'close', 'delete')),
    CONSTRAINT thread_cleanups_idle CHECK (idle_seconds BETWEEN 3600 AND 31536000),
    CONSTRAINT thread_cleanups_status CHECK (status IN ('active', 'missing')),
    CONSTRAINT thread_cleanups_handled CHECK (handled_total >= 0)
);

CREATE INDEX thread_cleanups_due ON thread_cleanups (next_sweep_at) WHERE status = 'active';
