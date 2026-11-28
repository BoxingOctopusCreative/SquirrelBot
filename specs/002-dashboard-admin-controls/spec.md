# Feature Specification: Dashboard Admin Controls

**Feature Branch**: `002-dashboard-admin-controls`

**Created**: 2026-11-28

**Status**: Draft

**Input**: User description: "Dashboard controls for emoji picking, cron purge schedules, and server navigation. Staff pick a reaction or starboard emoji from a picker or a colon shortcode. Custom timed purges use cron, with format help under the save button, and may run as often as once a minute. The top bar offers a server picker with Add a Server last, and the logo opens that server's Overview."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Pick an emoji (Priority: P1)

A staff member setting a reaction role, or the starboard emoji, can choose an emoji without remembering its exact characters. They open a picker from the right side of the emoji field, or they type a colon shortcode such as `:rofl:` or `:flag_ca:` and pick a match. The saved value is the emoji people will react with: a standard emoji character, or a server emoji written as `name:id`.

**Why this priority**: Choosing the wrong emoji, or failing to find a server emoji, is the task staff repeat most often on these two screens. The picker and the shortcode search remove that guesswork.

**Independent Test**: On Reaction Roles, open the picker, search for `rofl`, and save. The stored emoji is the rolling-on-the-floor face. Type `:flag_ca:` and the field becomes the Canada flag. Type a partial server-emoji name and choose it. The stored value is `name:id`. Repeat the same field on Starboard.

**Acceptance Scenarios**:

1. **Given** a staff member is adding a reaction role, **When** they open the emoji picker and choose an emoji, **Then** the field fills with that emoji and the picker closes.
2. **Given** the emoji field is focused, **When** they type `:rofl:` or `:flag_ca:`, **Then** the field becomes the matching emoji.
3. **Given** they type a partial shortcode such as `:joy`, **When** more than one emoji matches, **Then** a suggestion list appears and Enter or a click selects the highlighted match.
4. **Given** a closed shortcode matches exactly one emoji, **When** they finish the closing colon, **Then** the field replaces the shortcode with that emoji or with `name:id` for a server emoji.
5. **Given** the picker is open on a short screen or after the page has scrolled, **When** they look at it, **Then** the whole picker stays on screen, the emoji list shows about six rows, and the rest of the list scrolls.
6. **Given** the server has its own emoji, **When** they open the picker, **Then** those emoji appear in a section named for the server, and choosing one stores `name:id`.
7. **Given** Starboard is open, **When** they use the same picker or the same shortcode, **Then** the starboard emoji updates the same way. A blank starboard emoji still saves as the star.
8. **Given** they hover an emoji in the picker, **When** the pointer is over it, **Then** they see that emoji and its shortcode before they choose it.

---

### User Story 2 - Schedule a purge with cron (Priority: P2)

A staff member who needs a wipe time that is not one of the common intervals writes a cron schedule. The shortest schedule is once a minute. Help for the five-field format sits under the save button, separated from the form, so they can check the syntax without leaving the page.

**Why this priority**: The common intervals stay for everyday use. Custom times were a minute count with a 15-minute floor, which could not say "weekdays at 09:00" and could not run every minute.

**Independent Test**: Turn on a custom interval, enter `* * * * *`, and save. The channel is scheduled once a minute. Enter a yearly schedule and confirm the page rejects it and leaves the previous schedule unchanged.

**Acceptance Scenarios**:

1. **Given** a staff member chooses Custom for a timed purge, **When** the form is shown, **Then** they get a text box for a cron schedule instead of a minute count.
2. **Given** Custom is selected, **When** they look below Save Schedule, **Then** a horizontal rule separates a bordered help block titled "Cron Format Help" with a slightly darker background than the rest of the panel.
3. **Given** they save `* * * * *`, **When** the schedule is stored, **Then** the channel is set to run once a minute and the saved row shows that schedule.
4. **Given** a channel already has a schedule, **When** they enter an invalid cron schedule, a schedule that never runs, or a schedule that can go more than 30 days without running, **Then** the page rejects it and the saved schedule is unchanged.
5. **Given** they edit an existing custom schedule, **When** Custom is selected, **Then** the same help block appears under Update Schedule.
6. **Given** they pick a common interval such as 1 hour or 7 days, **When** they save, **Then** that preset is stored and the cron box and help stay hidden.

