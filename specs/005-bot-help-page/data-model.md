# Data Model: Bot Help Page

The catalog is static copy in `web/src/lib/help.ts`. It is not a table, and it does not change per server or per signed-in user. There are no states and no transitions.

The paragraphs are the function bullets under "Function catalog" in [spec.md](spec.md). This file names the structure and the ids. It does not restate every sentence.

## Help page

One page. Fields the template needs:

| Field | Rules |
| --- | --- |
| Title | `Help`. Document title is `Help - SquirrelBot`. |
| Intro | `What SquirrelBot can do on a server. The same page for every server.` This replaces the legal effective-date line. |
| Sets | Exactly the four sets below, in this order. |

The page does not fetch `/api` or `/auth`. A turned-off function on a particular server still appears, because the catalog has no server id.

## Major set

| Field | Rules |
| --- | --- |
| `id` | `set-server`, `set-moderation`, `set-members`, or `set-community`. Unique. Used as the heading id and the contents hash. |
| `title` | `Server`, `Moderation`, `Members`, or `Community`. The contents link text and the heading text are this title. |
| `functions` | The functions below, in this order. Counts are 2, 5, 3, and 7. |

## Function section

| Field | Rules |
| --- | --- |
| `id` | Unique across sets and functions. The heading id and the contents hash. |
| `title` | Title case. The contents link text and the heading text are this title. `Overview` is not a title. |
| `body` | One or more paragraphs taken from that function's bullet in the spec. The section states what it is for, who can use it, and the main actions, including the command and button names in that bullet. |

`Moderation` is both a set title and a function title. The ids differ: `set-moderation` and `moderation`.

| Set | Function title | Id |
| --- | --- | --- |
| Server | Server Profile | `server-profile` |
| Server | Dashboard Access | `dashboard-access` |
| Moderation | Moderation | `moderation` |
| Moderation | Automod | `automod` |
| Moderation | Timed Channel Purge | `timed-channel-purge` |
| Moderation | Logging | `logging` |
| Moderation | Admin Firecall Access | `admin-firecall-access` |
| Members | Welcome | `welcome` |
| Members | Introductions | `introductions` |
| Members | Server Application | `server-application` |
| Community | Announcements | `announcements` |
| Community | Reaction Roles | `reaction-roles` |
| Community | Starboard | `starboard` |
| Community | Levels | `levels` |
| Community | Confessions | `confessions` |
| Community | Support Tickets | `support-tickets` |
| Community | Commands | `commands` |

## Contents entry

A contents entry is not stored on its own. It is a link rendered from a set or a function.

| Field | Rules |
| --- | --- |
| Text | The set or function `title`. |
| Href | `#` plus that item's `id`. |
| Current | `aria-current="true"` on the single entry whose heading is the one nearest the top of the viewport. The other entries omit `aria-current`. |

## Checks the catalog must pass

- Four sets, seventeen functions, ids unique, titles matching the table above.
- The Commands body explains prefix commands. `/warn` and `/rank` stay in the Moderation and Levels bodies.
- The rendered page contains none of these: `1099847429206`, `DISCORD_TOKEN`, `DISCORD_CLIENT_SECRET`, `SESSION_SECRET`.
- The Server Application body still says an answer under 18 removes the member, and that the case does not include the answer.
