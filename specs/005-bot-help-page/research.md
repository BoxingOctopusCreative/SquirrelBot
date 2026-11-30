# Research: Bot Help Page

## Where the page lives

- **Decision**: Add `web/src/routes/help/+page.svelte` at `/help`. Leave the Go server, the API, and Discord commands unchanged.
- **Rationale**: Terms and Privacy are already public SvelteKit routes. The root layout sets `ssr = false` and `prerender = false`. adapter-static emits a `200.html` fallback, and `internal/api/server.go` serves that file for unknown paths. A new client route loads the same way `/terms` loads. The spec asks for one page that is identical signed in and signed out, so the route stays outside `routes/app` and never reads a guild.
- **Alternatives considered**: A Discord `/help` command. Rejected by the spec. A per-server dashboard page. Rejected because the copy does not depend on one server's settings, and a second copy would drift. An HTML file dropped into `web/static`. Rejected because the legal chrome, the theme toggle, and the document title already live in Svelte components.

## One catalog for the contents and the sections

- **Decision**: `web/src/lib/help.ts` exports the four sets and seventeen functions in spec order. The page renders the table of contents and the headings from that array. Paragraphs are the catalog bullets in [spec.md](spec.md).
- **Rationale**: The spec requires every contents entry to match a heading, with no missing function and no extra one. Two hand-written lists will diverge. A module gives the browser test one structure to count.
- **Alternatives considered**: Markdown rendered at build time. Rejected because the dashboard has no markdown pipeline and the spec forbids a new package. Copy stored in Postgres and edited per server. Rejected by the spec.

## Fragment ids

- **Decision**: Function ids are the title in kebab case: `server-profile`, `dashboard-access`, `moderation`, `automod`, `timed-channel-purge`, `logging`, `admin-firecall-access`, `welcome`, `introductions`, `server-application`, `announcements`, `reaction-roles`, `starboard`, `levels`, `confessions`, `support-tickets`, `commands`. Set ids are prefixed: `set-server`, `set-moderation`, `set-members`, `set-community`. The visible heading text stays `Moderation` for both the set and the function.
- **Rationale**: The set and the function share a name. One id cannot sit on two elements, and a shared link has to pick one of them. The prefix keeps the function id readable (`#moderation`) and leaves the set addressable (`#set-moderation`).
- **Alternatives considered**: Only function ids, with set headings left out of the contents. Rejected because the spec puts the four set names in the contents. Numbered ids. Rejected because a shared link should still make sense when someone reads the address.

## Shared links on a client-rendered page

- **Decision**: Headings carry those ids. Contents entries are links to `#that-id`. On mount, if `location.hash` matches an id in the catalog, scroll that heading into view and move focus to it. If the hash matches nothing, do not scroll. In `web/src/routes/+layout.svelte`, `afterNavigate` keeps focusing `main h1` only when the URL has no hash.
- **Rationale**: The app does not server-render. A cold load of `/help#starboard` looks for the id before the headings exist, so the browser's first scroll does nothing. The page has to scroll after it renders. The root layout focuses `main h1` on later client navigations. That focus pulls the viewport back to the title and would undo a contents click. Skipping it when a hash is present leaves Terms, Privacy, and the home page as they are, because those URLs have no hash.
- **Alternatives considered**: Buttons that only call `scrollIntoView`. Rejected because a shared link has to survive a fresh load. A SvelteKit redirect from an unknown hash to `/help`. Rejected because the spec wants the page itself, at the top, with the contents still usable.

## Contents that stay available

- **Decision**: Below the `md` breakpoint (768px, the same breakpoint the server menu uses), the contents are a normal block above the sections. At `md` and wider, the contents column is `position: sticky` with its own scroll if the list is taller than the viewport. An `IntersectionObserver` marks the contents link for the heading nearest the top of the viewport with `aria-current="true"`. Headings use `scroll-margin-top` so a jump does not tuck the title against the viewport edge. No new package.
- **Rationale**: The spec asks for the contents first on a narrow screen, and for the contents to remain available and show the current section on a wide screen. Sticky positioning and an intersection observer are built into the browser. The dashboard already treats `md` as the wide layout.
- **Alternatives considered**: A contents library. Rejected because it would be a new dependency for one page. A contents bar that stays fixed on a phone. Rejected because it would cover the section the reader jumped to, and the spec wants the contents before the sections, not over them.

## Legal chrome

- **Decision**: The help page uses `Legal.svelte`. Add a Help link to that header, the signed-out home footer, and the dashboard footer. `Legal` gains an optional intro string. When the page passes one, that string replaces the "Effective November 7, 2026" paragraph. Terms and Privacy pass nothing, so their date line stays. The header nav's accessible name becomes `Site pages`.
- **Rationale**: The spec puts Help where Terms and Privacy already are, and it asks for the same page from each of those links. The effective-date sentence is for the policies. Reusing the shell keeps the brand, the theme toggle, the document title pattern (`Help - SquirrelBot`), and the skip link.
- **Alternatives considered**: A second header component. Rejected because the two headers would drift. Leaving the effective-date line on the help page. Rejected because the help page is not a policy with an effective date.

## Tests

- **Decision**: Extend `web/e2e/dashboard.spec.ts`. Cover the signed-out home link, a cold load, every contents jump, a matching hash, an unknown hash, the dashboard footer link, a 390px-wide viewport with no sideways scroll, and the absence of the install permission number `1099847429206`. Do not add a Go test. Do not edit the Timed Channel Purge settings page.
- **Rationale**: Principle V already runs this browser suite. The feature has no domain rule and no HTTP route to test. The purge page's schedule-format hint stays by leaving that file alone.
- **Alternatives considered**: A separate Playwright file. Rejected because the signed-out and signed-in sessions already live in `dashboard.spec.ts`. A vitest unit test for the catalog. Rejected because the web package has no unit-test runner, and the browser test can count the rendered headings.
