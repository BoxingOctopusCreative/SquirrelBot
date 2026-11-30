# Feature Specification: Bot Help Page

**Feature Branch**: `005-bot-help-page`

**Created**: 2026-11-29

**Status**: Draft

**Input**: User description: "You are going to develop a help page for the bot. The page will include a table of contents that has headings for each major set of bot functions"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Find a function from the contents (Priority: P1)

A member or a moderator opens the help page and sees a table of contents. The contents list four major sets: Server, Moderation, Members, and Community. Under each set, the contents list that set's functions. The reader chooses a function, and the page moves to that heading. The section explains what the function is for, who can use it, and the main actions.

**Why this priority**: The page exists so a person can find one function without reading every other function first. A contents list that does not jump, or a heading with no explanation, does not do that job.

**Independent Test**: Open the help page directly. Confirm the contents list the four sets and every function in the catalog below, in that order. Activate each contents entry and confirm the matching heading is in view. Read one member function and one staff function and confirm each section states the purpose, who can use it, and the main actions.

**Acceptance Scenarios**:

1. **Given** the help page is open, **When** a reader looks at the top of the page, **Then** a table of contents lists Server, Moderation, Members, and Community, in that order, and lists each function under its set.
2. **Given** the contents are visible, **When** the reader activates Confessions, **Then** the Confessions heading is in view and the section explains anonymous confessions.
3. **Given** the contents are visible, **When** the reader activates Moderation, **Then** the Moderation heading is in view and the section explains warnings, kicks, bans, timeouts, cases, a one-time cleanup, and slowmode.
4. **Given** a function section is in view, **When** the reader reads it, **Then** they can tell whether any member, a moderator, or someone who can manage the bot is allowed to use it.
5. **Given** the page is open, **When** the reader compares the contents with the function sections, **Then** every contents entry has a heading with the same words, and every heading in the catalog appears in the contents.
6. **Given** the page is open, **When** the reader reads Commands, **Then** the section explains prefix commands, and `/warn`, `/rank`, and the other commands stay in the function sections they belong to.
7. **Given** the page is open, **When** the reader looks for an Overview heading, **Then** the page has none.
8. **Given** the page is open, **When** the reader looks for a bot token, a client secret, a session secret, or an install permission number, **Then** none of those appear, and opening the page does not change who can use a function.

---

### User Story 2 - Open the same page from anywhere (Priority: P2)

A person who has not signed in, and a person who is already managing a server, both reach the same help page. A link to one heading opens the page with that heading in view, so the link can be shared.

**Why this priority**: The catalog describes the bot, not one server's current settings. People need to find it before they sign in, and staff need to find it while they are in the dashboard. A second, different copy would drift.

**Independent Test**: While signed out, open Help from the home page and from the same area as Terms of Service and Privacy Policy. While signed in on a server, open Help from the dashboard. Open a shared link to Starboard. All four land on the same page, and the shared link shows the Starboard heading.

**Acceptance Scenarios**:

1. **Given** a person is signed out, **When** they open the home page, **Then** they can open Help without signing in.
2. **Given** a person is signed out, **When** they look where Terms of Service and Privacy Policy are linked, **Then** Help is linked there too.
3. **Given** a person is signed in and viewing a server, **When** they open Help, **Then** they see the same page a signed-out reader sees, with the same sets and the same wording.
4. **Given** a link points at the Levels heading, **When** someone opens that link, **Then** the page loads with the Levels heading in view.
5. **Given** a link points at a heading the page does not have, **When** someone opens that link, **Then** the page loads at the top, the contents work, and no error replaces the page.
6. **Given** Timed Channel Purge settings already show the schedule-format hint, **When** a manager opens Help and returns to those settings, **Then** the hint is still there.

---

### User Story 3 - Use the contents while reading (Priority: P3)

On a wide screen, the contents stay available while the reader moves down the page, and they show which section is in view. On a narrow screen, the contents come first, every entry can be used, and the reader does not have to scroll sideways.

**Why this priority**: The page is long. A contents list that disappears, or a page that only works on a wide screen, makes the first story fail for many readers.

**Independent Test**: On a wide window, scroll from Server Profile to Commands and confirm the contents stay available and mark the section in view. On a phone-width window, activate Support Tickets from the contents and confirm the heading is in view without sideways scrolling.

**Acceptance Scenarios**:

1. **Given** a wide window, **When** the reader scrolls to a later function, **Then** the contents are still available and indicate the section in view.
2. **Given** a phone-width window, **When** the page loads, **Then** the contents appear before the function sections and each entry can be activated.
3. **Given** a phone-width window, **When** the reader moves from the first heading to the last, **Then** the page does not require sideways scrolling.

---

### Edge Cases

