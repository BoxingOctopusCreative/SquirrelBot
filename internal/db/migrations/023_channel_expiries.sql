CREATE TABLE channel_expiries (
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    preset TEXT NOT NULL,
    lifetime_seconds INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    next_sweep_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_sweep_at TIMESTAMPTZ,
    removed_total INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (guild_id, channel_id),
    CONSTRAINT channel_expiries_preset CHECK (preset IN ('15m', '1h', '4h', '24h', '7d')),
    CONSTRAINT channel_expiries_lifetime CHECK (lifetime_seconds BETWEEN 900 AND 604800),
    CONSTRAINT channel_expiries_status CHECK (status IN ('active', 'missing')),
    CONSTRAINT channel_expiries_removed CHECK (removed_total >= 0)
);

CREATE INDEX channel_expiries_due ON channel_expiries (next_sweep_at) WHERE status = 'active';