---

### User Story 3 - Switch servers from the top bar (Priority: P3)

A staff member who manages more than one server switches servers from the top bar instead of returning to the server list. The control that used to say "Add a Server" is now a server picker. Add a Server remains available as the last item in that menu.

**Why this priority**: The server list still exists, but moving between servers should not require leaving the page they are on and finding the server card again.

**Independent Test**: Open a server, open the server picker, choose another server, and land on that server. Open the picker again and confirm Add a Server is the last item and starts the existing install flow.

**Acceptance Scenarios**:

1. **Given** a staff member is signed in, **When** they look at the top bar, **Then** they see a server picker between the theme control and Sign Out, and they do not see a standalone Add a Server button there.
2. **Given** they are inside a server, **When** they look at the picker, **Then** it shows that server's name.
3. **Given** they open the picker, **When** the menu is shown, **Then** their servers are listed and Add a Server is the last item.
4. **Given** the menu is open, **When** they choose a server, **Then** they open that server.
5. **Given** the menu is open, **When** they choose Add a Server, **Then** they start the same install flow the old button used.
6. **Given** they are on the server list and have no server open, **When** they look at the picker, **Then** it reads "Servers" and still lists their servers with Add a Server last.

---

### User Story 4 - Open Overview from the logo (Priority: P4)

A staff member who clicks the SquirrelBot logo in the top bar lands on the current server's Overview page. The server picker already covers the trip back to the server list, so the logo is the way home for the server they are configuring.

**Why this priority**: Overview is the summary they return to after changing a setting. The logo should do that in one click.

**Independent Test**: Open any section of a server, click the logo, and confirm the heading is Overview for that same server. From the server list, click the logo and confirm it opens the first server's Overview.

**Acceptance Scenarios**:

1. **Given** a staff member is on any page of a server, **When** they click the logo, **Then** they land on that server's Overview.
2. **Given** they are on the server list and at least one server is available, **When** they click the logo, **Then** they land on the first server's Overview.
3. **Given** they have no servers yet, **When** they click the logo, **Then** they stay on the server list.

---

### Edge Cases

