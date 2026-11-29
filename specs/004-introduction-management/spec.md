# Feature Specification: Introduction Management

**Feature Branch**: `004-introduction-management`

**Created**: 2026-11-29

**Status**: Draft

**Input**: User description: "Introduction Management. Users with the Bot Manager role can create a bot-managed introductions channel. The channel is for intro bios from people joining the server. Anyone but the bot is blocked from posting. The bot posts each bio on that person's behalf from a popup form. The form follows a hybrid Markdown/Liquid template entered in the admin settings. Members open the form from a button posted in the introductions channel. That button message is always the latest message in the channel: when a new intro is posted, the previous button message is removed and a new one is posted with the intro."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Post an introduction (Priority: P1)

A member who can see the introductions channel clicks the button at the bottom, fills in the popup, and submits. The bot posts their bio, written from the manager's template and their answers. The member never types in the channel. The button they clicked is removed, and a new button is the latest message.

**Why this priority**: The introductions channel exists so a new member can share a bio without being allowed to post freely. If this journey fails, the channel is only a locked room.

**Independent Test**: With introductions already on and a template saved, click the button, submit a complete form, and confirm the new bio is in the channel, the member has no message of their own, and exactly one button remains as the latest message.

**Acceptance Scenarios**:

1. **Given** introductions are on and the button is the latest message, **When** a member clicks it, **Then** a popup opens whose questions match the named blanks in the saved template.
2. **Given** the popup is open, **When** the member answers every question and submits, **Then** the bot posts one bio whose wording follows the template filled with those answers.
3. **Given** the bio was posted, **When** a member reads the channel, **Then** the previous button is gone and a new button is the latest message.
4. **Given** the member can see the channel, **When** they try to type, paste, or otherwise send their own message there, **Then** the channel does not accept it.
5. **Given** the popup is open, **When** the member closes it without submitting, **Then** nothing new is posted and the existing button stays where it is.
6. **Given** a question is left blank, or the finished bio cannot fit in one message, **When** the member submits, **Then** the form explains what to fix, nothing is posted, and the existing button stays.

---

### User Story 2 - Open an introductions channel (Priority: P2)

A manager opens the introductions settings, writes a Markdown template with Liquid blanks, names the channel, and turns the feature on. The bot creates one introductions channel, blocks everyone except itself from posting, and posts the button as the first message.

**Why this priority**: Members cannot introduce themselves until a manager has prepared the channel and the template. This is the setup that makes the first story possible.

**Independent Test**: As a manager, save a template that contains at least one blank, name the channel, and turn introductions on. Confirm the new channel exists, members cannot post in it, and its only message is the button.

**Acceptance Scenarios**:

1. **Given** a manager opens introductions settings, **When** the page is shown, **Then** they can turn the feature on or off, set the channel name, and edit the template text.
2. **Given** the template has at least one named blank and can be filled into a bio, **When** the manager turns the feature on, **Then** the bot creates one channel with the chosen name, members cannot post there, and the button is the only message.
3. **Given** the manager leaves the channel name blank, **When** they turn the feature on, **Then** the channel is named Introductions.
4. **Given** the template is empty, has no blanks, or cannot be turned into a bio, **When** the manager tries to turn the feature on or save that template, **Then** the settings explain the problem and the previous saved template and channel stay as they were.
5. **Given** a person cannot manage the bot for that server, **When** they open the server, **Then** they cannot change introductions settings.
6. **Given** introductions are on, **When** the manager turns them off, **Then** the button is removed, new submissions stop, and bios already posted stay in the channel.

---

### User Story 3 - Correct an introduction (Priority: P3)

A member who already has a bio in the channel submits the form again. The bot removes that member's earlier bio, posts the new one, and again leaves a single button as the latest message.

**Why this priority**: People mistype a bio. A second post should fix the record without letting the channel fill with duplicates, and without letting anyone but the bot post.

**Independent Test**: Submit an intro, submit a second intro for the same member with one answer changed, and confirm only the newer bio remains, other members' bios are untouched, and one button is still the latest message.

**Acceptance Scenarios**:

1. **Given** a member already has a bio in the channel, **When** they submit the form again, **Then** their earlier bio is removed and the new bio is posted.
2. **Given** other members already have bios, **When** one member submits again, **Then** only that member's earlier bio is removed.
3. **Given** the replacement was posted, **When** a member reads the channel, **Then** exactly one button message exists and it is the latest message.

---

### User Story 4 - Keep the button available (Priority: P4)

A manager can change the template for future bios, and the button comes back if it goes missing. Bios already posted keep the wording they had when they were submitted.

**Why this priority**: The channel only works while the button is present and the template matches what the manager wants next. Older bios should stay stable.

**Independent Test**: Change the template, submit one new intro, and confirm it uses the new wording while an older intro does not change. Remove the button without posting an intro, and confirm a new button appears at the bottom.

**Acceptance Scenarios**:

1. **Given** bios are already posted, **When** the manager saves a new valid template, **Then** those bios stay word for word, and the next submission uses the new template.
2. **Given** introductions are on and the button message is gone, **When** a member looks at the channel, **Then** one button is back at the bottom and no extra bio was added.
3. **Given** the introductions channel has been deleted, **When** a manager opens the settings, **Then** they can see that the channel is missing and can create it again without retyping the template.
4. **Given** two members submit at the same time, **When** both bios are accepted, **Then** both bios appear, each member still has only one bio, and exactly one button is the latest message.

---

