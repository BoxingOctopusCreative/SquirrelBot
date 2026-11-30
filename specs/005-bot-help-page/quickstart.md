# Quickstart: Bot Help Page

Prove the feature against [spec.md](spec.md). Commands run from the repository root. The page shape is in [contracts/help-page.md](contracts/help-page.md). The ids are in [data-model.md](data-model.md).

## Prerequisites

- Node for the dashboard, via `web/node_modules`
- No new packages
- Go is unchanged. A Go test is not part of this feature

## 1. Browser suite

```sh
npm --prefix web run e2e
```

Expect pass. The new cases live in `web/e2e/dashboard.spec.ts`.

Signed out:

1. The home footer has a Help link to `/help`, and still has Terms of Service and Privacy Policy.
2. `/help` shows the h1 Help, the table of contents, four set headings, and seventeen function headings. No heading is named Overview.
3. The page text does not include `1099847429206`, `DISCORD_TOKEN`, `DISCORD_CLIENT_SECRET`, or `SESSION_SECRET`.
4. Activating each contents link brings the matching heading into view.
5. The Commands section includes the prefix `!` and does not include `/warn`. The Levels section includes `/rank`. The Moderation section includes `/warn` and `/purge`. The Timed Channel Purge section says it is separate from `/purge`.
6. A cold load of `/help#starboard` shows the Starboard heading in view. A cold load of `/help#set-moderation` shows the Moderation set heading in view. Repeat the fresh load for the other fifteen function ids.
7. A cold load of `/help#not-a-heading` shows the h1 in view, and the contents link for Server Profile still brings that heading into view.
8. `/terms` still shows its effective-date line and a Help link. `/privacy` still shows `sb_session`.

Signed in, on any server screen:

1. The footer Help link goes to `/help`.
2. The h1 is Help, and Starboard is on the page. The URL has no guild id.

Narrow screen, viewport 390 by 844:

1. The contents nav is above the first set heading.
2. `document.documentElement.scrollWidth` is less than or equal to `clientWidth`.
3. Activating Support Tickets brings that heading into view.

Wide screen, viewport 1280 by 800:

1. After scrolling to Commands, the contents nav is still inside the viewport.
2. The contents link for the heading nearest the top has `aria-current="true"`.

While `/help` loads, the browser makes no request whose path starts with `/api` or `/auth`.

## 2. Merge gate

```sh
make test-e2e
```

Expect pass. The Go end-to-end suite should be unchanged. The Playwright half includes the cases above.

## 3. Files this feature leaves alone

- `web/src/routes/app/[guildId]/purges/+page.svelte` still contains the schedule-format hint.
- No file under `internal/` changes.
