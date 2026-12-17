-- Timers custom commands start with remind() and every(). Each one DMs the member who
-- ran the command; a repeating timer moves next_at forward after every DM.
CREATE TABLE command_timers (
    id BIGSERIAL PRIMARY KEY,
    guild_id TEXT NOT NULL,
    command_name TEXT NOT NULL,
    user_id TEXT NOT NULL,
    content TEXT NOT NULL DEFAULT '',
    embeds JSONB NOT NULL DEFAULT '[]',
    interval_seconds INT NOT NULL CHECK (interval_seconds > 0),
    repeating BOOLEAN NOT NULL,
    next_at TIMESTAMPTZ NOT NULL,
    sent_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (guild_id, command_name) REFERENCES custom_commands (guild_id, name) ON DELETE CASCADE
);

CREATE INDEX command_timers_due ON command_timers (next_at);
CREATE INDEX command_timers_member ON command_timers (guild_id, user_id, command_name);
