export type HelpFunction = {
	id: string;
	title: string;
	body: string[];
};

export type HelpSet = {
	id: string;
	title: string;
	functions: HelpFunction[];
};

export const helpIntro = 'What SquirrelBot can do on a server. The same page for every server.';

export const helpSets: HelpSet[] = [
	{
		id: 'set-server',
		title: 'Server',
		functions: [
			{
				id: 'server-profile',
				title: 'Server Profile',
				body: [
					'A server can give the bot its own display name and picture. Members of that server see those instead of the application name and picture. The bot\'s username stays the same on every server. Someone who can manage the bot changes this in the dashboard.'
				]
			},
			{
				id: 'dashboard-access',
				title: 'Dashboard Access',
				body: [
					'Signing in uses Discord. A person can open a server in the dashboard when they have Manage Server, or a role someone with Manage Server saved for access. From the dashboard they can add the bot to another server they manage.'
				]
			}
		]
	},
	{
		id: 'set-moderation',
		title: 'Moderation',
		functions: [
			{
				id: 'moderation',
				title: 'Moderation',
				body: [
					'A moderator can warn, kick, ban, or time out a member, and can end a timeout. Each of those actions records a case that names the action, the member, who did it, and the reason. A moderator can look up a member\'s recent cases. A moderator, or someone allowed to manage messages, can delete up to 100 recent messages in a channel. Messages older than 14 days are left in place. Someone allowed to manage channels, or the admin role, can set how slowly people may talk in a channel. Zero turns that limit off. The commands are /warn, /kick, /ban, /timeout, /untimeout, /cases, /purge, and /slowmode.'
				]
			},
			{
				id: 'automod',
				title: 'Automod',
				body: [
					'The bot can delete invites, repeated messages, mention piles, walls of caps, and blocked words. Someone who can manage the bot chooses those rules in the dashboard.',
					'When AI-augmented auto-moderation is configured, that person can also send each message to a moderation model. An unsafe verdict uses the same action. A controversial verdict, or a failed check, leaves the message up. Categories selected under ignored AI categories are left up only when they are the only categories on that verdict. Each removal is saved as a moderation case. It is also posted to the logging channel, or the mod log channel, with a short excerpt of the message.'
				]
			},
			{
				id: 'timed-channel-purge',
				title: 'Timed Channel Purge',
				body: [
					'A channel can be cleared on a schedule. Someone who can manage the bot sets that schedule in the dashboard. This is separate from /purge, which deletes recent messages once.',
					'A channel can also give each message a lifetime. The bot deletes every message that long after it was posted, including messages already in the channel. Messages older than 14 days stay.',
					'A channel can also use self-destructing posts. Each new post gets its own timer when it is posted, and the bot deletes the post when that timer runs out. Posts already in the channel share one timer that starts when the setting is saved.'
				]
			},
			{
				id: 'logging',
				title: 'Logging',
				body: [
					'The bot can record message and member events. A logging channel created from the dashboard is hidden from members. Someone who can manage the bot chooses where those records go.'
				]
			},
			{
				id: 'admin-firecall-access',
				title: 'Admin Firecall Access',
				body: [
					'A moderator can lend an allowed role for a set time, end that access early, or see who currently has it. The role must be on the server\'s allowlist. The access ends when the time ends. The commands are /escalate, /deescalate, and /escalations.'
				]
			}
		]
	},
	{
		id: 'set-members',
		title: 'Members',
		functions: [
			{
				id: 'welcome',
				title: 'Welcome',
				body: [
					'The bot can post a welcome message, post a leave message, and assign an automatic role. Welcome is also where the prefix for custom commands is set. The default prefix is !. Someone who can manage the bot changes these in the dashboard.'
				]
			},
			{
				id: 'introductions',
				title: 'Introductions',
				body: [
					'Members can submit a bio from a button in the introductions channel. The button label is Introduce yourself. The bot posts the bio from the manager\'s template. Members cannot type in that channel. The button stays the latest message. Someone who can manage the bot turns this on and edits the template.'
				]
			},
			{
				id: 'server-application',
				title: 'Server Application',
				body: [
					'A new member answers a questionnaire before a deadline. The first question is always "What is your age?". An answer under 18 removes them immediately. Finishing the questionnaire clears the deadline. A removed member gets a direct message, an optional warning, and a case. The case does not include the answer. A moderator can check the deadline or post the application message with /gate. Someone who can manage the bot edits the questionnaire in the dashboard.'
				]
			}
		]
	},
	{
		id: 'set-community',
		title: 'Community',
		functions: [
			{
				id: 'announcements',
				title: 'Announcements',
				body: [
					'A moderator, or someone who can manage the bot, can post an announcement now or schedule it, with an optional role mention. Saved templates fill in the server name and the author. Other values are supplied when the template is used. The command is /announce.'
				]
			},
			{
				id: 'reaction-roles',
				title: 'Reaction Roles',
				body: [
					'Reaction roles come in role sets. Each set is one message in a channel someone who can manage the bot picks, with up to 20 reactions. A server can have many sets. The emoji can be a standard emoji or a custom emoji from this server. Adding a reaction grants the role. Removing the reaction removes the role. The role can be a new one or one that already exists.',
					'Each set has its own message text, and it can go out as an embed with a title and color. A set can allow only members with certain roles, or block members with certain roles. A blocked role wins over an allowed one. When a member can\'t pick up a role, the bot removes their reaction.'
				]
			},
			{
				id: 'starboard',
				title: 'Starboard',
				body: [
					'The bot reposts a message after enough reactions of an emoji a manager picks. The default emoji is a star and the default count is 3. A member\'s reaction on their own message does not count unless the server allows it. Images from age-restricted channels stay out unless that is turned on. Channels on the ignore list are skipped, and the starboard channel itself is never the source of a post.'
				]
			},
			{
				id: 'levels',
				title: 'Levels',
				body: [
					'Chat awards 15 to 25 points per message, at most once a minute. Level 1 is 100 points, level 2 is 255 points, and level 10 is 4,675 points. Voice points are awarded once a minute, and only while two people are in the channel. Deafened members and the AFK channel do not earn them. A server can skip channels and roles, post a level-up message, and grant a role at a level. Any member can check a rank or the leaderboard with /rank and /leaderboard while levels are on. Changing scores, resetting them, restoring a backup, or listing recent level-ups requires someone who can manage the server, or the admin role, and uses /level.'
				]
			},
			{
				id: 'confessions',
				title: 'Confessions',
				body: [
					'A server can have more than one confession room, each with its own review channel, confessions channel, and log channel. Any member can submit a confession with /confession, or with the buttons in a room\'s confessions channel. Saving that channel posts Submit a confession!, Submit a poll!, and Reply there. A confession can include text and an optional file. A poll asks for a question and choices. A reply sends a reply. Each one goes to that room\'s review channel and tags the mod role. Moderators approve or reject it. An approved note is posted without the author\'s name, and the buttons stay on the newest post. The room\'s log channel keeps each decision, including who sent it. A review channel or log channel created from the dashboard is hidden from members. A moderator can also set channels in Discord with /confession-review, /confession-channel, and /confession-log, passing a room name when there is more than one room.'
				]
			},
			{
				id: 'support-tickets',
				title: 'Support Tickets',
				body: [
					'A server can offer more than one ticket channel, each with its own purpose. A panel in a chosen channel asks the member for a subject and what they need. The form can include up to four files, such as screenshots, and people in the ticket can attach files too. SquirrelBot then opens a private channel for that member and that channel\'s support role. The mod role and the admin role can manage tickets too. Staff claim a ticket, then close it with a reason. Closing saves a transcript in the dashboard, including the ticket channel name and purpose captured when it was opened, posts a copy in the transcript channel, and deletes the ticket channel ten seconds later. Reopen before then puts the ticket back. File names stay in the transcript. The files are posted again in the transcript channel when one is set. Someone who can manage the bot posts the panel and chooses the roles and channels.'
				]
			},
			{
				id: 'commands',
				title: 'Commands',
				body: [
					'Custom commands use the prefix from Welcome. The default prefix is !. A saved command can reply, fill in the author\'s name, the author\'s id, the author\'s display name, the arguments, the server name, and the prefix, react to the invoking message, delete that message, and add or remove roles an admin allowed for that command. An older command that is plain text still sends that text until it is saved again. Someone who can manage the bot edits these commands.'
				]
			}
		]
	}
];

export const helpIds = new Set(helpSets.flatMap((set) => [set.id, ...set.functions.map((item) => item.id)]));

export const helpFunctionIds = helpSets.flatMap((set) => set.functions.map((item) => item.id));
