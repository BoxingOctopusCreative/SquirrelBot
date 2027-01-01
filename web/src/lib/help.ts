import type { CodeLang } from '#lib/codeHighlight';
import type { Diagram } from '#lib/diagram';
import { guideHref, type Guide, type GuidePage } from '#lib/guide';

/** Text in a string, a list item, or a table row can mark code with backticks. */
export type HelpBlock =
	| string
	| { heading: string; id: string }
	| { code: string; lang: CodeLang }
	| { items: string[] }
	| { table: { head: string[]; rows: string[][] } }
	| { diagram: Diagram }
	| { text: string; link: string; href: string }
	| { src: string; alt: string };

export type HelpFunction = {
	id: string;
	title: string;
	body: HelpBlock[];
};

function shot(name: string, alt: string): HelpBlock {
	return { src: `/help/${name}.png`, alt };
}

const pages: GuidePage[] = [
	{
		slug: 'server',
		title: 'Server',
		intro: 'Set how the bot looks on your server, and who can open the dashboard.',
		functions: [
			{
				id: 'server-profile',
				title: 'Server Profile',
				body: [
					'Members of this server see the display name and picture you set here. The bot\'s username stays the same on every server.',
					{ items: ['Someone who can manage the bot changes this in the dashboard.'] },
					shot('profile', 'Server profile form for the bot display name and picture'),
				]
			},
			{
				id: 'dashboard-access',
				title: 'Dashboard Access',
				body: [
					'Signing in uses Discord.',
					{
						items: [
							'You can open a server when you have Manage Server, or a role saved here for access.',
							"Only Manage Server can change this list, the bot's mod and admin roles, and the firecall allowlist.",
							'A role you choose for SquirrelBot to give out has to sit below your highest role, the same rule Discord uses.',
							'From the dashboard you can add the bot to another server you manage.'
						]
					},
					shot('access', 'Dashboard access form for roles that can open this server'),
				]
			},
			{
				id: 'ai-agents',
				title: 'AI Agents',
				body: [
					'Connect an AI agent, such as Claude, and set up the bot by asking. For example: "Turn on tickets in Canopy. Our Mods role should answer them."',
					{
						items: [
							'Open AI Agents at the top of the dashboard and add the address there to your agent as a remote MCP server.',
							'You sign in with Discord, and choose whether the agent can change settings or only view them.',
							'The agent works as you. It can open only the servers you can open, and the same rules about roles apply.',
							'Changes happen right away. Ask your agent to tell you its plan first, above all for anything that deletes messages, removes members, or posts in a channel.',
							'Disconnect an agent on the same page at any time. One that goes unused for 30 days is disconnected by itself.'
						]
					},
					{ heading: 'What an Agent Can Do', id: 'ai-agents-can' },
					'It can turn features on and off, change their settings, choose the bot\'s mod and admin roles, create channels and roles, write and test commands, post panels, and send announcements.',
					'It can also check its work in Discord: that a panel or announcement is there and what it says, how many members reacted, and that the bot has the channels, roles, and permissions a feature needs. Ask it to check when something seems broken.',
					{ heading: 'What It Cannot Do', id: 'ai-agents-cannot' },
					{
						items: [
							'Read what members write, or open tickets, confessions, server applications, or cases.',
							'Warn, kick, ban, or time out a member itself.',
							'Choose who can open the dashboard, or lend anyone a role with firecall.',
							'Reset levels, read or remove birthdays, or change the bot\'s name and picture.'
						]
					},
					'The company that runs your agent receives what the agent reads, such as channel names, role names, and settings.'
				]
			}
		]
	},
	{
		slug: 'moderation',
		title: 'Moderation',
		intro: 'Warn and ban, filter messages, tidy up channels, and keep a record of it all.',
		functions: [
			{
				id: 'moderation',
				title: 'Moderation Commands',
				body: [
					'Each action records a case. A case names the action, the member, who did it, and the reason.',
					{
						items: [
							'`/warn`, `/kick`, `/ban`, `/timeout`, and `/mute`. A moderator runs these.',
							'`/untimeout` ends a timeout.',
							'`/cases` shows a member\'s recent cases.',
							'`/purge` deletes up to 100 messages from the last 14 days. Someone who can manage messages can run it.',
							'`/slowmode` sets how slowly people may talk in a channel. 0 turns it off. Someone who can manage channels, or the admin role, can set it.'
						]
					}
				]
			},
			{
				id: 'automod',
				title: 'Automod',
				body: [
					'Someone who can manage the bot chooses these rules in the dashboard.',
					{
						items: [
							'Delete invites, repeated messages, mention piles, walls of caps, and blocked words.',
							'With the AI check on, an unsafe verdict uses the same action.',
							'A controversial verdict, or a failed check, leaves the message up.',
							'Ignored AI categories stay up only when they are the only categories on that verdict.',
							'Each removal is a case. A short excerpt is posted to the logging channel, or the mod log channel.'
						]
					},
					shot('automod', 'Automod settings for filters, AI categories, and what happens after a delete'),
				]
			},
			{
				id: 'timed-channel-purge',
				title: 'Timed Channel Purge',
				body: [
					'Someone who can manage the bot sets these per channel.',
					{
						items: [
							'A schedule clears the channel on a timer. This is separate from `/purge`, which deletes recent messages once.',
							'A message lifetime deletes each message that long after it was posted, including messages already there. Messages older than 14 days stay.',
							'Self-destructing posts each get a timer when they are posted.',
							'Posts already in the channel share one timer that starts when you save the setting.'
						]
					},
					shot('purges', 'Timed channel purge settings for a schedule, a message lifetime, and self-destructing posts'),
				]
			},
			{
				id: 'thread-cleanup',
				title: 'Thread Cleanup',
				body: [
					'Tidies up threads and forum posts nobody has posted in for a while. Set it per channel in the dashboard, or with `/thread-cleanup`.',
					{
						items: [
							'Choose how long a thread can sit idle, from 1 hour to 365 days.',
							'Archive hides a thread until someone posts in it.',
							'Close archives and locks it, so only moderators can reopen it.',
							'Delete removes it for good. The first check is 10 minutes after you save, so you can call it off.',
							'Close and delete also cover threads Discord already archived. Pinned forum posts are left alone.',
							'The bot needs the Manage Threads and Send Messages in Threads permissions. Each cleanup is listed in the mod log channel.'
						]
					},
					shot('threads', 'Thread cleanup settings for a channel, an idle time, and what happens to idle threads'),
				]
			},
			{
				id: 'channel-locks',
				title: 'Channel Locks',
				body: [
					'Close a channel with a command, and put it back later. Turn this on in the dashboard first, and choose the allowed roles and the archive category.',
					{
						items: [
							'`/lock` stops everyone but the allowed roles from posting, using threads, or reacting. Everyone who could see the channel still can.',
							'`/unlock` puts the permissions back the way they were.',
							'`/archive` does what `/lock` does, hides the channel from everyone but the allowed roles, and moves it into the archive category.',
							'`/unarchive` puts the channel back in its old category with its old permissions. A channel that was locked before stays locked.',
							'Each command works on the channel you are in, or on one you pick. The mod role, the admin role, or anyone who can manage channels can use them.'
						]
					},
					{
						items: [
							'To bring back an archived channel, a moderator has to see it. Add the mod role to the allowed roles, or leave it to an administrator.',
							'Administrators can always see and post in every channel. Discord does not let a bot change that.',
							'An allowed role can see every archived channel, including ones it could not see before.',
							'Changes to the allowed roles reach a closed channel when you run `/lock` or `/archive` there again. Permissions you edit by hand while a channel is closed are lost when it opens.',
							'Voice channels, single threads, and support tickets can\'t be locked. The channel with the ticket panel can be locked but not archived.',
							'The bot needs Manage Channels, Manage Roles, and every permission it turns off: Send Messages, Add Reactions, Create Public Threads, Create Private Threads, and Send Messages in Threads. If it is missing one, add it to the server again from the dashboard.'
						]
					},
					shot('channel-locks', 'Channel lock settings for the allowed roles and the archive category'),
				]
			},
			{
				id: 'mutes',
				title: 'Mutes',
				body: [
					'Stop one member, or up to 10 at once, from posting, using threads, or reacting. Turn this on in the dashboard first, and choose or create a Muted role.',
					{
						items: [
							'`/mute user: reason:` mutes across the server. The bot gives the member the Muted role.',
							'Add `channel:` to mute them in one channel and its threads. They can still talk everywhere else.',
							'Add `duration:`, such as `30m`, `2h`, or `7d`, to end it on its own. It can be from 1 minute to 366 days. Without one, it lasts until `/unmute`.',
							'Add `user2:` to `user10:` to mute more members. The reply says who was muted and who was not.',
							'`/unmute user:` ends the mute across the server. Add `channel:` to end the one in that channel. The two are separate, and the reply says if another mute is still on.',
							'The mod role, the admin role, or anyone who can time out members can use both commands.'
						]
					},
					{
						items: [
							'Muting someone again in the same place replaces the end time and the reason. Leaving out the duration then makes it last until `/unmute`.',
							'A mute holds in channels where another role, or the member\'s own permissions, would let them talk. Those permissions come back when it ends.',
							'A mute stays on through `/lock`, `/unlock`, `/archive`, and `/unarchive`, and when the member leaves and comes back. The time keeps running while they are away.',
							'Muted members can\'t use the bot to post a confession or an introduction. They can still open a support ticket, but they can\'t type in it until the mute ends.',
							'If the bot can\'t change a channel, the reply names it. If Discord is having trouble when a mute ends, the bot keeps trying.',
							'Administrators can\'t be muted, because Discord lets them talk everywhere. A mute does not stop anyone from speaking in voice channels.',
							'Use `/mute` rather than giving someone the role by hand. The bot does not track a role given by hand, and channels that let another role talk will still let them talk.',
							'If you switch to a different Muted role, delete the old one.',
							'The bot needs Manage Roles, Manage Channels, and every permission it turns off, the same as channel locks.'
						]
					},
					shot('mutes', 'Mute settings for turning mutes on and choosing the Muted role'),
				]
			},
			{
				id: 'logging',
				title: 'Logging',
				body: [
					'The bot can record message and member events.',
					{
						items: [
							'Someone who can manage the bot chooses the channel.',
							'A logging channel created from the dashboard is hidden from members.',
							'To show what a deleted or edited message said, the bot keeps a copy of each message for up to 30 days. It keeps none when both of those logs are off, or when there is no channel to post them in.'
						]
					},
					shot('logging', 'Logging settings for where message and member events are posted'),
				]
			},
			{
				id: 'admin-firecall-access',
				title: 'Admin Firecall Access',
				body: [
					'Lend an allowed role for a set time. The access ends when the time ends.',
					{
						items: [
							'The role has to be on the server\'s allowlist.',
							'`/escalate` grants the role.',
							'`/deescalate` ends that access early.',
							'`/escalations` shows who currently has it.'
						]
					},
					shot('escalations', 'Admin firecall access, with the role allowlist and who currently has access'),
				]
			}
		]
	},
	{
		slug: 'members',
		title: 'Members',
		intro: 'Greet people, collect introductions, and screen new members.',
		functions: [
			{
				id: 'welcome',
				title: 'Welcome',
				body: [
					'Someone who can manage the bot sets these in the dashboard.',
					{
						items: [
							'Post a welcome message.',
							'Post a leave message.',
							'Assign an automatic role.',
							'Set the prefix for custom commands. The default prefix is `!`.'
						]
					},
					shot('welcome', 'Welcome settings for join and leave messages, an automatic role, and the command prefix'),
				]
			},
			{
				id: 'introductions',
				title: 'Introductions',
				body: [
					'Members submit a bio from a button in the introductions channel. The button label is Introduce yourself.',
					{
						items: [
							'The bot posts the bio from the template.',
							'Members cannot type in that channel.',
							'The button stays the latest message.',
							'Someone who can manage the bot turns this on and edits the template.'
						]
					},
					shot('introductions', 'Introductions settings and the template the bot uses for a bio'),
				]
			},
			{
				id: 'server-application',
				title: 'Server Application',
				body: [
					'A new member answers a questionnaire before a deadline.',
					{
						items: [
							'The first question is always "What is your age?".',
							'An answer below the minimum age removes them immediately. The default is 18, and a server can set it from 13 to 120.',
							'Members who already have an exempt role are not removed. That includes people who were in the server before the application was turned on.',
							'Finishing the questionnaire sends the answers to the review channel and tags the mod role. A moderator approves or rejects it there.',
							'Someone with dashboard access can also open it under Waiting on the Server Application page. The dashboard reads the answers from the review message and has the same Approve and Reject.',
							'Approval clears the deadline. It can also add one role and remove another. Rejection removes the member. The answers stay on that Discord message and are not saved in the database.',
							'If no review channel is set, the log channel is used.',
							'A removed member gets a direct message, an optional warning, and a case. The case does not include the answer.',
							'A moderator can check the deadline or post the application message with `/gate`.',
							'Someone who can manage the bot edits the questionnaire.'
						]
					},
					shot('application', 'Server application questionnaire in the dashboard'),
				]
			}
		]
	},
	{
		slug: 'community',
		title: 'Community',
		intro: 'Announcements, release notes, reaction roles, levels, confessions, and support tickets.',
		functions: [
			{
				id: 'announcements',
				title: 'Announcements',
				body: [
					'A moderator, or someone who can manage the bot, posts with `/announce`.',
					{
						items: [
							'Post now, or schedule it.',
							'An optional role mention can go with it.',
							'Saved templates fill in the server name and the author. You supply the other values when you use the template.'
						]
					},
					shot('announcements', 'Announcements page for posting now, scheduling, and saved templates'),
				]
			},
			{
				id: 'release-notes',
				title: 'Release Notes',
				body: [
					'When a new version of SquirrelBot comes out, the bot posts what changed in a channel you pick, and can ping a role.',
					{
						items: [
							'It is off until you turn it on in the dashboard. The first post is for the next release.',
							'Notes usually arrive within a few minutes of the release.',
							'The role is pinged once for each release. Leave it as None to post without a ping.',
							'If Discord refuses the post, the bot keeps trying until the release is a day old.'
						]
					},
					shot('release-notes', 'Release notes settings for the channel and the role to ping'),
				]
			},
			{
				id: 'reaction-roles',
				title: 'Reaction Roles',
				body: [
					'Each role set is one message, with up to 20 reactions. A server can have many sets.',
					{
						items: [
							'Adding a reaction grants the role. Removing the reaction removes the role.',
							'The emoji can be a standard emoji or a custom emoji from this server.',
							'The role can be a new one or one that already exists.',
							'The message can be plain text, or an embed with a title and color.',
							'A set can allow only members with certain roles, or block members with certain roles. A blocked role wins.',
							'When a member can\'t pick up a role, the bot removes their reaction.'
						]
					},
					shot('reactions', 'Reaction roles page with a role set, its message, and its reactions'),
				]
			},
			{
				id: 'starboard',
				title: 'Starboard',
				body: [
					'The bot reposts a message after enough reactions of an emoji you pick.',
					{
						items: [
							'The default emoji is a star. The default count is 3.',
							'A member\'s reaction on their own message does not count unless the server allows it.',
							'Images from age-restricted channels stay out unless that is turned on.',
							'Channels on the ignore list are skipped.',
							'The starboard channel itself is never the source of a post.'
						]
					},
					shot('starboard', 'Starboard settings for the emoji, the reaction count, and ignored channels'),
				]
			},
			{
				id: 'levels',
				title: 'Levels',
				body: [
					'Chat awards 15 to 25 points per message, at most once a minute.',
					{
						items: [
							'Level 1 is 100 points. Level 2 is 255 points. Level 10 is 4,675 points.',
							'Voice points are awarded once a minute, and only while two people are in the channel.',
							'Deafened members and the AFK channel do not earn them.',
							'A server can skip channels and roles, post a level-up message, and grant a role at a level.',
							'Any member can check a rank or the leaderboard with `/rank` and `/leaderboard` while levels are on.',
							'Changing scores, resetting them, restoring a backup, or listing recent level-ups uses `/level`. That needs someone who can manage the server, or the admin role.'
						]
					},
					shot('levels', 'Levels settings for points, ignored channels, level-up messages, and role rewards'),
				]
			},
			{
				id: 'confessions',
				title: 'Confessions',
				body: [
					'A server can have more than one confession room. Each room has its own review channel, confessions channel, and log channel.',
					{
						items: [
							'Any member can submit with `/confession`, or with the buttons in that room\'s confessions channel.',
							'Saving the channel posts Submit a confession!, Submit a poll!, and Reply there.',
							'A confession can include text and an optional file. A poll asks for a question and choices. A reply sends a reply.',
							'Each one goes to that room\'s review channel and tags the mod role. Moderators approve or reject it.',
							'An approved note is posted without the author\'s name. The buttons stay on the newest post.',
							'SquirrelBot saves who sent each confession, approved or not, and does not delete that record on its own.',
							'The log channel keeps each decision, including who sent it. A review or log channel created from the dashboard is hidden from members.',
							'With more than one room, pass the room name to `/confession-review`, `/confession-channel`, and `/confession-log`.'
						]
					},
					shot('confessions', 'Confession rooms in the dashboard, with review, confession, and log channels'),
				]
			},
			{
				id: 'support-tickets',
				title: 'Support Tickets',
				body: [
					'A server can offer more than one ticket channel, each with its own purpose.',
					{
						items: [
							'A panel asks for a subject and what they need. The form can include up to four files. People in the ticket can attach files too.',
							'SquirrelBot opens a private channel for that member and that channel\'s support role. The mod role and the admin role can manage tickets too.',
							'Staff claim a ticket, then close it with a reason.',
							'Closing saves a transcript in the dashboard, including the ticket channel name and purpose captured when it was opened.',
							'It posts a copy in the transcript channel and deletes the ticket channel ten seconds later. Reopen before then puts the ticket back.',
							'File names stay in the transcript. The files are posted again in the transcript channel when one is set.',
							'Someone who can manage the bot posts the panel and chooses the roles and channels.'
						]
					},
					shot('tickets', 'Support tickets page with ticket channels, the panel, and saved transcripts'),
				]
			}
		]
	},
	{
		slug: 'commands',
		title: 'Commands',
		intro: 'Make your own commands, with samples you can copy.',
		functions: [
			{
				id: 'commands',
				title: 'What a Command Can Do',
				body: [
					'Write your own commands in the dashboard. A command is a short script in Lua 5.1. It can answer, send an embed, message a member, give a role, or start a reminder.',
					shot('commands', 'Custom commands editor, with the reply, reactions, and roles a command can use')
				]
			},
			{
				id: 'commands-first',
				title: 'Your First Command',
				body: [
					'Name the command `hello`, paste this script, and save it. Two dashes start a comment, which the bot skips.',
					{
						lang: 'lua',
						code: `-- !hello
reply("Hi " .. author.displayName .. ", welcome to " .. guild.name .. "!")`
					},
					'Then type this in Discord:',
					{ lang: 'text', code: '!hello' },
					{
						items: [
							'`!` is the default prefix. You can change it under Welcome. Mentioning the bot works too, as in `@SquirrelBot hello`.',
							'`..` joins two pieces of text.',
							'`reply(text)` sends one message to the channel. Returning text does the same, as in `return "Hi!"`.',
							'`author` is the member who ran the command. It has `author.name`, `author.displayName`, `author.id`, and `author.roleIds`.',
							'`guild` is the server. It has `guild.name` and `guild.id`. `channelId` and `prefix` are there too.'
						]
					}
				]
			},
			{
				id: 'commands-arguments',
				title: 'Arguments',
				body: [
					'Arguments are the words after the command name. `args[1]` is the first word and `args[2]` is the second. `argsText` holds all of them as one piece of text.',
					{
						lang: 'lua',
						code: `-- !roll 20 picks a number from 1 to 20. !roll on its own uses 6.
local sides = tonumber(args[1]) or 6

if sides < 2 or sides > 1000 then
  reply("Pick a number from 2 to 1000.")
else
  reply(author.displayName .. " rolled " .. math.random(sides) .. "!")
end`
					},
					'An argument is always text. `tonumber` turns it into a number, and `or 6` is used when there is no number.'
				]
			},
			{
				id: 'commands-embeds',
				title: 'Embeds',
				body: [
					'Give `reply` a table in place of text to send an embed.',
					{
						lang: 'lua',
						code: `-- !rules
reply({
  title = "Server Rules",
  description = "Three rules, all short.",
  color = "#5865F2",
  fields = {
    { name = "1. Be kind", value = "No insults or slurs." },
    { name = "2. Stay on topic", value = "Pick the right channel." },
    { name = "3. No spam", value = "That includes DMs." },
  },
  footer = "Questions? Ask a moderator.",
})`
					},
					{
						items: [
							'An embed can have `title`, `description`, `url`, `color`, `footer`, `author`, `image`, `thumbnail`, `timestamp`, and up to 25 `fields`. Add `inline = true` to a field to put it beside the next one.',
							'`image`, `thumbnail`, and `url` take a link. `timestamp = true` shows the current time.'
						]
					},
					'To send text and an embed together, use `content` and `embed`. For up to 10 embeds, use `embeds` with a list.',
					{
						lang: 'lua',
						code: `reply({
  content = "Movie night is on!",
  embed = {
    title = "Friday at 8 PM",
    description = "Vote for a film in the movies channel.",
  },
})`
					}
				]
			},
			{
				id: 'commands-liquid',
				title: 'Liquid Templates',
				body: [
					'Liquid fills blanks in a piece of text, so you do not have to join it with `..`. Put the text between `[[` and `]]`, and pass it to `liquid`.',
					{
						lang: 'lua',
						code: `-- !intro chess
reply(liquid([[
Hi {{ author.display_name }}, welcome to {{ guild.name }}!
{% if args == "" %}What do you play? Try {{ prefix }}intro chess
{% else %}So you play {{ args | capitalize }}. Nice!
{% endif %}]]))`
					},
					'When Ada types `!intro chess` in a server called Canopy, the bot answers:',
					{
						lang: 'text',
						code: `Hi Ada, welcome to Canopy!
So you play Chess. Nice!`
					},
					{
						items: [
							'`{{ }}` prints a value. `{% %}` holds logic, such as `if` and `else`.',
							'`|` changes a value before it is printed. `capitalize`, `upcase`, and `downcase` are three of these filters.',
							'A template can use `author.name`, `author.display_name`, `author.id`, `args`, `guild.name`, and `prefix`. Any other name makes the command fail.',
							'Some names differ from Lua. In Liquid it is `author.display_name`, and `args` is the whole text.'
						]
					}
				]
			},
			{
				id: 'commands-dms',
				title: 'Mentions and DMs',
				body: [
					'`mentions` lists the members the message mentioned. Each has `id`, `name`, and `displayName`. Bots are left out.',
					{
						lang: 'lua',
						code: `-- !hug @Birch
local friend = mentions[1]

if friend then
  reply(author.displayName .. " hugs " .. friend.displayName .. "!")
  dm(author.displayName .. " sent you a hug!", friend.id)
else
  reply("Mention someone to hug, like " .. prefix .. "hug @Birch")
end`
					},
					{
						items: [
							'`dm(text)` messages the member who ran the command. `dm(text, friend.id)` messages a member the command mentioned, and nobody else.',
							'`dm` takes an embed table too. Each member gets one DM, up to 5 per run.',
							'Mentions in a reply are not pinged.'
						]
					}
				]
			},
			{
				id: 'commands-roles',
				title: 'Roles and Reactions',
				body: [
					'Pick the role under Roles this command may change before you save. A script can only change the roles picked there.',
					{
						lang: 'lua',
						code: `-- !gamer gives the role. !gamer off takes it away.
if args[1] == "off" then
  removeRole("Gamer")
  react("👋")
else
  addRole("Gamer")
  react("✅")
end`
					},
					{
						items: [
							'`addRole` and `removeRole` change the member who ran the command. They take a role name or id.',
							'`react(emoji)` adds a reaction to the message that ran the command. `delete()` deletes that message.'
						]
					}
				]
			},
			{
				id: 'commands-timers',
				title: 'Reminders and Timers',
				body: [
					'`remind(wait, text)` sends the member one DM after a wait.',
					{
						lang: 'lua',
						code: `-- !remindme 2h Take out the trash
local wait = args[1]
local note = table.concat(args, " ", 2)

if note == "" then
  reply("Try " .. prefix .. "remindme 2h Take out the trash")
else
  remind(wait, note)
  reply("Okay, I'll DM you in " .. wait .. ".")
end`
					},
					'`every(wait, text)` repeats until it is stopped. `stopTimers()` stops that member\'s timers for the command, and `timers` says how many they have running.',
					{
						lang: 'lua',
						code: `-- !drinkwater starts reminders. !drinkwater stop ends them.
if args[1] == "stop" then
  stopTimers()
  reply("Okay, no more reminders.")
elseif timers > 0 then
  reply("Already on. Use " .. prefix .. "drinkwater stop to end it.")
else
  every("1h", "Time to drink some water!")
  reply("I'll DM you every hour. Use " .. prefix .. "drinkwater stop to end it.")
end`
					},
					{
						items: [
							'Write a wait as `30m`, `2h`, `1d`, or `1d12h`. `remind` waits at least 1 minute and `every` at least 5.',
							'Both take an embed table too. A command can start one timer each time it runs.',
							'Timers only DM the member who started them. A member can run up to 10 timers in a server.',
							'A timer ends when its member leaves or turns off DMs, when the command is deleted, or when someone presses Stop Timers on the Commands page.'
						]
					}
				]
			},
			{
				id: 'commands-limits',
				title: 'Limits',
				body: [
					{
						items: [
							'A script stops after 200 ms or when it uses too much memory, and the command reports that it failed.',
							'A script can call `reply`, `react`, and `delete` once each, and change up to 5 roles.',
							'Text in a reply or DM can be up to 1,500 characters.',
							'Start your own variables with `local`. Without it, the command fails.',
							'An older command that is plain text still sends that text until it is saved again.'
						]
					}
				]
			},
			{
				id: 'commands-assistant',
				title: 'Script Assistant',
				body: [
					'The Commands page has a chat that writes command scripts for you. Describe what the command should do, and it answers with a script and a short note on how to use it.',
					{
						items: [
							'Pick a model: Qwen3.5 397B gives the best results, DeepSeek V4.1 Flash is faster, and gpt-oss 120B is a middle ground.',
							'The assistant sees the script in the editor, the server prefix, and the roles selected for the command, so it can change what you already have.',
							'SquirrelBot checks every script it suggests before you see it. It flags Lua newer than 5.1, functions or variables that do not exist in commands, and Liquid that would not fill in. When the check finds something, the assistant gets one try to fix it.',
							'Use this script puts a suggestion in the script editor below the chat. Nothing is saved until you save the command. Use & save does both in one step; when the command has no name yet, it opens the editor so you can name it first.',
							'Edit on a saved command opens it in the assistant for troubleshooting. You see the checker\'s report and a test run in the sandbox, and you can test with arguments, such as `20` or a mention. Find and fix the problem asks the assistant to repair it. A test run never sends anything to Discord.',
							'The meter in the assistant\'s header shows how much of the model\'s context the chat uses. Compact chat, in the ⋯ menu, replaces a long chat with short notes and the latest script, so answers stay fast. New chat is there too.',
							'The chat stays in this browser tab and is not saved by SquirrelBot. Each server can send 30 requests every 10 minutes.',
							'The assistant only appears when the bot\'s operator sets `COMMAND_AI_API_KEY`. Without it, the script editor opens by itself so you can write scripts by hand.'
						]
					},
				]
			}
		]
	},
	{
		slug: 'run-it-yourself',
		title: 'Run It Yourself',
		intro: 'Host your own copy of the bot, or help build it.',
		functions: [
			{
				id: 'self-hosting',
				title: 'Self-Hosting',
				body: [
					'The repository is github.com/BoxingOctopusCreative/SquirrelBot. One process holds the Discord gateway, the dashboard, and the scheduler. Postgres stores server settings, cases, and sessions.',
					{
						items: [
							'Create an application and a bot in the Discord developer portal.',
							'Turn on the Server Members Intent and the Message Content Intent.',
							'The redirect is your dashboard address with `/auth/discord/callback` on the end. That address is `PUBLIC_URL` below.',
							'Put the bot\'s role above every role it assigns.'
						]
					},
					{ heading: 'Docker', id: 'self-host-docker' },
					'Docker runs the published image. The dashboard listens on port 8080.',
					{
						items: ['Point `DATABASE_URL` at a Postgres you already run.']
					},
					{
						lang: 'shell',
						code: `docker run --rm -p 8080:8080 \\
  -e DATABASE_URL='postgres://squirrelbot:PASSWORD@db.example.com:5432/squirrelbot?sslmode=require' \\
  -e DISCORD_TOKEN=TOKEN \\
  -e DISCORD_CLIENT_ID=CLIENT_ID \\
  -e DISCORD_CLIENT_SECRET=CLIENT_SECRET \\
  -e SESSION_SECRET=AT_LEAST_32_RANDOM_CHARACTERS \\
  -e PUBLIC_URL=http://localhost:8080 \\
  ghcr.io/boxingoctopuscreative/squirrelbot:latest`
					},
					{ heading: 'Docker Compose', id: 'self-host-compose' },
					'Docker Compose starts Postgres and the bot together.',
					{
						items: [
							'Copy the example environment file.',
							'Set `PUBLIC_URL` to `http://localhost:8080`.',
							'Fill in the bot token, the OAuth client id, the OAuth client secret, and a session secret of at least 32 characters.',
							'Save the file below as `docker-compose.yml`.',
							'From the repository root, run `docker compose up --build`.'
						]
					},
					{
						lang: 'yaml',
						code: `services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: squirrelbot
      POSTGRES_PASSWORD: squirrelbot
      POSTGRES_DB: squirrelbot
    volumes:
      - pg:/var/lib/postgresql/data
  squirrelbot:
    build: .
    env_file: .env
    environment:
      DATABASE_URL: postgres://squirrelbot:squirrelbot@postgres:5432/squirrelbot?sslmode=disable
      WEB_DIR: /web/build
      HTTP_ADDR: ":8080"
    ports:
      - "8080:8080"
    depends_on:
      - postgres
volumes:
  pg:`
					},
					{ heading: 'Kubernetes (via Helm)', id: 'self-host-kubernetes' },
					'Helm installs the chart from the repository.',
					{
						items: [
							'This example starts Postgres in the cluster.',
							'For a database you already run, leave `postgres.bundled` off and set `secrets.databaseUrl` instead.',
							'Leave the AI moderation key empty to keep that check off.'
						]
					},
					{
						lang: 'shell',
						code: `helm upgrade --install squirrelbot deploy/helm/squirrelbot \\
  --set publicUrl=https://mod.example.com \\
  --set postgres.bundled=true \\
  --set postgres.auth.password=PASSWORD \\
  --set secrets.discordToken=TOKEN \\
  --set secrets.discordClientId=CLIENT_ID \\
  --set secrets.discordClientSecret=CLIENT_SECRET \\
  --set secrets.sessionSecret=AT_LEAST_32_RANDOM_CHARACTERS`
					},
					{ heading: 'Kubernetes (via Flux)', id: 'self-host-flux' },
					'Flux installs the published chart from the Git repository it already watches.',
					{
						items: [
							'Copy `deploy/flux` into that repository and set `publicUrl`.',
							'Point `sourceRef` at your `GitRepository` when it is not named `flux-system`.',
							'Create a `Secret` named `squirrelbot` in the `squirrelbot` namespace before the first reconcile, with the database URL and the same Discord and session values.',
							'Leave the AI moderation key empty to keep that check off.',
							'Pin `chart.spec.version` to one release to stop automatic upgrades.'
						]
					},
					{
						lang: 'yaml',
						code: `apiVersion: source.toolkit.fluxcd.io/v1
kind: HelmRepository
metadata:
  name: squirrelbot
  namespace: flux-system
spec:
  type: oci
  interval: 30m
  url: oci://ghcr.io/boxingoctopuscreative/charts
---
apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata:
  name: squirrelbot
  namespace: squirrelbot
spec:
  interval: 10m
  chart:
    spec:
      chart: squirrelbot
      version: ">=0.1.0"
      sourceRef:
        kind: HelmRepository
        name: squirrelbot
        namespace: flux-system
      interval: 10m
  values:
    publicUrl: https://mod.example.com
    existingSecret: squirrelbot
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata:
  name: squirrelbot
  namespace: flux-system
spec:
  interval: 10m
  sourceRef:
    kind: GitRepository
    name: flux-system
  path: ./deploy/flux/squirrelbot
  prune: true`
					}
				]
			},
			{
				id: 'work-on-the-bot',
				title: 'Work on the Bot',
				body: [
					{
						text: 'SquirrelBot is open source. To change how it works, start with the',
						link: 'Developer Guide',
						href: '/developer-guide'
					},
					'It covers a local setup, how the parts fit together, and a worked example of adding a feature.'
				]
			}
		]
	}
];

export function helpHeadings(body: HelpBlock[]): { id: string; title: string }[] {
	return body.flatMap((piece) => (typeof piece === 'object' && 'heading' in piece ? [{ id: piece.id, title: piece.heading }] : []));
}

export const helpGuide: Guide = {
	title: 'Help',
	root: '/help',
	intro: 'What SquirrelBot can do on a server. It works the same on every server.',
	pages
};

/** Links to a whole group from when Help was one page. */
const oldGroups: Record<string, string> = {
	'set-server': 'server',
	'set-moderation': 'moderation',
	'set-members': 'members',
	'set-community': 'community',
	'set-run': 'run-it-yourself'
};

/** Where a heading on the old single page is now, so links people saved or shared still work. */
export function movedHelpHref(id: string): string | undefined {
	if (Object.hasOwn(oldGroups, id)) return guideHref(helpGuide, oldGroups[id]);
	const page = pages.find((item) =>
		item.functions.some((section) => section.id === id || helpHeadings(section.body).some((heading) => heading.id === id))
	);
	return page && `${guideHref(helpGuide, page.slug)}#${id}`;
}
