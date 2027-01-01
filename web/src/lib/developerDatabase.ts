import type { DeveloperPage } from '#lib/developer';
import type { HelpBlock } from '#lib/help';

/**
 * Lists tables as name, primary key, and what a row holds. TestDatabaseGuide in e2e
 * compares these with the real schema, so a new table needs a line here.
 */
function schema(rows: [string, string, string][]): HelpBlock {
	return { table: { head: ['Table', 'Primary Key', 'One Row Holds'], rows } };
}

export const databasePage: DeveloperPage = {
	slug: 'database',
	title: 'Database',
	intro: 'The schema, what grows, what is sensitive, and how to run it. Written for the person who looks after Postgres.',
	functions: [
		{
			id: 'database-at-a-glance',
			title: 'At a Glance',
			body: [
				{
					items: [
						'SquirrelBot uses one Postgres database and the `public` schema. Compose, the Helm chart, and the checks on every pull request all use Postgres 16.',
						'There are no extensions, views, triggers, or stored functions. Everything is tables, constraints, and indexes.',
						'One bot process connects, with a pool of at most 10 connections. A pool size in `DATABASE_URL` does not change that.',
						'The driver prepares its statements. If you put a pooler such as PgBouncer in between, session mode is the safe choice.',
						'The bot creates and changes its own tables at startup, so its role has to own the database, or have `CREATE` on `public` and own the tables.',
						'The SQL is written by hand, with no ORM. All of it is in `internal/store`, apart from the migration runner in `internal/db`.'
					]
				},
				{
					diagram: {
						kind: 'boxes',
						height: 292,
						alt: 'Eight groups of tables all point to the guilds table: Moderation, Channel Upkeep, Members, Joining, Community, Confessions, Tickets, and Commands. The sessions and schema_migrations tables stand apart.',
						caption: 'A guild is Discord\'s name for a server. Deleting a row in guilds deletes everything in the box below it.',
						groups: [{ x: 8, y: 112, w: 624, h: 176, title: 'Tables with a guild_id' }],
						boxes: [
							{ x: 28, y: 1, w: 176, title: 'sessions', note: 'Discord sign-ins', tone: 'store' },
							{ x: 232, y: 1, w: 176, title: 'guilds', note: 'One row per server', tone: 'store' },
							{ x: 436, y: 1, w: 176, title: 'schema_migrations', note: 'Applied versions', tone: 'store' },
							{ x: 22, y: 146, w: 138, title: 'Moderation', note: 'cases, roles, automod' },
							{ x: 174, y: 146, w: 138, title: 'Channel Upkeep', note: 'purges, lifetimes' },
							{ x: 326, y: 146, w: 138, title: 'Members', note: 'levels, birthdays' },
							{ x: 478, y: 146, w: 138, title: 'Joining', note: 'application, intros' },
							{ x: 22, y: 216, w: 138, title: 'Community', note: 'reactions, starboard' },
							{ x: 174, y: 216, w: 138, title: 'Confessions', note: 'rooms, submissions' },
							{ x: 326, y: 216, w: 138, title: 'Tickets', note: 'channels, transcripts' },
							{ x: 478, y: 216, w: 138, title: 'Commands', note: 'scripts, timers' }
						],
						arrows: [{ points: [[320, 112], [320, 53]], label: 'ON DELETE CASCADE', at: [320, 88] }]
					}
				}
			]
		},
		{
			id: 'database-tables',
			title: 'Tables',
			body: [
				'Tables that end in `_configs` or `_settings`, along with `starboards` and `role_gates`, hold one row of settings per server. For exact columns, use `\\d` in `psql` or read the migrations.',
				{ heading: 'Core', id: 'database-core' },
				schema([
					['`guilds`', '`id`', 'A server: its name, prefix, staff roles, welcome and leave messages, and the on and off switches for several features.'],
					['`bot_profiles`', '`guild_id`', 'The bot\'s display name and picture in one server. The picture is stored in the row as `bytea`.'],
					['`sessions`', '`id`', 'A sign-in to the dashboard or by an AI agent, with the person\'s encrypted Discord tokens.'],
					['`agent_connections`', '`id`', 'An AI agent someone connected: the app\'s name, whether it can make changes, and hashes of its tokens. Its Discord sign-in is a row in `sessions`.'],
					['`schema_migrations`', '`version`', 'A migration that has been applied, and when.']
				]),
				{ heading: 'Moderation', id: 'database-moderation' },
				schema([
					['`mod_cases`', '`id`', 'One moderation action. `case_number` counts up separately in each server.'],
					['`automod_configs`', '`guild_id`', 'Automod filters and what happens after a delete.'],
					['`log_configs`', '`guild_id`', 'Which events are logged, and where.'],
					['`message_cache`', '`message_id`', 'A recent message, so the log can show it after an edit or a delete.'],
					['`escalation_roles`', '`guild_id, role_id`', 'A role that firecall access may lend out.'],
					['`escalations`', '`id`', 'One loan of a role: who, why, and when it ends.']
				]),
				{ heading: 'Channel Upkeep', id: 'database-channels' },
				schema([
					['`channel_purges`', '`guild_id, channel_id`', 'A purge schedule, and the progress of the current run.'],
					['`channel_expiries`', '`guild_id, channel_id`', 'A message lifetime for a channel.'],
					['`self_destruct_channels`', '`guild_id, channel_id`', 'A channel where each new post gets its own timer.'],
					['`self_destruct_posts`', '`channel_id, message_id`', 'A post waiting to be deleted.'],
					['`thread_cleanups`', '`guild_id, channel_id`', 'An idle thread rule for a channel or forum.'],
					['`channel_lock_configs`', '`guild_id`', 'The roles a lock leaves out, and the category for archived channels.'],
					['`channel_locks`', '`guild_id, channel_id`', 'A locked or archived channel, with the permissions and category it had before.'],
					['`mute_configs`', '`guild_id`', 'Whether mutes are on, and the Muted role.'],
					['`mutes`', '`id`', 'A member muted across the server, or in one channel when `channel_id` is set.'],
					['`mute_overwrites`', '`channel_id, user_id`', 'What a muted member\'s own permissions in a channel were before.']
				]),
				{ heading: 'Members', id: 'database-members' },
				schema([
					['`level_settings`', '`guild_id`', 'How XP is earned and announced.'],
					['`level_rewards`', '`guild_id, level`', 'A role to give at a level.'],
					['`member_levels`', '`guild_id, user_id`', 'A member\'s XP. The level is worked out from it and not stored.'],
					['`level_backups`', '`guild_id, user_id`', 'A member\'s XP in the last backup. A server has one backup at a time.'],
					['`level_events`', '`id`', 'A recent level-up.'],
					['`birthday_configs`', '`guild_id`', 'Where and how birthdays are announced, and the time zone.'],
					['`birthdays`', '`guild_id, user_id`', 'A member\'s birthday. The year is optional.']
				]),
				{ heading: 'Joining', id: 'database-joining' },
				schema([
					['`role_gates`', '`guild_id`', 'Server Application settings, such as the deadline and the minimum age.'],
					['`gate_questions`', '`guild_id, position`', 'One question on the application.'],
					['`gate_members`', '`guild_id, user_id`', 'Where a member is in the application. Answers are not stored.'],
					['`introduction_configs`', '`guild_id`', 'Introductions settings and the bio template.'],
					['`introductions`', '`guild_id, user_id`', 'The message that holds a member\'s bio. The bio itself stays in Discord.']
				]),
				{ heading: 'Community', id: 'database-community' },
				schema([
					['`announcements`', '`id`', 'An announcement that was sent, failed, or is scheduled.'],
					['`announcement_templates`', '`id`', 'A saved announcement.'],
					['`release_note_configs`', '`guild_id`', 'Where release notes go, the role to ping, and `posted_through`, the publish time of the last release posted.'],
					['`reaction_sets`', '`id`', 'A reaction role message.'],
					['`reaction_roles`', '`id`', 'One emoji in a set, and the role it gives.'],
					['`starboards`', '`guild_id`', 'Starboard settings.'],
					['`starboard_posts`', '`guild_id, source_message_id`', 'Which starboard post belongs to which message.'],
					['`confession_configs`', '`guild_id`', 'Whether confessions are on.'],
					['`confession_rooms`', '`id`', 'A confession room and its channels.'],
					['`confessions`', '`id`', 'A confession, its author, and the decision on it.']
				]),
				{ heading: 'Tickets and Commands', id: 'database-tickets' },
				schema([
					['`ticket_configs`', '`guild_id`', 'The ticket panel.'],
					['`ticket_channels`', '`id`', 'One kind of ticket, with its support role. A server can have up to eight.'],
					['`tickets`', '`id`', 'A ticket and, once closed, its transcript.'],
					['`custom_commands`', '`guild_id, name`', 'A command\'s script and the roles it may change.'],
					['`command_timers`', '`id`', 'A reminder a command started for a member.']
				])
			]
		},
		{
			id: 'database-relationships',
			title: 'Relationships',
			body: [
				'Apart from `sessions`, `agent_connections`, and `schema_migrations`, every table leads back to `guilds` with `ON DELETE CASCADE`. `agent_connections` belongs to a row in `sessions`, also with `ON DELETE CASCADE`. Five more foreign keys connect tables to each other:',
				{
					diagram: {
						kind: 'boxes',
						height: 320,
						alt: 'Five child tables point to their parents. reaction_roles to reaction_sets, command_timers to custom_commands, and self_destruct_posts to self_destruct_channels use CASCADE. confessions to confession_rooms and tickets to ticket_channels use SET NULL.',
						caption: 'Arrows point from the child to its parent. Confessions and tickets outlive the room or channel they came from.',
						boxes: [
							{ x: 40, y: 1, w: 200, title: 'reaction_sets', note: 'id', tone: 'store' },
							{ x: 400, y: 1, w: 200, title: 'reaction_roles', note: 'set_id', tone: 'store' },
							{ x: 40, y: 67, w: 200, title: 'custom_commands', note: 'guild_id, name', tone: 'store' },
							{ x: 400, y: 67, w: 200, title: 'command_timers', note: 'guild_id, command_name', tone: 'store' },
							{ x: 40, y: 133, w: 200, title: 'self_destruct_channels', note: 'guild_id, channel_id', tone: 'store' },
							{ x: 400, y: 133, w: 200, title: 'self_destruct_posts', note: 'guild_id, channel_id', tone: 'store' },
							{ x: 40, y: 199, w: 200, title: 'confession_rooms', note: 'id', tone: 'store' },
							{ x: 400, y: 199, w: 200, title: 'confessions', note: 'room_id', tone: 'store' },
							{ x: 40, y: 265, w: 200, title: 'ticket_channels', note: 'id', tone: 'store' },
							{ x: 400, y: 265, w: 200, title: 'tickets', note: 'ticket_channel_id', tone: 'store' }
						],
						arrows: [
							{ points: [[400, 27], [240, 27]], label: 'CASCADE', at: [320, 31] },
							{ points: [[400, 93], [240, 93]], label: 'CASCADE', at: [320, 97] },
							{ points: [[400, 159], [240, 159]], label: 'CASCADE', at: [320, 163] },
							{ points: [[400, 225], [240, 225]], dashed: true, label: 'SET NULL', at: [320, 229] },
							{ points: [[400, 291], [240, 291]], dashed: true, label: 'SET NULL', at: [320, 295] }
						]
					}
				},
				'Users, channels, roles, and messages belong to Discord, so there are no tables for them and no foreign keys to them. An id can point at something that has since been deleted. The bot finds out when it calls Discord.'
			]
		},
		{
			id: 'database-conventions',
			title: 'Column Conventions',
			body: [
				{
					items: [
						'Discord ids are `TEXT`. They are larger than JavaScript can hold as a number.',
						'An id that is not set is an empty string, not `NULL`. Test for `channel_id = \'\'`.',
						'Times are `TIMESTAMPTZ`. Lengths of time are whole seconds, in columns that end in `_seconds`.',
						'Statuses are `TEXT` with a `CHECK` that lists the allowed values. There are no enum types.',
						'Short lists of ids are `JSONB` arrays. `custom_commands.role_ids` is the exception, as a `TEXT[]`.',
						'Names such as `target_name` and `opener_name` are copies from the time of writing, so old records still read well after someone leaves.',
						'Simple on and off settings are columns on `guilds`. Lists, such as rules per channel, get a table.'
					]
				}
			]
		},
		{
			id: 'database-queues',
			title: 'Work Queues and Locking',
			body: [
				'Several tables double as job queues. The scheduler looks for due rows every 15 seconds, so these are the queries you will see most often.',
				{
					table: {
						head: ['Table', 'Due When This Passes', 'Statuses'],
						rows: [
							['`announcements`', '`scheduled_at`', '`scheduled`, `sending`, then `sent` or `failed`'],
							['`escalations`', '`expires_at`', '`active`, `expiring`, then `expired` or `expire_failed`. Ended early is `revoked`'],
							['`gate_members`', '`deadline_at`', '`pending`, `kicking`, then `kicked` or `kick_failed`. Others are `review`, `cleared`, `exempt`, and `left`'],
							['`channel_purges`', '`next_run_at`', '`scheduled`, `running`, then `scheduled` again'],
							['`channel_expiries`', '`next_sweep_at`', '`active`'],
							['`thread_cleanups`', '`next_sweep_at`', '`active`'],
							['`self_destruct_posts`', '`delete_at`', 'None. The row is deleted when the post is'],
							['`command_timers`', '`next_at`', 'None. The row moves to its next time, or is deleted']
						]
					}
				},
				{
					items: [
						'In the channel tables, `missing` means Discord says the channel is gone. The rule stays, but it no longer runs.',
						'Most jobs claim rows with `FOR UPDATE SKIP LOCKED` and commit before calling Discord, so no lock is held during a network call.',
						'Most queues have an index named after the table with `_due` on the end. Several of them are partial, and cover only the rows that can still run.',
						'New cases take a transaction advisory lock per server, so two moderators cannot get the same `case_number`.',
						'Some rules are unique indexes. `tickets_one_open_per_channel` keeps a member to one open ticket of each kind.',
						'At startup, `RecoverStuckWork` settles rows a crash left in `sending`, `expiring`, or `kicking`. A `running` purge carries on from its saved position.'
					]
				}
			]
		},
		{
			id: 'database-growth',
			title: 'Growth and Retention',
			body: [
				'`message_cache` takes one write for every message in each server that has delete or edit logs on and a log channel, so it is the table to watch. Give autovacuum room to keep up with it.',
				{
					table: {
						head: ['Table', 'How Long Rows Stay'],
						rows: [
							['`message_cache`', '30 days, or usually until the message is deleted. All of a server\'s rows go when it stops using delete and edit logs.'],
							['`channel_locks`', 'Until the channel is unlocked or unarchived.'],
							['`mutes`', 'Until the mute ends and Discord has put everything back.'],
							['`mute_overwrites`', 'Until the member\'s permissions in that channel are put back.'],
							['`sessions`', 'Until they expire. That is 14 days after a dashboard sign-in, or 30 days after an AI agent last renewed its access.'],
							['`agent_connections`', 'As long as the matching row in `sessions`.'],
							['`level_events`', 'The last 100 per server.'],
							['`command_timers`', 'Until sent or stopped. At most 10 per member and 500 per server.'],
							['`self_destruct_posts`', 'Until the post is deleted.'],
							['`tickets`', 'Never cleaned up. The transcript is in the row.'],
							['`mod_cases`, `escalations`, `announcements`, `confessions`, `starboard_posts`', 'Never cleaned up. They grow slowly.']
						]
					}
				},
				{ heading: 'After the Bot Is Removed', id: 'database-removed' },
				'Removing the bot from a server deletes nothing. Its settings and records stay for good, and are there if the bot comes back. No job cleans them up, and no column says that the bot has left. The queries at the end of this page help you find and erase those servers.'
			]
		},
		{
			id: 'database-sensitive',
			title: 'Sensitive Data',
			body: [
				'Treat a copy of this database as private messages, because it contains some.',
				{
					items: [
						'`sessions` holds Discord tokens, encrypted with AES-GCM. The key comes from `SESSION_SECRET` and is not in the database.',
						'`sessions.id` is not encrypted.',
						'`agent_connections` holds SHA-256 hashes of codes and tokens, never the values themselves.',
						'`confessions` keeps the author\'s id and name for every confession, approved or rejected, with no end date. The public post has no name on it, but this table does.',
						'`message_cache` and `tickets.transcript` hold what members wrote, in plain text.',
						'`mod_cases` and `birthdays` hold personal details.'
					]
				},
				'For reporting, make a role that can read only what it needs:',
				{
					lang: 'sql',
					code: `CREATE ROLE squirrelbot_reports LOGIN PASSWORD 'CHANGE_ME';
GRANT USAGE ON SCHEMA public TO squirrelbot_reports;
GRANT SELECT ON guilds, mod_cases, member_levels TO squirrelbot_reports;`
				}
			]
		},
		{
			id: 'database-migrations',
			title: 'Migrations',
			body: [
				'Migrations are numbered SQL files in `internal/db/migrations`. They are built into the binary and applied in order at startup, each in its own transaction. If one fails, it is rolled back and the bot does not start.',
				{
					items: [
						'Never edit a migration that has been merged. Add a new one with the next number.',
						'There are no down migrations. Undo a change with another migration, or restore a backup.',
						'Going back to an older image leaves the newer schema in place. Check that the old version can live with it first.',
						'Nothing locks the migration run, so start one copy of the bot at a time.',
						'`CREATE INDEX CONCURRENTLY` cannot run in a transaction, so it cannot go in a migration.',
						'A table that belongs to a server references `guilds (id)` with `ON DELETE CASCADE`. Add it to the list on this page too.'
					]
				}
			]
		},
		{
			id: 'database-backups',
			title: 'Backups and Restores',
			body: [
				'SquirrelBot does not back up its database. The Postgres in the Helm chart is one pod with one volume, so use a database you manage for anything you need to restore.',
				{
					lang: 'shell',
					code: `# Back up. Skipping cached messages keeps the file small.
pg_dump "$DATABASE_URL" -Fc --exclude-table-data=message_cache -f squirrelbot.dump

# Restore, with the bot stopped.
pg_restore --clean --if-exists --no-owner -d "$DATABASE_URL" squirrelbot.dump`
				},
				{
					items: [
						'Restore with the version that made the backup, or a newer one. A newer one applies the migrations that are missing.',
						'Keep `SESSION_SECRET` with your other secrets. With a different one, everyone has to sign in again. Nothing else is lost.',
						'Work that came due since the backup runs as soon as the bot starts. An old backup can send old announcements again, so look at the overdue query below first.'
					]
				}
			]
		},
		{
			id: 'database-queries',
			title: 'Useful Queries',
			body: [
				'Which migration is the database on?',
				{
					lang: 'sql',
					code: `SELECT version, applied_at
FROM schema_migrations
ORDER BY version DESC
LIMIT 1;`
				},
				'Which tables are the largest?',
				{
					lang: 'sql',
					code: `SELECT relname, n_live_tup, pg_size_pretty(pg_total_relation_size(relid)) AS size
FROM pg_stat_user_tables
ORDER BY pg_total_relation_size(relid) DESC
LIMIT 10;`
				},
				'Is the scheduler behind? Counts should be near zero. A feature that is switched off still shows its waiting rows.',
				{
					lang: 'sql',
					code: `SELECT 'announcements' AS queue, count(*), min(scheduled_at) AS oldest
FROM announcements
WHERE status = 'scheduled' AND scheduled_at < now() - interval '5 minutes'
UNION ALL
SELECT 'escalations', count(*), min(expires_at)
FROM escalations
WHERE status = 'active' AND expires_at < now() - interval '5 minutes'
UNION ALL
SELECT 'channel_purges', count(*), min(next_run_at)
FROM channel_purges
WHERE status = 'scheduled' AND next_run_at < now() - interval '5 minutes'
UNION ALL
SELECT 'command_timers', count(*), min(next_at)
FROM command_timers
WHERE next_at < now() - interval '5 minutes';`
				},
				'Which servers might the bot have left? It sets `updated_at` for each of its servers when it connects, so a time before the last restart is a good hint. Check in Discord before you erase one.',
				{
					lang: 'sql',
					code: `SELECT id, name, updated_at
FROM guilds
ORDER BY updated_at
LIMIT 20;`
				},
				'Erase everything about one server. This cannot be undone, so remove the bot from the server and take a backup first.',
				{
					lang: 'sql',
					code: `DELETE FROM guilds WHERE id = '123456789012345678';`
				},
				'Clear the authors of confessions decided more than 90 days ago. The text and the decision stay. This cannot be undone. It does not change the review and log posts in Discord, which still show the author.',
				{
					lang: 'sql',
					code: `UPDATE confessions
SET author_id = '', author_name = ''
WHERE status <> 'pending' AND decided_at < now() - interval '90 days';`
				}
			]
		}
	]
};