- A shortcode with no match leaves the typed text in place and shows that nothing matched.
- A shortcode that matches both a server emoji and a standard emoji offers both, with the exact server name first when the names are equal.
- The picker search accepts spaces and hyphens in place of underscores, so `flag ca` and `flag-ca` find `flag_ca`.
- People emoji in the picker can use a chosen skin tone. The choice is remembered on that browser.
- Emoji chosen recently are remembered on that browser and offered as a frequently used group.
- A server emoji whose image cannot be loaded still saves as `name:id`.
- Starboard still treats a blank emoji as the star. Reaction roles still require an emoji.
- A cron schedule with the wrong number of fields is rejected. The shortest accepted step is one minute, so a seconds field is not accepted.
- A cron schedule that never runs, or that can wait more than 30 days between runs, is rejected and does not replace the saved schedule.
- Hours in a cron schedule are UTC. If both the day of the month and the day of the week are set, the schedule runs when either one matches.
- An older custom purge that was saved as a minute count still shows that length and still runs on that interval until someone replaces it with cron or a preset.
- Choosing both a common interval and a cron schedule is rejected.
- A voice channel, or any channel that is not a text or announcement channel, still cannot be scheduled.
- With many servers, the picker list scrolls and Add a Server stays visible at the bottom of the menu.
- Escape closes the server picker. Choosing a server or Add a Server closes it too.
- The empty server list still explains that no servers are available and still offers the separate install action on that page.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Reaction Roles and Starboard MUST share one emoji field. The field MUST accept a standard emoji or a server emoji stored as `name:id`.
- **FR-002**: The emoji field MUST show a control on the right that opens an emoji picker. The picker MUST include search, the server's own emoji, standard emoji grouped by category, a hover preview, and a way to set a skin tone for people emoji.
- **FR-003**: The picker MUST remain fully on screen. Its emoji list MUST show about six rows and MUST scroll through the rest.
- **FR-004**: The emoji field MUST accept colon shortcodes. A finished shortcode that matches one emoji MUST replace itself with that emoji. A partial shortcode MUST show matches the staff member can choose with the keyboard or the pointer.
- **FR-005**: Shortcode search MUST treat spaces and hyphens as underscores, except where the emoji name itself uses a plus or minus.
- **FR-006**: A blank starboard emoji MUST save as the star. A reaction role MUST still require an emoji.
- **FR-007**: Timed purge presets MUST remain 1 hour, 4 hours, 12 hours, 24 hours, and 7 days.
- **FR-008**: A custom purge schedule MUST be a five-field cron expression: minute, hour, day of month, month, and day of week. Hours MUST be UTC.
- **FR-009**: The shortest custom schedule MUST be once a minute. A custom schedule MUST also run at least once every 30 days. Schedules outside those bounds, schedules that never run, and schedules that are not five fields MUST be rejected without changing the saved schedule.
- **FR-010**: When both the day of the month and the day of the week are restricted, the schedule MUST run when either field matches.
- **FR-011**: While Custom is selected, Cron Format Help MUST appear under the save or update button. A horizontal rule MUST separate it from the button. The help MUST have the heading "Cron Format Help", a border, and a slightly darker background than the panel. It MUST explain the five fields, `*`, lists, ranges, steps, the one-minute floor, the 30-day rule, UTC hours, and the either-day rule.
- **FR-012**: The top bar MUST replace the Add a Server button with a server picker. Inside a server, the picker MUST show that server's name. On the server list, it MUST read "Servers".
- **FR-013**: The picker menu MUST list the servers the staff member can open. Add a Server MUST be the last item and MUST start the existing install flow.
- **FR-014**: The logo in the top bar MUST open the current server's Overview. On the server list, it MUST open the first server's Overview. With no servers, it MUST stay on the server list.
- **FR-015**: Recent emoji and the chosen skin tone MUST persist in the browser the staff member is using. They MUST NOT change the emoji saved for the server.

### Key Entities

- **Emoji choice**: The value stored for a reaction role or the starboard. It is either one standard emoji or one server emoji as `name:id`.
- **Purge schedule**: One repeating wipe for one text or announcement channel. It is either a common interval or a cron schedule, plus the next time it should run.
- **Server picker entry**: A server the signed-in staff member may open, shown with its name and icon when one exists. Add a Server is an action on that menu, not a server.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A staff member can set a reaction emoji from the picker, or from a shortcode, in under one minute, including a server emoji.
- **SC-002**: On a laptop screen, the open emoji picker is fully visible and shows about six rows of emoji, with the remaining emoji reachable by scrolling.
- **SC-003**: Typing `:flag_ca:` or `:rofl:` fills the emoji field with the matching emoji without opening the picker.
- **SC-004**: A custom purge of once a minute can be saved. A custom purge that waits longer than 30 days, or that never runs, is rejected and the previous schedule is still the one in effect.
- **SC-005**: A staff member can switch from one server to another in a single selection from the top bar, and can still start Add a Server from the bottom of that same menu.
- **SC-006**: From any section of a server, one click on the logo returns to that server's Overview.

## Assumptions

- Staff using these controls are already signed in and allowed to manage the server.
- The common purge intervals and the rule that only text and announcement channels can be wiped stay as they are.
- Messages older than the existing purge age limit still stay. Saving or editing a schedule still does not wipe the channel by itself.
- Cron month names JAN through DEC and weekday names SUN through SAT are accepted. Sunday is both 0 and 7.
- A cron schedule of 60 minutes, such as every hour at minute 0, stays a custom schedule even though 1 hour is also a preset.
- Older custom purges that were saved as a number of minutes keep running on that interval until a staff member replaces them.
- Add a Server continues to use the current Discord install flow. The install button on the empty server list stays.
- The logo destination is Overview, not the server list. The server picker is how staff return to the list of servers.
- Recent emoji and skin tone are convenience on that browser. Another browser, or a cleared browser, starts without them.
- The star emoji remains the default when a starboard emoji is left blank.
