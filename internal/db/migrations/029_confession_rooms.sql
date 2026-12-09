CREATE TABLE confession_rooms (
    id BIGSERIAL PRIMARY KEY,
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    review_channel_id TEXT NOT NULL DEFAULT '',
    channel_id TEXT NOT NULL DEFAULT '',
    log_channel_id TEXT NOT NULL DEFAULT '',
    button_message_id TEXT NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX confession_rooms_name ON confession_rooms (guild_id, lower(name));
CREATE UNIQUE INDEX confession_rooms_channel ON confession_rooms (guild_id, channel_id) WHERE channel_id <> '';

INSERT INTO confession_rooms (guild_id, name, review_channel_id, channel_id, log_channel_id, button_message_id)
SELECT guild_id, 'Confessions', review_channel_id, channel_id, log_channel_id, button_message_id
FROM confession_configs
WHERE review_channel_id <> '' OR channel_id <> '' OR log_channel_id <> '';

ALTER TABLE confessions ADD COLUMN room_id BIGINT REFERENCES confession_rooms (id) ON DELETE SET NULL;

UPDATE confessions c SET room_id = r.id
FROM confession_rooms r
WHERE r.guild_id = c.guild_id;

ALTER TABLE confession_configs
    DROP COLUMN review_channel_id,
    DROP COLUMN channel_id,
    DROP COLUMN log_channel_id,
    DROP COLUMN button_message_id;
