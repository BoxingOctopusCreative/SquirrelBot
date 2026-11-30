# Contract: Help page

Route: `/help`

The page is public. It renders with `Legal.svelte` and does not sit under `routes/app`.

Document title: `Help - SquirrelBot`.

The h1 is `Help`. The intro under it is the intro in [data-model.md](../data-model.md). The legal effective-date paragraph is absent on this page and still present on `/terms` and `/privacy`.

## Links that open this page

Each of these is a link named `Help` with href `/help`:

- The signed-out home page, in the footer line that already links to Terms of Service and Privacy Policy. Order there: Help, Terms of Service, Privacy Policy.
- The header nav on the legal chrome. Visible labels: Help, Terms, Privacy. Accessible name of that nav: `Site pages`. The current page's link has `aria-current="page"`.
- The dashboard footer, same order as the home footer: Help, Terms of Service, Privacy Policy.

Those three open this same route. The dashboard link does not include a guild id.

## Contents

A nav named `Table of contents` appears after the intro and before the function sections.

The nav is a list of the four sets, in catalog order. Each set item links to `#` plus the set id, and contains a nested list of that set's functions. Each function links to `#` plus the function id. Link text is the title.

Activating a link brings that heading into view. The address bar hash becomes that id.

On a viewport at least 768px wide, the contents stay in view while the reader scrolls the sections, and the link for the heading nearest the top of the viewport has `aria-current="true"`.

On a viewport narrower than 768px, the contents sit above the sections in normal flow. The page does not scroll sideways.

## Sections

Each set is an `h2` with the set id. Each function is an `h3` with the function id, inside its set. Heading text matches the contents link.

The paragraphs under a function are that function's body from [data-model.md](../data-model.md). Command names and button names stay as the spec writes them.

There is no `Overview` heading.

## Hashes

- A cold load of `/help#starboard` shows the Starboard heading in view after render. The same rule applies to every id in the catalog.
- A cold load of `/help#not-a-heading` shows the page at the top. The h1 is in view. The contents still work. The page is not an error screen.
- A client navigation that has a hash does not move focus to the h1 afterward. Focus goes to the hashed heading when that id exists.

## Out of scope for this page

- No request to `/api` or `/auth` while the page loads.
- No edit to `web/src/routes/app/[guildId]/purges/+page.svelte`. The schedule-format hint stays on that settings screen.
- No Discord command, and no per-server editor.
