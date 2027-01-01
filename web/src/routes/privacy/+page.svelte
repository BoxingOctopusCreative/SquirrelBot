<script lang="ts">
	import Legal from '#lib/Legal.svelte';
</script>

<Legal title="Privacy Policy" intro="Effective December 25, 2026. Boxing Octopus publishes SquirrelBot. These pages cover the dashboard and bot at this site.">
	<p>This policy describes the information SquirrelBot handles when you sign in to the dashboard or when the bot is used on a Discord server. Boxing Octopus publishes SquirrelBot. <a href="https://discord.com/privacy">Discord's privacy policy</a> covers your Discord account itself.</p>

	<h2>Signing In</h2>
	<p>Sign-in uses Discord OAuth with the <code>identify</code> and <code>guilds</code> scopes. Adding the bot also asks Discord for permission to install it. We receive your Discord user id, username, and avatar, plus the servers Discord includes in that response. We do not receive your Discord password.</p>
	<p>The dashboard stores an access token and a refresh token so it can stay signed in and list your servers. Both tokens are encrypted before they are saved. A session lasts 14 days. Signing out deletes that session.</p>

	<h2>AI Agents</h2>
	<p>You can connect an AI agent, such as Claude, to SquirrelBot. It then acts as you, on the servers you can open in the dashboard. Each agent has its own Discord sign-in, so we store another pair of encrypted Discord tokens for it. We also store your Discord id, the app's name, the address it sent you back to, whether it can change settings, when you connected it, and when it was last used. The agent's own access tokens are saved only as hashes. When an agent makes a change, the operator's log records the tool, the server id, and your Discord id.</p>
	<p>What the agent reads goes to the company that runs it, and that company's privacy policy covers it. That can include server, channel, and role names, saved settings, command scripts, and announcements with the name of who wrote them. An agent can also check SquirrelBot's own panels and announcements in Discord: what they say, and how many members reacted, but not who. An agent cannot read members' messages, tickets, confessions, applications, moderation cases, or birthdays.</p>

	<h2>Cookies</h2>
	<p>The site sets three cookies, and no others. All are HttpOnly and SameSite Lax. They are marked Secure when the site is served over HTTPS.</p>
	<ul>
		<li><code>sb_oauth_state</code> lasts about 10 minutes. It checks that the Discord sign-in response matches the request that started it.</li>
		<li><code>sb_agent</code> lasts about 10 minutes. It holds the request while you connect an AI agent.</li>
		<li><code>sb_session</code> lasts up to 14 days. It is the signed-in session.</li>
	</ul>
	<p>The site does not use advertising cookies or a third-party analytics tool.</p>

	<h2>Discord Intents</h2>
	<p>The bot asks Discord for the Message Content privileged intent, plus guild, member, moderation, message, reaction, and voice state intents. Message content is used for automod, prefix commands, starboard, and delete or edit logs. Member data is used for joins, leaves, roles, timeouts, and the server application. Voice state is used only to grant voice XP while that setting is on. The bot only uses that data on servers where it is installed.</p>

	<h2>What the Bot Stores</h2>
	<p>For each server that uses the bot, the operator's database can hold:</p>
	<ul>
		<li>The server id, name, and icon, and the settings staff save.</li>
		<li>Recent messages: the text of each message members send in channels the bot can read, with the message id, the channel, the author's Discord id, and the time. The bot saves these only while the server has delete or edit logs turned on and a channel to post them in, so those logs can show what a message said. New servers have those logs turned on, so saving starts once a log channel is chosen. The text of messages from bots is not saved, and neither are attached files. These copies are deleted after 30 days, and usually sooner when the message is deleted. Turning those logs off deletes that server's copies right away.</li>
		<li>Cases: the action, the member's id and name, the moderator's id and name, the reason, the time, and a duration when there is one.</li>
		<li>Locked and archived channels: the category the channel was in, and its permissions, which can name roles and members by their Discord id. This is deleted when the channel is unlocked or unarchived.</li>
		<li>Mutes: who is muted and where, their name, who muted them, the reason, and when it ends, plus the permissions the member had in channels the bot changed. This is deleted when the mute ends and those permissions are back. The moderation case stays.</li>
		<li>Announcements staff write, including who wrote them.</li>
		<li>Temporary role grants: who received the role, who granted it, why, and when it ends.</li>
		<li>Server application status for a member, such as pending, waiting for review, cleared, or removed, with the join time, the deadline, and the channel and message id of the review post. Written answers are not stored. An age number is not stored. The server sets a minimum age, from 13 to 120, and the default is 18. A removal for an answer below that minimum is a case with the reason "Under the age requirement". A rejection is a case with the reason "Application was not approved". Approval can add or remove roles the server chose. Discord stores those role changes. A member who already holds an exempt role is not removed and is not sent for review.</li>
		<li>Confessions: the text, the author's Discord id and name, the reviewer, and whether it was approved or rejected.</li>
		<li>Support tickets: the subject, the request, who opened it, who claimed it, who closed it, the reason, the ticket channel name and purpose captured when it was opened, and a transcript of the private conversation. File names from attached files are in the transcript. The files are not saved in the database.</li>
		<li>Birthdays members choose to register: the member's Discord id and name, the month and day, and the year if they give one.</li>
		<li>Introductions: the member's Discord id, the id of the message that holds their bio, and the time. The bio itself stays in Discord.</li>
		<li>Custom commands staff save, and reminders members start with them: the member's Discord id, the reminder text, and when it is sent.</li>
		<li>Levels: a member's Discord id, display name, and XP, plus the last 100 level ups. A server-wide reset keeps one backup of those scores until the next reset. Voice state is not saved.</li>
	</ul>

	<h2>What Stays in Discord</h2>
	<p>The bot can read message text in a server where it is installed. It uses that text for automod, prefix commands, starboard, and delete or edit logs. Chatting can grant XP. XP does not save the text. The recent messages described above are saved so the logs can show them. Those logs are posted to a channel the server chose, and Discord hosts them from then on. When a server turns on AI-augmented auto-moderation, the bot sends that message's text to the moderation endpoint the operator configured. That check does not save another copy of the text.</p>
	<p>A support ticket is different. When a ticket is closed, the bot copies the messages from that ticket channel into a transcript. The channel is deleted ten seconds later. The transcript is saved so staff can read it after the channel is gone, and a copy can be posted in the transcript channel the server chose. A file attached to a ticket is read so the bot can post it in the ticket channel. On close, the bot can post a copy in the transcript channel. The file is not saved in the database.</p>
	<p>A finished server application is posted in the review channel, including the answers and the member's name. Discord hosts that message. The answers are not copied into the database. When a moderator opens the application on the dashboard, the dashboard reads the answers from that Discord message for that view only.</p>
	<p>A confession file is read so the bot can post it in Discord. The file is not saved in the database. After it is posted, Discord hosts it. The public confession does not include the author's name. Moderators can still see the author on the review post.</p>

	<h2>Who Can See It</h2>
	<p>The dashboard shows a server to people Discord says can manage that server, and to people who hold a dashboard role the server saved. Confession authors are visible to moderators. Everyone who can read the confessions channel can see an approved confession, without the author's name. A ticket transcript is visible to people who can open that server in the dashboard, to people who can read the ticket channel, and to people who can read the transcript channel. A birthday is visible to people who can open that server in the dashboard. On the day, the bot posts a birthday message in the channel the server chose. It can mention the member, and it can include their age if they gave a year. The dashboard does not show recent messages. A saved message can appear in the logging channel after it is edited or deleted. A member's level and the leaderboard are visible to people who can use slash commands in the server, and to people who can open that server in the dashboard. Discord receives what the bot posts, because the bot runs inside Discord.</p>

	<h2>How It Is Used</h2>
	<p>The information is used to run the dashboard, to carry out the moderation and server tools staff turned on, and to keep a record of those actions. It is not sold. It is not used for advertising. It is shared with Discord, with the staff of the server it belongs to, with the AI endpoints described below when they are used, with an AI agent when you connect one, and when the law requires it.</p>

	<h2>Third Parties</h2>
	<p>Discord provides account sign-in, the bot gateway, and message delivery. The operator runs the SquirrelBot process and a Postgres database that holds the records above. Hosting for that process and database is under the operator's control. When AI-augmented auto-moderation is on, message text is also sent to the moderation endpoint the operator configured. When the operator turns on the script assistant for custom commands, what staff type in that chat is sent to the AI endpoint the operator configured, along with the script, the command name, the server name, the command prefix, and the names of the selected roles. No advertising network receives this information.</p>

	<h2>How Long It Is Kept</h2>
	<p>A session lasts 14 days, or until you sign out. An AI agent's connection lasts until you disconnect it, or until it goes unused for 30 days. The sign-in cookies last about 10 minutes. Recent messages, where a server uses delete or edit logs, are kept for up to 30 days. A birthday stays until the member removes it with <code>/birthday delete</code>, or staff remove it in the dashboard. A reminder is deleted once it is sent or stopped. Confessions, including who wrote them, stay with no end date. Other server records stay so the bot can keep doing the job that server asked for. Removing the bot stops new actions and does not by itself delete rows already stored. Ask us to delete a server's records, or your session, and we will.</p>

	<h2>Your Choices</h2>
	<p>Sign out to end your dashboard session. Disconnect an AI agent on the AI Agents page of the dashboard. Signing out does not disconnect it. Use <code>/birthday delete</code> to remove your birthday. If a server has turned birthdays off, ask its staff to remove it. Ask a server's staff about a moderation case on that server. Open a request on <a href="https://github.com/BoxingOctopusCreative/SquirrelBot">github.com/BoxingOctopusCreative/SquirrelBot</a> when you want the operator to delete a session or a server's stored records.</p>

	<h2>Children</h2>
	<p>The dashboard is for people who manage a Discord server. A server application can remove a member who answers below the minimum age that server set, unless that member already holds a role the server marked exempt. A finished application is shown to moderators in the review channel. SquirrelBot does not store that answer or build a profile from it.</p>

	<h2>Contact</h2>
	<p>Questions about this policy, or a request to see or delete information, can go to <a href="https://github.com/BoxingOctopusCreative/SquirrelBot">github.com/BoxingOctopusCreative/SquirrelBot</a>. For a moderation case inside a server, the moderators of that server can see the case in the dashboard.</p>
 </Legal>
