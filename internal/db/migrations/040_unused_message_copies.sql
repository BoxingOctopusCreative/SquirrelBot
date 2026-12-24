-- Message copies are now saved only for servers that can post a delete or edit log.
-- Clear the ones already saved for every other server.
DELETE FROM message_cache m
USING guilds g
LEFT JOIN log_configs l ON l.guild_id = g.id
WHERE g.id = m.guild_id
    AND NOT (
        COALESCE(l.enabled AND (l.message_delete OR l.message_edit), true)
        AND (COALESCE(l.channel_id, '') <> '' OR g.mod_log_channel_id <> '')
    );