### Edge Cases

- The manager enters a channel name that the server will not accept, or a name already in use. The feature stays off, no second channel is created, and the settings explain why.
- The bot cannot create the channel or cannot post the button. The manager sees a clear failure, and the feature does not claim to be on.
- A member who cannot see the channel never gets the form.
- A member submits answers that include blank space only. Those answers count as empty and the form refuses them.
- The same member opens the form twice and submits both. One bio remains for that member, and one button remains at the bottom.
- Introductions are turned off while a popup is open. Submitting does not post a bio.
- The template asks for personal details such as age. Those answers are part of the bio the member chose to submit. They do not replace the server's existing join question, and an answer here does not by itself remove the member.
- A bio that was posted stays after the member leaves the server.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A manager MUST be able to turn introductions on or off, set the channel name, and edit one template for that server.
- **FR-002**: The template MUST be text the manager enters in the settings. It MUST be Markdown mixed with Liquid blanks. The product MUST NOT ask the manager to upload a file.
- **FR-003**: The product MUST refuse a template that is empty, has no named blanks, or cannot be filled into a single bio, and it MUST leave the last saved template unchanged.
- **FR-004**: Turning introductions on MUST create one introductions channel for that server when one does not already exist. A blank name MUST create a channel named Introductions.
- **FR-005**: In that channel, members MUST be able to read messages and use the button. Members MUST NOT be able to post messages. The bot MUST be able to post.
- **FR-006**: While introductions are on, the channel MUST contain exactly one button message, and that message MUST be the latest message after setup and after every accepted intro.
- **FR-007**: The button MUST open a popup. The popup MUST ask one required question for each distinct named blank in the saved template, except `{{username}}`, which is the member's Discord username and MUST NOT be a question. The popup MUST NOT ask questions the template does not contain.
- **FR-008**: On a valid submission, the bot MUST post one bio that is the template filled with that member's answers and, where the template uses it, a mention of that member. Other mentions MUST stay off.
- **FR-009**: Posting a bio MUST remove the previous button message and MUST post the button again so it is the latest message.
- **FR-010**: A member MUST have at most one bio in the channel. A later accepted submission from that member MUST remove their earlier bio before the new one is posted.
- **FR-011**: Cancelling the popup, submitting an empty answer, or submitting a bio that cannot fit in one message MUST post nothing and MUST leave the current button in place.
- **FR-012**: Turning introductions off MUST remove the button and MUST stop new bios. Bios already posted MUST remain.
- **FR-013**: Changing the template MUST affect only later submissions. Bios already posted MUST keep their original wording.
- **FR-014**: If the button is missing while introductions are on, the product MUST restore one button at the bottom of the channel without adding a bio.
- **FR-015**: If the managed channel is deleted, a manager MUST be able to see that it is missing and create it again from the saved template.
- **FR-016**: Only a person who can manage the bot for that server MUST be able to view or change these settings. This feature relies on Principle IV, Least Privilege.
- **FR-017**: The server MUST have at most one managed introductions channel.
- **FR-018**: An answer collected by this form MUST NOT be treated as the server's join question, and MUST NOT by itself remove the member.

### Key Entities

- **Introductions setting**: Whether introductions are on, the channel name, the template text, and which channel is the managed one. One setting per server.
- **Template**: The manager's Markdown and Liquid text. Its named blanks are the popup questions. A blank is one line unless it uses the `multiline` filter, which does not change the posted bio. Filling those blanks produces the bio.
- **Introduction**: One member's current bio: who submitted it, the answers, the posted wording, and when it was posted. A member has at most one.
- **Button message**: The single prompt at the bottom of the channel that opens the popup. There is at most one, and only while introductions are on.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A manager who already knows the template text can turn introductions on and see the locked channel with its button in under 5 minutes.
- **SC-002**: A member can open the form, submit a complete bio, and see that bio in the channel in under 3 minutes, without sending a message of their own.
- **SC-003**: In a run of 20 accepted intros from 20 members, all 20 bios are present, none of those members has a second bio, and the channel ends with exactly one button as the latest message.
- **SC-004**: When two of those submissions happen at the same time, both bios are still present and the channel still ends with exactly one button as the latest message.
- **SC-005**: When 10 members try to post their own messages in the channel, none of those messages appear.
- **SC-006**: After a template change, the next intro matches the new template and the previous intros still match the wording they had before the change.

## Assumptions

- A manager is someone who can already manage the bot for that server: they have Manage Server, or they hold a role saved for dashboard access. The request's "Bot Manager role" means that existing access, not a new role.
- Any member who can see the channel may submit. The feature does not check how recently they joined. The button in the channel is the only way to open the form.
- The posted message is the filled template and nothing else. The template is how readers see who the person is. The bot is the sender, because members are not allowed to post.
- The button label is "Introduce yourself" and is not a separate setting.
- A member who submits again is correcting their intro. The new bio replaces the old one. The channel is not a history of every attempt.
- Turning the feature off leaves the channel and the bios in place. It removes the button and refuses new submissions.
- The template is pasted or typed into one settings field. It is not uploaded as a file. Loops and conditions are allowed only when the product can still tell which blanks the member must answer. A template that does not make those blanks clear is rejected.
- Personal questions are whatever the manager puts in the template. Submitting them publishes them to everyone who can read the channel. The existing join question, including removal of a member who answers under 18, is unchanged.
- Approving an intro before it appears, editing someone else's intro from the dashboard, and running more than one introductions channel are out of scope.
