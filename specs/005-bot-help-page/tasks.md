---

description: "Task list for the bot help page"
---

# Tasks: Bot Help Page

**Input**: Design documents from `/specs/005-bot-help-page/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: Included. The plan and quickstart require the Playwright checks in `web/e2e/dashboard.spec.ts`. No Go tests.

**Organization**: Tasks are grouped by user story so each story can be tested on its own.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)

## Phase 1: Setup

**Purpose**: Confirm the existing dashboard. No new package and no Go change.

- [X] T001 Confirm SvelteKit, adapter-static, and Playwright stay the dashboard stack in `web/package.json`, and that `go.mod` and `internal/` stay unchanged

## Phase 2: Foundational

**Purpose**: The catalog every story renders. No story starts until this exists.

- [X] T002 Add the four sets and seventeen functions in `web/src/lib/help.ts`. Cite `data-model.md` `Help page.Sets` (four sets in that order), `Major set.id`, `Major set.title`, and `Major set.functions` (counts 2, 5, 3, and 7), and `Function section.id`, `Function section.title`, and `Function section.body` (paragraphs from the spec catalog, including the Commands and Levels split)

**Checkpoint**: The module exports the catalog. The page does not exist yet.

## Phase 3: User Story 1 - Find a function from the contents (Priority: P1) MVP

**Goal**: A reader opens `/help`, sees the contents, jumps to a heading, and reads what that function is for, who can use it, and the main actions.

**Independent Test**: Open `/help` directly. The contents list four sets and every function. Activating each entry brings that heading into view. Moderation names `/warn` and `/purge`. Levels names `/rank`. Commands names the `!` prefix and does not name `/warn`.

### Tests for User Story 1

- [X] T003 [US1] Add the failing `/help` checks for headings, secrets, and contents activation in `web/e2e/dashboard.spec.ts` per `specs/005-bot-help-page/quickstart.md` items 2 through 5

### Implementation for User Story 1

- [X] T004 [P] [US1] Add an optional intro prop to `web/src/lib/Legal.svelte` that replaces the effective-date paragraph when set. `/terms` and `/privacy` pass nothing
- [X] T005 [P] [US1] Skip the `main h1` focus in `web/src/routes/+layout.svelte` when the URL has a hash, per `specs/005-bot-help-page/contracts/help-page.md`
- [X] T006 [US1] Render `/help` from `web/src/lib/help.ts` in `web/src/routes/help/+page.svelte`. Cite `data-model.md` `Help page.Title` (h1 and document title), `Help page.Intro` (the paragraph passed into `Legal.svelte`), `Help page.Sets` (one section per set), `Contents entry.Text` (link text equals the title), and `Contents entry.Href` (`#` plus the id). Follow `specs/005-bot-help-page/contracts/help-page.md` Contents and Sections

**Checkpoint**: `/help` works when opened directly. Discovery links and the wide-screen contents are not required yet.

## Phase 4: User Story 2 - Open the same page from anywhere (Priority: P2)

**Goal**: Signed-out and signed-in readers reach the same `/help`, and a shared heading link opens on that heading.

**Independent Test**: From the home page, from `/terms`, and from a signed-in server screen, open Help and land on `/help` with no guild id. A cold load of `/help#starboard` shows Starboard. A cold load of `/help#not-a-heading` stays at the top.

### Tests for User Story 2

- [X] T007 [US2] Add the failing home, legal-nav, hash, unknown-hash, and signed-in footer checks in `web/e2e/dashboard.spec.ts` per `specs/005-bot-help-page/quickstart.md`

### Implementation for User Story 2

- [X] T008 [P] [US2] Add the Help link beside Terms of Service and Privacy Policy in `web/src/routes/+page.svelte` per `specs/005-bot-help-page/contracts/help-page.md`
- [X] T009 [P] [US2] Add the same Help link to the dashboard footer in `web/src/routes/app/+layout.svelte`
- [X] T010 [P] [US2] Add Help to the header nav and set that nav's accessible name to `Site pages` in `web/src/lib/Legal.svelte`
- [X] T011 [P] [US2] On mount, scroll to a catalog hash and focus that heading in `web/src/routes/help/+page.svelte`. A hash that is not in the catalog leaves the page at the top

**Checkpoint**: Every Help link opens the same page, and a shared function link survives a fresh load.

## Phase 5: User Story 3 - Use the contents while reading (Priority: P3)

**Goal**: On a wide screen the contents stay available and mark the section in view. On a narrow screen the contents come first and the page does not scroll sideways.