- A server has a function turned off. The help page still describes that function. The page is about what the bot can do, not about one server's saved settings.
- Two readers open the page at the same time, one signed out and one signed in. Both see the same sets, functions, and wording.
- The reader activates a contents entry near the bottom of a short window. The heading comes into view, and the contents entry for that heading is the one marked current on a wide screen.
- The reader opens Help from a server dashboard, then switches servers. The help page does not change, because it is not tied to a server.
- A later feature adds a new bot function. That feature is incomplete until this page has a heading for it and the contents list that heading. This page does not invent a function the bot does not have.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The product MUST offer one help page that describes the bot's functions. The page MUST be the same for every server and for a person who is signed out.
- **FR-002**: The page MUST begin with a table of contents, before the function sections.
- **FR-003**: The contents MUST list four major sets, in this order: Server, Moderation, Members, Community. Each set MUST have a heading with that name.
- **FR-004**: Under each set, the contents MUST list that set's functions in the catalog order below. Each function MUST have a heading with the same words as its contents entry.
- **FR-005**: Activating a contents entry MUST bring the matching heading into view.
- **FR-006**: Each function section MUST say what the function is for, who can use it, and the main actions. Command names and button names MUST be the names people already see in the server.
- **FR-007**: Commands that belong to a function MUST be explained in that function's section. The Commands section MUST explain custom prefix commands only.
- **FR-008**: A person MUST be able to read the whole page without signing in.
- **FR-009**: Help MUST be linked from the signed-out home page and from the same places Terms of Service and Privacy Policy are linked, including while someone is using the dashboard. Each of those links MUST open this page.
- **FR-010**: A shared link to a heading on the page MUST open the page with that heading in view. A shared link to a heading that is not on the page MUST open the top of the page.
- **FR-011**: On a phone-width screen, the contents MUST appear before the sections, every contents entry MUST be usable, and reading the page MUST NOT require sideways scrolling.
- **FR-012**: On a wide screen, the contents MUST stay available while the reader moves through the page, and the contents MUST show which section is in view.
- **FR-013**: The page MUST describe who can use each function. It MUST leave access unchanged. It MUST omit the bot token, the client secret, the session secret, and any install permission number.
- **FR-014**: The page MUST include every function in the catalog and MUST NOT include a function outside the catalog. Overview is a dashboard home, not a function, and MUST NOT be a heading on this page.
- **FR-015**: Short hints already shown on a settings screen MUST stay on that screen. This page does not replace them.

### Function catalog

Audiences below use these meanings:

- **Any member** means a person in the server.
- **A moderator** means the server's mod role, the server's admin role, or someone allowed to moderate members.
- **Someone who can manage the bot** means someone with Manage Server, or a role saved under Dashboard Access, unless a function below names a tighter rule.

**Server**

- **Server Profile**: A server can give the bot its own display name and picture. Members of that server see those instead of the application name and picture. The bot's username stays the same on every server. Someone who can manage the bot changes this in the dashboard.
- **Dashboard Access**: Signing in uses Discord. A person can open a server in the dashboard when they have Manage Server, or a role someone with Manage Server saved for access. From the dashboard they can add the bot to another server they manage. The page names this path and does not include an install permission number.

**Moderation**

- **Moderation**: A moderator can warn, kick, ban, or time out a member, and can end a timeout. Each of those actions records a case that names the action, the member, who did it, and the reason. A moderator can look up a member's recent cases. A moderator, or someone allowed to manage messages, can delete up to 100 recent messages in a channel. Messages older than 14 days are left in place. Someone allowed to manage channels, or the admin role, can set how slowly people may talk in a channel. Zero turns that limit off. The commands are `/warn`, `/kick`, `/ban`, `/timeout`, `/untimeout`, `/cases`, `/purge`, and `/slowmode`.
- **Automod**: The bot can delete invites, repeated messages, mention piles, walls of caps, and blocked words. Someone who can manage the bot chooses those rules in the dashboard.
- **Timed Channel Purge**: A channel can be cleared on a schedule. Someone who can manage the bot sets that schedule in the dashboard. This is separate from `/purge`, which deletes recent messages once.
- **Logging**: The bot can record message and member events. A logging channel created from the dashboard is hidden from members. Someone who can manage the bot chooses where those records go.
- **Admin Firecall Access**: A moderator can lend an allowed role for a set time, end that access early, or see who currently has it. The role must be on the server's allowlist. The access ends when the time ends. The commands are `/escalate`, `/deescalate`, and `/escalations`.

**Members**

- **Welcome**: The bot can post a welcome message, post a leave message, and assign an automatic role. Welcome is also where the prefix for custom commands is set. The default prefix is `!`. Someone who can manage the bot changes these in the dashboard.
- **Introductions**: Members can submit a bio from a button in the introductions channel. The button label is Introduce yourself. The bot posts the bio from the manager's template. Members cannot type in that channel. The button stays the latest message. Someone who can manage the bot turns this on and edits the template.
- **Server Application**: A new member answers a questionnaire before a deadline. The first question is always "What is your age?". An answer under 18 removes them immediately. Finishing the questionnaire clears the deadline. A removed member gets a direct message, an optional warning, and a case. The case does not include the answer. A moderator can check the deadline or post the application message with `/gate`. Someone who can manage the bot edits the questionnaire in the dashboard.

