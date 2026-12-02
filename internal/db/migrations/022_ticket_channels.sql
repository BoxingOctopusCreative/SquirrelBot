CREATE TABLE ticket_channels (
    id BIGSERIAL PRIMARY KEY,
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    name TEXT NOT NULL,
    purpose TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    category_id TEXT NOT NULL DEFAULT '',
    support_role_id TEXT NOT NULL DEFAULT '',
    log_channel_id TEXT NOT NULL DEFAULT '',
    name_key TEXT GENERATED ALWAYS AS (lower(name)) STORED,
    CONSTRAINT ticket_channels_position CHECK (position >= 0 AND position <= 7),
    CONSTRAINT ticket_channels_guild_position UNIQUE (guild_id, position) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT ticket_channels_guild_name UNIQUE (guild_id, name_key) DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE tickets
    -- SET NULL lets deleting a guild remove its lanes. The app still refuses to remove a lane that has an open ticket.
    ADD COLUMN ticket_channel_id BIGINT REFERENCES ticket_channels (id) ON DELETE SET NULL,
    ADD COLUMN channel_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN channel_purpose TEXT NOT NULL DEFAULT '';

INSERT INTO ticket_channels (
    guild_id, position, name, purpose, enabled, category_id, support_role_id, log_channel_id
)
SELECT guild_id,
    0,
    CASE WHEN btrim(panel_title) = '' THEN 'Support' ELSE left(btrim(panel_title), 80) END,
    CASE
        WHEN btrim(panel_body) = '' THEN 'Open a ticket and a private channel is created for you and the support team.'
        ELSE left(btrim(panel_body), 200)
    END,
    true,
    category_id,
    support_role_id,
    log_channel_id
FROM ticket_configs;

UPDATE tickets AS item
SET ticket_channel_id = lane.id
FROM ticket_channels AS lane
WHERE item.guild_id = lane.guild_id
    AND item.status = 'open'
    AND lane.position = 0;

DROP INDEX tickets_open_opener;

CREATE UNIQUE INDEX tickets_one_open_per_channel
    ON tickets (guild_id, opener_id, ticket_channel_id)
    WHERE status = 'open' AND ticket_channel_id IS NOT NULL;

ALTER TABLE ticket_configs
    DROP COLUMN category_id,
    DROP COLUMN support_role_id,
    DROP COLUMN log_channel_id;