**Independent Test**: At 1280 by 800, scroll to Commands and see the contents still in the viewport, with `aria-current="true"` on the heading nearest the top. At 390 by 844, the contents sit above the first set, Support Tickets can be activated, and the page does not scroll sideways.

### Tests for User Story 3

- [X] T012 [US3] Add the failing narrow and wide viewport checks in `web/e2e/dashboard.spec.ts` per `specs/005-bot-help-page/quickstart.md`

### Implementation for User Story 3

- [X] T013 [P] [US3] Stack the contents above the sections below 768px, and make the contents sticky at 768px and wider, in `web/src/app.css`. Add `scroll-margin-top` on the help headings
- [X] T014 [P] [US3] Mark the contents link for the heading nearest the top in `web/src/routes/help/+page.svelte`. Cite `data-model.md` `Contents entry.Current` (`aria-current="true"` on that one link, omitted on the others)

**Checkpoint**: All three stories work. The narrow page and the wide page use the same catalog.

## Phase 6: Polish

**Purpose**: Run the quickstart and confirm the files this feature leaves alone.

- [X] T015 Run `specs/005-bot-help-page/quickstart.md`, including `npm --prefix web run e2e`. Confirm `web/src/routes/app/[guildId]/purges/+page.svelte` still has the schedule-format hint and that no file under `internal/` changed

## Dependencies & Execution Order

### Phase Dependencies

- Setup has no dependencies.
- Foundational blocks every story. T002 is the catalog.
- User Story 1 starts after T002. User Stories 2 and 3 start after User Story 1, because they edit the page User Story 1 creates.
- Polish runs after the story you intend to ship. The full quickstart needs all three stories.

### User Story Dependencies

- **User Story 1 (P1)**: Depends on the catalog. No dependency on US2 or US3.
- **User Story 2 (P2)**: Depends on the `/help` page from US1. The home, footer, and legal links are otherwise independent of the sticky contents.
- **User Story 3 (P3)**: Depends on the contents markup from US1. Independent of the discovery links in US2.

### Within Each User Story

- The story's Playwright task is written first and fails before that story's implementation.
- T004 and T005 finish before T006, because the page passes the intro and relies on the hash focus rule.
- T008, T009, T010, and T011 can run together after T007.
- T013 and T014 can run together after T012.

### Parallel Opportunities

- T004 and T005 touch different files.
- T008, T009, T010, and T011 touch different files.
- T013 and T014 touch different files.
- US2 and US3 can proceed together once US1 is done, as long as the two edits to `web/src/routes/help/+page.svelte` (T011 and T014) are not made at the same time.

## Parallel Example: User Story 1

```bash
# After T003 fails, the intro prop and the hash focus rule can be written together:
Task: "Add an optional intro prop to web/src/lib/Legal.svelte"
Task: "Skip the main h1 focus in web/src/routes/+layout.svelte when the URL has a hash"
```

## Parallel Example: User Story 2

```bash
# After T007 fails, the three links and the cold-load scroll can be written together:
Task: "Add the Help link in web/src/routes/+page.svelte"
Task: "Add the Help link in web/src/routes/app/+layout.svelte"
Task: "Add Help to the header nav in web/src/lib/Legal.svelte"
Task: "Scroll to a catalog hash in web/src/routes/help/+page.svelte"
```

## Parallel Example: User Story 3

```bash
# After T012 fails, the layout and the current-section marker can be written together:
Task: "Stack and stick the contents in web/src/app.css"
Task: "Mark the current contents link in web/src/routes/help/+page.svelte"
```

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Finish Phase 1 and Phase 2.
2. Finish Phase 3. `/help` can be opened directly, and the contents jump to every heading.
3. Stop and run the User Story 1 checks in `web/e2e/dashboard.spec.ts`.

### Incremental Delivery

1. Catalog, then the page (User Story 1).
2. Add the Help links and shared hashes (User Story 2).
3. Add the wide and narrow contents behavior (User Story 3).
4. Run `specs/005-bot-help-page/quickstart.md`.

### Parallel Team Strategy

1. One person finishes T001 and T002.
2. One person finishes User Story 1.
3. After that, one person can take User Story 2 while another takes User Story 3, except T011 and T014 both edit `web/src/routes/help/+page.svelte`.

## Notes

- [P] tasks use different files and do not depend on an unfinished task.
- Story labels map to spec.md priorities P1, P2, and P3.
- Write each story's Playwright checks so they fail, then make them pass.
- Commit after each task or logical group.
- The install permission number, token names, and session secret stay off the page, as `data-model.md` requires under its catalog checks.
