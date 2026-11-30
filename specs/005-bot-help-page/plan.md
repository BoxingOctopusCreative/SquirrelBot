# Implementation Plan: Bot Help Page

**Branch**: `005-bot-help-page` | **Date**: 2026-11-29 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/005-bot-help-page/spec.md`

**Note**: This template is filled in by the `/speckit-plan` command; its definition describes the execution workflow.

## Summary

One public page at `/help` explains the bot. A table of contents lists Server, Moderation, Members, and Community, and under each set the functions from the spec catalog. Choosing an entry, or opening a shared link to a heading, brings that heading into view. The page is the same for a signed-out reader and a signed-in manager.

The copy lives in one catalog module. The contents and the sections both render from that module, so the words stay the same. The page reuses the legal page chrome, adds a Help link beside Terms and Privacy, and does not add a route, a table, or a command on the Go side. Decisions are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.25 (unchanged) and the SvelteKit dashboard (Svelte 5)

**Primary Dependencies**: The dashboard already uses SvelteKit, adapter-static, and Playwright. No new packages.

**Storage**: None. The catalog is a TypeScript module compiled into the static dashboard. Postgres is not involved.

**Testing**: The existing Playwright suite in `web/e2e/dashboard.spec.ts`. No new Go tests. `make test-e2e` remains the merge gate.

**Target Platform**: The static dashboard served by the single squirrelbot process. `/help` is a client route. Unknown paths already fall through to `200.html`.

**Performance Goals**: The page is static. A reader brings any of the 17 function headings into view from the contents in one action. A shared link opens with that heading in view after the page has rendered.

**Constraints**: Public, with no sign-in (Principle IV). No token, client secret, session secret, or install permission number on the page. The page does not change who can use a function, and it does not open a case (Principle III). One process (Principle I). No domain rule, because the page does not decide a moderation outcome (Principle II). Phone-width layout does not scroll sideways. Wide layout keeps the contents available and marks the section in view.

**Scale/Scope**: 4 major sets and 17 functions, in the order in [spec.md](spec.md). One page. English only.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

### Before research

| Gate | Result |
| --- | --- |
| I. One Process | Pass. The page is another static route in the dashboard this process already serves. No second process and no scheduler work. |
| II. Rules Before Effects | Pass. The catalog is explanatory copy. It does not decide a warn, a purge, a confession, or any other effect, so it does not belong in `internal/domain`. |
| III. A Case for Every Punishment | Pass. The Moderation and Server Application sections describe the cases the bot already records. The page creates none. The age-gate wording still omits the member's answer. |
| IV. Least Privilege | Pass. `/help` is public in the same way `/terms` and `/privacy` are public. It grants no dashboard access and prints no secret. |
| V. Proven Before Merge | Pass. The browser suite gains the signed-out, signed-in, contents, hash, and narrow-screen checks. Go, Helm, and the API suite stay as they are. |

No gate failed. Phase 0 proceeded.

### After design

| Gate | Result |
| --- | --- |
| I. One Process | Pass. No Go file changes. `internal/api/server.go` already serves `web/build` with `200.html` as the fallback, which is how `/terms` loads today. |
| II. Rules Before Effects | Pass. `web/src/lib/help.ts` is copy plus ids. Handlers and domain packages are untouched. |
| III. A Case for Every Punishment | Pass. No new case path. The Server Application paragraphs keep the spec's rule that the case omits the answer. |
| IV. Least Privilege | Pass. The route sits next to `routes/terms`, outside `routes/app`, so the app layout's session check does not apply. The dashboard footer only adds a link. |
| V. Proven Before Merge | Pass. [quickstart.md](quickstart.md) maps each spec story onto the Playwright suite. `make test-e2e` still runs that suite. |

No gate failed after design. No exception is required.

## Project Structure

### Documentation (this feature)

```text
specs/005-bot-help-page/
├── plan.md              # This file (/speckit-plan command output)
├── research.md          # Phase 0 output (/speckit-plan command)
├── data-model.md        # Phase 1 output (/speckit-plan command)
├── quickstart.md        # Phase 1 output (/speckit-plan command)
├── contracts/           # Phase 1 output (/speckit-plan command)
│   └── help-page.md
└── tasks.md             # Phase 2 output (/speckit-tasks command - NOT created by /speckit-plan)
```

### Source Code (repository root)

```text
web/src/lib/help.ts                         # catalog: sets, functions, ids, paragraphs
web/src/routes/help/+page.svelte            # contents, sections, hash scroll, current entry
web/src/lib/Legal.svelte                    # Help link, optional intro in place of the legal date
web/src/routes/+layout.svelte               # skip the h1 focus when the URL has a hash
web/src/routes/+page.svelte                 # Help link on the signed-out home page
web/src/routes/app/+layout.svelte           # Help link in the dashboard footer
web/src/app.css                             # wide sticky contents, narrow stack, heading offset
web/e2e/dashboard.spec.ts                   # public page, links, jump, hash, narrow screen
```

**Structure Decision**: This repo is one Go process plus a SvelteKit dashboard. The feature adds one public route and one catalog module, and it extends the legal chrome and the two footers that already link to Terms and Privacy. It does not add an API, a migration, a slash command, or a package.

## Complexity Tracking

No constitution violations need a justification.

## Phase 0 and Phase 1

Phase 0 decisions are in [research.md](research.md). Phase 1 artifacts:

- [data-model.md](data-model.md) for the catalog, the ids, and the checks that keep the contents and the sections aligned
- [contracts/help-page.md](contracts/help-page.md) for the page, the links, and the layout
- [quickstart.md](quickstart.md) for the browser checks that prove the spec
