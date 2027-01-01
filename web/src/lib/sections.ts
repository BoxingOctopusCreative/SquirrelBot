/** The pages of a server's dashboard, in menu order. Each item is a path under /app/{guildId} and its label. */
export const serverSections = [
	{
		title: 'Server',
		items: [
			['', 'Overview'],
			['/profile', 'Profile'],
			['/access', 'Dashboard Access']
		]
	},
	{
		title: 'Moderation',
		items: [
			['/cases', 'Moderation Log'],
			['/automod', 'Automod'],
			['/purges', 'Timed Channel Purge'],
			['/threads', 'Thread Cleanup'],
			['/channel-locks', 'Channel Locks'],
			['/mutes', 'Mutes'],
			['/logging', 'Logging'],
			['/escalations', 'Admin Firecall Access']
		]
	},
	{
		title: 'Members',
		items: [
			['/welcome', 'Welcome'],
			['/introductions', 'Introductions'],
			['/verification', 'Server Application']
		]
	},
	{
		title: 'Community',
		items: [
			['/announcements', 'Announcements'],
			['/release-notes', 'Release Notes'],
			['/reactions', 'Reaction Roles'],
			['/starboard', 'Starboard'],
			['/levels', 'Levels'],
			['/birthdays', 'Birthdays'],
			['/confessions', 'Confessions'],
			['/tickets', 'Support Tickets'],
			['/commands', 'Commands']
		]
	}
] as const;
