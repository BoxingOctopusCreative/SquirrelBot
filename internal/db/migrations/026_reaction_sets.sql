CREATE TABLE reaction_sets (
    id BIGSERIAL PRIMARY KEY,
    guild_id TEXT NOT NULL REFERENCES guilds (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    message_id TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    embed BOOLEAN NOT NULL DEFAULT false,
    embed_title TEXT NOT NULL DEFAULT '',
    embed_color INTEGER NOT NULL DEFAULT 0,
    allow_role_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    block_role_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    CONSTRAINT reaction_sets_color CHECK (embed_color BETWEEN 0 AND 16777215)
);

CREATE INDEX reaction_sets_guild ON reaction_sets (guild_id, id);
CREATE INDEX reaction_sets_message ON reaction_sets (message_id) WHERE message_id <> '';

ALTER TABLE reaction_roles ADD COLUMN set_id BIGINT REFERENCES reaction_sets (id) ON DELETE CASCADE;

INSERT INTO reaction_sets (guild_id, channel_id, message_id)
SELECT DISTINCT guild_id, channel_id, message_id FROM reaction_roles;

UPDATE reaction_roles r SET set_id = s.id
FROM reaction_sets s
WHERE s.guild_id = r.guild_id AND s.channel_id = r.channel_id AND s.message_id = r.message_id;

INSERT INTO reaction_sets (guild_id, channel_id)
SELECT g.id, g.reaction_channel_id FROM guilds g
WHERE g.reaction_channel_id <> ''
  AND NOT EXISTS (SELECT 1 FROM reaction_sets s WHERE s.guild_id = g.id);

ALTER TABLE reaction_roles
    ALTER COLUMN set_id SET NOT NULL,
    DROP COLUMN channel_id,
    DROP COLUMN message_id,
    ADD CONSTRAINT reaction_roles_set_emoji UNIQUE (set_id, emoji);

ALTER TABLE guilds
    DROP COLUMN reaction_channel_id,
    DROP COLUMN reaction_message_id;
