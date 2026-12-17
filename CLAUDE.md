# SquirrelBot

## UI copy conventions

### Headings use Title Case

Every heading in the web dashboard (`web/`) uses Title Case. That covers `<h1>`–`<h6>`,
flowbite `<Heading>`, `PageIntro`/`Legal` titles, help-page titles in `web/src/lib/help.ts`,
section/panel titles, and `<title>` tags. Follow Chicago style:

- Capitalize the first and last word, plus every noun, pronoun, verb, adjective and adverb
  (including short ones: **Is**, **It**, **Can**, **Be**).
- Lowercase articles (a, an, the), coordinating conjunctions (and, but, or, nor, for, so, yet)
  and prepositions of four letters or fewer (at, by, in, of, on, to, up, via, from, into, with),
  unless they are the first or last word.
- Capitalize both parts of a hyphenated compound: **Self-Hosting**, **Built-In Variables**.
- Keep code, commands, and product names as they are: `!join`, `COMMAND_AI_API_KEY`, SquirrelBot.
- Leave user-supplied text alone (ticket subjects, role names, server names).
- Dynamic headings built from data (e.g. a case's action) should be title-cased in code.

Examples: "What a Script Can Do", "How It Is Used", "What Stays in Discord",
"Kubernetes (via Helm)", "Removed This Week".

Body text, labels, hints, buttons and notices are not headings; this rule doesn't change them.