**Community**

- **Announcements**: A moderator, or someone who can manage the bot, can post an announcement now or schedule it, with an optional role mention. Saved templates fill in the server name and the author. Other values are supplied when the template is used. The command is `/announce`.
- **Reaction Roles**: The bot posts one message in a channel someone who can manage the bot picks. Adding a reaction grants the role. Removing the reaction removes the role. The role can be a new one or one that already exists.
- **Starboard**: The bot reposts a message after enough reactions of an emoji a manager picks. The default emoji is a star and the default count is 3. A member's reaction on their own message does not count unless the server allows it. Images from age-restricted channels stay out unless that is turned on. Channels on the ignore list are skipped, and the starboard channel itself is never the source of a post.
- **Levels**: Chat awards 15 to 25 points per message, at most once a minute. Level 1 is 100 points, level 2 is 255 points, and level 10 is 4,675 points. Voice points are awarded once a minute, and only while two people are in the channel. Deafened members and the AFK channel do not earn them. A server can skip channels and roles, post a level-up message, and grant a role at a level. Any member can check a rank or the leaderboard with `/rank` and `/leaderboard` while levels are on. Changing scores, resetting them, restoring a backup, or listing recent level-ups requires someone who can manage the server, or the admin role, and uses `/level`.
- **Confessions**: Any member can submit a confession with `/confession`, or with the Submit a Confession button on an approved post. The submission can include text and an optional file. It goes to a review channel and tags the mod role. Moderators approve or reject it. An approved confession is posted without the author's name. A review channel created from the dashboard is hidden from members. A moderator chooses the review channel with `/confession-review` and the public channel with `/confession-channel`.
- **Support Tickets**: A panel in a chosen channel asks the member for a subject and what they need, then opens a private channel for that member and the support role. The mod role and the admin role can manage tickets too. Staff claim a ticket, then close it with a reason. Closing saves a transcript in the dashboard, posts a copy in the transcript channel, and deletes the ticket channel ten seconds later. Reopen before then puts the ticket back. Someone who can manage the bot posts the panel and chooses the roles and channels.
- **Commands**: Custom commands use the prefix from Welcome. The default prefix is `!`. A saved command can reply, fill in the author's name, the author's id, the author's display name, the arguments, the server name, and the prefix, react to the invoking message, delete that message, and add or remove roles an admin allowed for that command. An older command that is plain text still sends that text until it is saved again. Someone who can manage the bot edits these commands. This section does not repeat `/warn`, `/rank`, or the other commands already covered above.

### Key Entities

- **Help page**: The single public explanation of the bot's functions. It is not stored per server and it is not edited by a server's staff.
- **Major set**: One of Server, Moderation, Members, or Community. A set has a heading and a group of functions.
- **Function section**: One function's heading plus the purpose, the audience, and the main actions. The catalog above is the full list.
- **Contents entry**: One line in the table of contents. It uses the same words as a major-set heading or a function heading, and it moves the page to that heading.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A reader who has the page open can bring any of the 17 function headings into view from the contents in one action, in under 15 seconds.
- **SC-002**: The contents list exactly 4 major sets and exactly 17 functions, with no missing entry and no extra entry.
- **SC-003**: In a review of all 17 function sections, each section states the purpose, the audience, and the main actions, and those statements match the catalog.
- **SC-004**: A signed-out reader can open the page from the home page in one action and read every section.
- **SC-005**: A shared link to each of the 17 function headings opens with that heading in view.
- **SC-006**: On a phone-width screen, a reader can reach the contents and the last heading without sideways scrolling.

## Assumptions

- The help page is a public page, in the same family as Terms of Service and Privacy Policy. A command inside Discord that prints help is out of scope.
- Staff cannot edit this page per server. Per-server help text, search, translations, screenshots, and videos are out of scope.
- The page explains what the bot does for members and for staff. Operator setup, including tokens, hosting, and install permission numbers, stays out of this page.
- "Major set" means the four groups the dashboard already uses: Server, Moderation, Members, and Community. Each function inside those groups has its own heading, and the contents list both the sets and the functions.
- The catalog matches the bot as it works today. A future function is added by updating this catalog and this page together.
- Command names, button labels, defaults, and audiences in the catalog are the current product behavior. This page describes them. It does not change who may warn, escalate, review a confession, or open the dashboard. Principle IV, Least Privilege, stays as it is. Principle III, A Case for Every Punishment, stays as it is: the page says a punishment records a case, and the age-gate case still omits the answer.
- Existing hints on settings screens, including the schedule-format hint on Timed Channel Purge, stay where they are.
- The page is in English, matching the rest of the product.
