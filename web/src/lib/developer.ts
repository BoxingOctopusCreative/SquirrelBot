import type { Diagram } from '#lib/diagram';
import type { HelpBlock, HelpFunction } from '#lib/help';

/** One page of the guide, at /developer-guide/slug. */
export type DeveloperPage = {
	slug: string;
	title: string;
	intro: string;
	functions: HelpFunction[];
};

export const developerIntro = 'How SquirrelBot is put together, and how to change it.';

export function developerHref(slug = ''): string {
	return slug === '' ? '/developer-guide' : `/developer-guide/${slug}`;
}

function diagram(value: Diagram): HelpBlock {
	return { diagram: value };
}

export const developerPages: DeveloperPage[] = [
	{
		slug: 'getting-started',
		title: 'Getting Started',
		intro: 'Run your own copy of the bot, and find your way around the code.',
		functions: [
			{
				id: 'local-setup',
				title: 'Local Setup',
				body: [
					'The bot and API are written in Go. The dashboard is a SvelteKit app in `web/`. You run both on your own machine, against a Discord application of your own.',
					{
						items: [
							'Install Go 1.25 or newer, Node 22, and Docker or Podman.',
							'Create an application and a bot in the Discord developer portal. Turn on the Server Members Intent and the Message Content Intent.',
							'Add `http://localhost:5173/auth/discord/callback` as a redirect.',
							'Make a private Discord server for testing, so nobody else sees your experiments.'
						]
					},
					{
						lang: 'shell',
						code: `git clone https://github.com/BoxingOctopusCreative/SquirrelBot.git
cd SquirrelBot
cp .env.example .env
# Fill in the token, client id, client secret, and session secret.
make dev`
					},
					'`make dev` starts Postgres in a container, the bot, and the dashboard at `http://localhost:5173`. The bot rebuilds when a Go file, a migration, or `.env` changes. The dashboard reloads as you edit it.',
					'Use the Add SquirrelBot to a Server button on the home page to invite your copy of the bot to your test server.'
				]
			},
			{
				id: 'make-targets',
				title: 'Make Targets',
				body: [
					{
						items: [
							'`make dev` runs Postgres, the bot, and the dashboard. `make db`, `make bot`, and `make web` run one of them.',
							'`make test` runs the Go unit tests. They need no database and no Discord.',
							'`make test-e2e` runs the API suite, then the browser suite. It starts Postgres when nothing is listening on port 5432.',
							'`make build` writes `bin/squirrelbot` and `web/build`.',
							'`make up` runs the bot and Postgres in containers, with the dashboard on port 8080. Set `PUBLIC_URL` to `http://localhost:8080` for that.'
						]
					}
				]
			},
			{
				id: 'repository-layout',
				title: 'Repository Layout',
				body: [
					{
						lang: 'text',
						code: `cmd/squirrelbot/      main: loads config, wires everything, waits to stop
internal/
  api/                HTTP routes, sign-in, sessions, dashboard files
  automodai/          client for the AI automod check
  commandai/          client and checker for the script assistant
  config/             environment variables and .env
  db/                 Postgres connection and migrations/
  discord/            gateway handlers, slash commands, scheduled jobs
  discordmock/        Discord stand-in for tests
  domain/             rules, parsing, and limits, with no I/O
  script/             Lua sandbox for custom commands
  secretbox/          encryption for stored sign-in tokens
  store/              every SQL query
web/src/lib/          shared components, API helpers, types
web/src/routes/       pages; app/[guildId]/ is the dashboard
e2e/                  end-to-end tests and their harness
deploy/               Helm chart and Flux example`
					},
					'A feature usually has one file with the same name in each package. Thread cleanup is `thread.go` in `domain`, `store`, `discord`, and `api`, and a page in `web/src/routes/app/[guildId]/threads`.'
				]
			}
		]
	},
	{
		slug: 'architecture',
		title: 'Architecture',
		intro: 'The parts of SquirrelBot, what each package is for, and what happens at startup.',
		functions: [
			{
				id: 'big-picture',
				title: 'The Big Picture',
				body: [
					'SquirrelBot is one Go process. It holds the Discord connection, the HTTP API, and the scheduler, and it serves the built dashboard. Postgres is the only other thing it needs.',
					diagram({
						kind: 'boxes',
						height: 436,
						alt: 'Discord and the browser both talk to one Go process. Inside it, the Discord handlers, the scheduler, and the API share one store, which talks to Postgres. Custom commands run in a separate Lua worker process. The AI clients call optional outside endpoints.',
						caption: 'Dashed boxes are outside SquirrelBot. The AI endpoints are optional. Each one stays off until its key is set.',
						groups: [{ x: 8, y: 104, w: 624, h: 222, title: 'One Go process' }],
						boxes: [
							{ x: 28, y: 1, w: 176, title: 'Discord', note: 'Gateway and REST API', tone: 'outside' },
							{ x: 436, y: 1, w: 176, title: 'Browser', note: 'The SvelteKit dashboard', tone: 'outside' },
							{ x: 28, y: 134, w: 176, title: 'internal/discord', note: 'Events and commands' },
							{ x: 232, y: 134, w: 176, title: 'Scheduler', note: 'Timed jobs, in internal/discord' },
							{ x: 436, y: 134, w: 176, title: 'internal/api', note: 'JSON API and sessions' },
							{ x: 28, y: 254, w: 176, title: 'internal/script', note: 'Runs custom commands' },
							{ x: 232, y: 254, w: 176, title: 'internal/store', note: 'Every SQL query' },
							{ x: 436, y: 254, w: 176, title: 'AI clients', note: 'automodai and commandai' },
							{ x: 28, y: 380, w: 176, title: 'Lua worker', note: 'One short-lived process per run' },
							{ x: 232, y: 380, w: 176, title: 'Postgres', note: 'Settings, cases, sessions', tone: 'store' },
							{ x: 436, y: 380, w: 176, title: 'AI endpoints', note: 'OpenAI-compatible', tone: 'outside' }
						],
						arrows: [
							{ points: [[140, 53], [140, 134]], both: true, label: 'events, replies', at: [140, 94] },
							{ points: [[550, 53], [550, 134]], label: 'HTTPS', at: [550, 92] },
							{ points: [[480, 134], [480, 78], [190, 78], [190, 53]], dashed: true, label: 'sign-in and server lookups', at: [335, 82] },
							{ points: [[80, 186], [80, 254]] },
							{ points: [[160, 186], [160, 220], [280, 220], [280, 254]] },
							{ points: [[320, 186], [320, 254]] },
							{ points: [[480, 186], [480, 220], [360, 220], [360, 254]] },
							{ points: [[550, 186], [550, 254]] },
							{ points: [[116, 306], [116, 380]], both: true, label: 'JSON', at: [116, 356] },
							{ points: [[320, 306], [320, 380]], both: true, label: 'SQL', at: [320, 356] },
							{ points: [[524, 306], [524, 380]], label: 'HTTPS', at: [524, 356] }
						]
					}),
					{
						items: [
							'Run one copy. The spam tracker, the message XP cooldown, and the list of answered interactions live in memory, and two copies would both answer Discord. The Helm chart runs one replica and replaces it rather than overlapping.',
							'Anything that has to survive a restart goes in Postgres.',
							'A panic in a gateway handler, a scheduled job, or a request is logged and does not end the process. If you start a goroutine in the bot, use `b.goSafe` so yours is covered too.'
						]
					}
				]
			},
			{
				id: 'packages',
				title: 'Packages',
				body: [
					'Imports only go down this picture. A package can use anything below it, and nothing beside or above it.',
					diagram({
						kind: 'boxes',
						height: 424,
						alt: 'Six layers of Go packages. From the top: cmd/squirrelbot, then api, then discord and config, then store and commandai, then script and automodai, then domain, db, secretbox, and version.',
						caption: 'If a change needs an import that points up, the code probably belongs in a lower package.',
						groups: [
							{ x: 8, y: 1, w: 624, h: 50, title: 'Start' },
							{ x: 8, y: 75, w: 624, h: 50, title: 'Web' },
							{ x: 8, y: 149, w: 624, h: 50, title: 'Bot' },
							{ x: 8, y: 223, w: 624, h: 50, title: 'Data' },
							{ x: 8, y: 297, w: 624, h: 50, title: 'Tools' },
							{ x: 8, y: 371, w: 624, h: 50, title: 'Base' }
						],
						boxes: [
							{ x: 220, y: 9, w: 200, h: 34, title: 'cmd/squirrelbot' },
							{ x: 220, y: 83, w: 200, h: 34, title: 'api' },
							{ x: 110, y: 157, w: 200, h: 34, title: 'discord' },
							{ x: 330, y: 157, w: 200, h: 34, title: 'config' },
							{ x: 110, y: 231, w: 200, h: 34, title: 'store' },
							{ x: 330, y: 231, w: 200, h: 34, title: 'commandai' },
							{ x: 110, y: 305, w: 200, h: 34, title: 'script' },
							{ x: 330, y: 305, w: 200, h: 34, title: 'automodai' },
							{ x: 84, y: 379, w: 115, h: 34, title: 'domain' },
							{ x: 219, y: 379, w: 115, h: 34, title: 'db' },
							{ x: 354, y: 379, w: 115, h: 34, title: 'secretbox' },
							{ x: 489, y: 379, w: 115, h: 34, title: 'version' }
						],
						arrows: [
							{ points: [[320, 51], [320, 75]] },
							{ points: [[320, 125], [320, 149]] },
							{ points: [[320, 199], [320, 223]] },
							{ points: [[320, 273], [320, 297]] },
							{ points: [[320, 347], [320, 371]] }
						]
					}),
					{
						items: [
							'`domain` decides. It parses, validates, and applies the rules, and it never touches Discord, the database, or the network. That makes it the easiest place to write a test.',
							'`store` remembers. No other package writes SQL, apart from the migration runner in `db`.',
							'`discord` acts. Events, commands, and scheduled jobs live here, along with almost every call the bot makes to Discord.',
							'`api` translates. It turns a request into a call on `store` or the bot, and the result into JSON.'
						]
					},
					'When the dashboard and a slash command do the same thing, both call one method on the bot. `SaveThreadCleanup` is an example, so the checks cannot drift apart.'
				]
			},
			{
				id: 'startup-and-shutdown',
				title: 'Startup and Shutdown',
				body: [
					'`cmd/squirrelbot/main.go` is short enough to read in one sitting. In order, it:',
					{
						items: [
							'Loads the configuration, and stops with a message when something required is missing.',
							'Connects to Postgres and applies any new migrations.',
							'Recovers work that a crash left half done.',
							'Creates the bot, then starts the scheduler, the HTTP server, and the Discord gateway.',
							'Waits for an interrupt, then gives open requests up to ten seconds to finish.'
						]
					},
					'`/healthz` answers as soon as the server is up. `/readyz` answers 503 until Postgres responds and the gateway is connected.'
				]
			}
		]
	},
	{
		slug: 'how-it-works',
		title: 'How It Works',
		intro: 'Follow a slash command, a message, a dashboard save, a scheduled job, and a custom command through the code.',
		functions: [
			{
				id: 'slash-commands',
				title: 'Slash Commands',
				body: [
					'`commandDefs` in `internal/discord/commands.go` describes every command. The bot sends that list to Discord the first time it connects. When someone runs a command, Discord sends an interaction back.',
					diagram({
						kind: 'sequence',
						alt: 'Discord sends an interaction to onInteraction, which skips repeats and routes it to a handler. The handler checks permission using the store, defers its reply, saves the change, and edits the reply.',
						caption: 'A staff command that saves something, such as /thread-cleanup set.',
						actors: [
							{ title: 'Discord' },
							{ title: 'onInteraction', note: 'interact.go' },
							{ title: 'Handler', note: 'thread.go' },
							{ title: 'store', note: 'Postgres' }
						],
						steps: [
							{ from: 0, to: 1, text: 'interaction' },
							{ from: 1, to: 1, text: 'skip it if already answered' },
							{ from: 1, to: 2, text: 'routeCommand' },
							{ from: 2, to: 3, text: 'permit: load settings' },
							{ from: 3, to: 2, text: 'guild', reply: true },
							{ from: 2, to: 0, text: 'deferReply' },
							{ from: 2, to: 3, text: 'save' },
							{ from: 3, to: 2, text: 'saved rule', reply: true },
							{ from: 2, to: 0, text: 'editReply' }
						]
					}),
					'`permit` is the gate for staff commands. It passes for administrators, for members with the permission you name, and for the mod or admin role when you allow those. When it says no, it has already told the member why.',
					{
						lang: 'go',
						code: `guild, ok := b.permit(i, access{perm: domain.PermManageThreads, mod: true, admin: true})
if !ok {
	return
}`
					},
					{
						items: [
							'Discord waits three seconds for a first answer. Call `deferReply` before anything slow, then `editReply` with the result.',
							'`respondEphemeral` answers only the person who ran the command. Use it for errors and for staff replies.',
							'Every reply helper blocks mentions, so text from a member cannot ping anyone.',
							'A new button or form needs its custom id in both `handlesInteraction` and `onInteraction`. Miss the first one and the click is ignored without an error.'
						]
					}
				]
			},
			{
				id: 'messages',
				title: 'Messages',
				body: [
					'Every message runs through `onMessage`. The order matters, because each step can end the line.',
					{
						lang: 'go',
						code: `func (b *Bot) onMessage(s *discordgo.Session, m *discordgo.MessageCreate) {
	b.cacheMessage(m)
	b.armSelfDestruct(m)
	if m.Author == nil || m.Author.Bot || m.GuildID == "" {
		return
	}
	if b.customCommand(s, m) {
		return
	}
	if b.automod(s, m) {
		return
	}
	b.awardMessageXP(m)
}`
					},
					{
						items: [
							'The message is cached first, so the log can show it if it is deleted later.',
							'A custom command that runs skips automod and earns no XP.',
							'A message automod removes earns no XP either.'
						]
					}
				]
			},
			{
				id: 'dashboard-requests',
				title: 'Dashboard Requests',
				body: [
					'The dashboard is a static single-page app. It has no server code of its own, so every page loads and saves through `/api`. The routes are all in `routes()` in `internal/api/server.go`.',
					diagram({
						kind: 'sequence',
						alt: 'The browser posts a change with its session cookie. Middleware checks the session, the origin, and access to the server. The handler parses the body and calls the bot, which checks the channel and saves. The handler answers with JSON.',
						caption: 'Saving a thread cleanup rule. A page that only changes a setting calls the store instead of the bot.',
						actors: [
							{ title: 'Browser', note: 'sendJSON' },
							{ title: 'Middleware', note: 'auth.go' },
							{ title: 'Handler', note: 'api/thread.go' },
							{ title: 'Bot', note: 'then store' }
						],
						steps: [
							{ from: 0, to: 1, text: 'POST and cookie' },
							{ from: 1, to: 1, text: 'session, origin, server access' },
							{ from: 1, to: 2, text: 'c.Next()' },
							{ from: 2, to: 2, text: 'parse with domain' },
							{ from: 2, to: 3, text: 'SaveThreadCleanup' },
							{ from: 3, to: 2, text: 'rule, or an error', reply: true },
							{ from: 2, to: 0, text: 'JSON, or { error }', reply: true }
						]
					}),
					{
						items: [
							'`requireSession` reads the `sb_session` cookie and refreshes the Discord token when it is about to run out.',
							'`requireSameOrigin` refuses a change that did not come from the dashboard address.',
							'`requireGuild` checks for Manage Server or a dashboard access role. Every route under `/api/guilds/:guildID` gets all three without asking.',
							'A few settings, such as the access roles, need Manage Server itself. Those handlers check `c.Locals("manageServer")`.'
						]
					},
					'Errors are sentences for the person reading them. `fail` sends one with a status. `serverError` logs the real cause and sends only the sentence.',
					{
						lang: 'go',
						code: `saved, err := s.bot.SaveThreadCleanup(c.UserContext(), guildID, body.ChannelID, action, idle)
if domain.KindOf(err) == domain.KindInvalid {
	return fail(c, fiber.StatusBadRequest, err.Error())
}
if err != nil {
	return s.serverError(c, err, "Could not save that rule.")
}`
					}
				]
			},
			{
				id: 'scheduled-jobs',
				title: 'Scheduled Jobs',
				body: [
					'Announcements, purges, reminders, and expiring roles all run from the scheduler. Each job has its own loop that ticks every 15 seconds while the bot is connected, so a slow job never holds up the others.',
					diagram({
						kind: 'boxes',
						height: 184,
						alt: 'A loop. Each tick claims due rows in Postgres, calls Discord, records the result in Postgres, and waits for the next tick.',
						caption: 'The claim happens before the call to Discord, so a slow call is not picked up twice.',
						boxes: [
							{ x: 4, y: 1, w: 136, title: 'Tick', note: 'Every 15 seconds' },
							{ x: 169, y: 1, w: 136, title: 'Claim due rows', note: 'A few at a time' },
							{ x: 334, y: 1, w: 136, title: 'Call Discord', note: 'Send, delete, edit' },
							{ x: 499, y: 1, w: 136, title: 'Record the result', note: 'Or the error' },
							{ x: 252, y: 128, w: 136, title: 'Postgres', tone: 'store' }
						],
						arrows: [
							{ points: [[140, 27], [169, 27]] },
							{ points: [[305, 27], [334, 27]] },
							{ points: [[470, 27], [499, 27]] },
							{ points: [[237, 53], [237, 90], [290, 90], [290, 128]], both: true },
							{ points: [[540, 53], [540, 90], [350, 90], [350, 128]] },
							{ points: [[600, 53], [600, 108], [72, 108], [72, 53]], dashed: true, label: 'next tick', at: [150, 112] }
						]
					}),
					'A claim is one `UPDATE` that finds due rows and moves them out of the way in the same step.',
					{
						lang: 'sql',
						code: `UPDATE thread_cleanups SET next_sweep_at = now() + interval '10 minutes'
WHERE (guild_id, channel_id) IN (
	SELECT thread_cleanups.guild_id, thread_cleanups.channel_id
	FROM thread_cleanups
	JOIN guilds ON guilds.id = thread_cleanups.guild_id
	WHERE thread_cleanups.status = 'active'
		AND thread_cleanups.next_sweep_at <= now()
		AND guilds.thread_cleanup_enabled
	ORDER BY thread_cleanups.next_sweep_at, thread_cleanups.channel_id
	FOR UPDATE OF thread_cleanups SKIP LOCKED
	LIMIT $1
)
RETURNING ...`
					},
					'To add a job, write a method on the bot that does one pass, then list it in `scheduledJobs`:',
					{
						lang: 'go',
						code: `{"purges", b.RunDuePurges},
{"message lifetimes", b.RunDueExpiries},
{"self-destruct", b.RunSelfDestructs},
{"thread cleanup", b.RunDueThreadCleanups},`
					},
					'Give each pass a limit. The next tick picks up what is left.'
				]
			},
			{
				id: 'custom-command-sandbox',
				title: 'Custom Command Sandbox',
				body: [
					'Custom commands are Lua written by server staff, so SquirrelBot treats them as untrusted. A script never touches Discord. It returns a list of effects, and the bot decides whether to carry them out.',
					diagram({
						kind: 'sequence',
						alt: 'The bot hands a script and its input to script.Run, which starts a worker process. The worker runs the Lua under a time and memory limit and returns effects as JSON. The bot then applies each effect on Discord.',
						caption: 'The worker is the same binary, started with one environment variable and none of the bot\'s secrets.',
						actors: [
							{ title: 'Bot', note: 'customCommand' },
							{ title: 'script.Run', note: 'worker.go' },
							{ title: 'Worker', note: 'A new process' },
							{ title: 'Discord' }
						],
						steps: [
							{ from: 0, to: 1, text: 'script and input' },
							{ from: 1, to: 2, text: 'start, JSON on stdin' },
							{ from: 2, to: 2, text: 'run Lua, 200 ms' },
							{ from: 2, to: 1, text: 'effects as JSON', reply: true },
							{ from: 1, to: 0, text: '[]Effect', reply: true },
							{ from: 0, to: 3, text: 'apply each effect, in order' }
						]
					}),
					'This script:',
					{
						lang: 'lua',
						code: `if #args == 0 then
  return "Tell me what to vote on."
end
reply({ title = "Vote", description = argsText, color = "#5865F2" })
react("👍")`
					},
					'comes back as these effects when someone runs `!vote Pizza night?`:',
					{
						lang: 'go',
						code: `[]script.Effect{
	{Op: script.OpReply, Embeds: []script.Embed{{Title: "Vote", Description: "Pizza night?", Color: 0x5865F2}}},
	{Op: script.OpReact, Value: "👍"},
}`
					},
					{
						items: [
							'The memory limit only applies on Linux, where the bot runs in production. The time limit applies everywhere.',
							'Up to four scripts run at once. More wait their turn.',
							'`applyCommandEffect` checks roles again before it changes one, so a script cannot hand out a role the bot should not.'
						]
					},
					{ heading: 'Adding a Script Function', id: 'script-function' },
					'A function scripts can call is described in more than one place. Update all of these, or the editor and the assistant will not know about it.',
					{
						items: [
							'`internal/script/script.go` for the function and its effect.',
							'`applyCommandEffect` in `internal/discord/command_script.go` to carry the effect out.',
							'`internal/commandai/prompt.md` and `diagnose.go` for the script assistant and its test run.',
							'`luaHighlight.ts` and `luaComplete.ts` in `web/src/lib` for the editor.',
							'`web/src/lib/help.ts` for the Help page.'
						]
					}
				]
			},
			{
				id: 'database',
				title: 'Database',
				body: [
					'Migrations are numbered SQL files in `internal/db/migrations`. They are built into the binary and applied in order at startup, each in its own transaction.',
					{
						items: [
							'Never edit a migration that has been merged. Add a new one with the next number.',
							'There are no down migrations. Undo a change with another migration.',
							'Discord ids are `TEXT`. They are larger than JavaScript can hold as a number.',
							'Tables that belong to a server reference `guilds (id)` with `ON DELETE CASCADE`.',
							'Simple on and off settings are columns on `guilds`. Lists, such as rules per channel, get a table.'
						]
					}
				]
			}
		]
	},
	{
		slug: 'build-a-feature',
		title: 'Build a Feature',
		intro: 'Add a slash command and a dashboard setting, step by step, with all the code.',
		functions: [
			{
				id: 'example-command',
				title: 'Example: A Slash Command',
				body: [
					'This example adds `/coinflip`, then a dashboard switch that turns it off. It is not in SquirrelBot, so you can follow along on a branch and throw it away.',
					{ heading: 'Write the Rule', id: 'example-rule' },
					'Start in `domain`. The flip is random, but naming the side is not, so that part gets a plain function and a test.',
					{ lang: 'go', code: `// internal/domain/coin.go
package domain

// CoinSide names the side a flip landed on. Even numbers are heads.
func CoinSide(n int) string {
	if n%2 == 0 {
		return "Heads"
	}
	return "Tails"
}` },
					{ lang: 'go', code: `// internal/domain/coin_test.go
package domain

import "testing"

func TestCoinSide(t *testing.T) {
	for n, want := range map[int]string{0: "Heads", 1: "Tails", 2: "Heads"} {
		if got := CoinSide(n); got != want {
			t.Errorf("CoinSide(%d) = %q, want %q", n, got, want)
		}
	}
}` },
					{ heading: 'Describe the Command', id: 'example-describe' },
					'Add it to the list in `commandDefs`, in `internal/discord/commands.go`. This one has no options. `/warn`, in the same list, shows how to ask for some.',
					{ lang: 'go', code: `cmd("coinflip", "Flip a coin"),` },
					{ heading: 'Answer It', id: 'example-answer' },
					'Route the name in `routeCommand`, in `internal/discord/interact.go`:',
					{ lang: 'go', code: `case "coinflip":
	b.coinflip(s, i)` },
					'Then write the handler in a file of its own:',
					{ lang: 'go', code: `// internal/discord/coinflip.go
package discord

import (
	"math/rand/v2"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) coinflip(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		_ = respondEphemeral(s, i, "Use this command in a server.")
		return
	}
	_ = respond(s, i, domain.CoinSide(rand.IntN(2))+".", false)
}` },
					'Restart the bot and `/coinflip` appears in Discord. You may have to reload Discord to see it. A staff command would start with `permit` instead of the server check.'
				]
			},
			{
				id: 'example-setting',
				title: 'Example: A Dashboard Setting',
				body: [
					'Now let a server turn `/coinflip` off. A setting passes through every layer, from the bottom up.',
					{ heading: 'Store It', id: 'example-store' },
					'Add a migration. Use the next free number in the folder.',
					{ lang: 'sql', code: `-- internal/db/migrations/040_coinflip.sql
ALTER TABLE guilds
    ADD COLUMN coinflip_enabled BOOLEAN NOT NULL DEFAULT true;` },
					'In `internal/store/guild.go`, add the field to `Guild`, then add the column to the `SELECT` and the matching `Scan` in `GetGuild`. Those two lists have to stay in the same order.',
					{ lang: 'go', code: `CoinflipEnabled bool \`json:"coinflipEnabled"\`` },
					'Saving it is one line, because on and off settings share a helper:',
					{ lang: 'go', code: `// internal/store/coinflip.go
package store

import "context"

func (s *Store) SetCoinflipEnabled(ctx context.Context, guildID string, on bool) error {
	return s.setGuildBool(ctx, \`UPDATE guilds SET coinflip_enabled = $2, updated_at = now() WHERE id = $1\`, guildID, on)
}` },
					{ heading: 'Check It in the Handler', id: 'example-check' },
					'In `coinflip`, `touchGuild` loads the settings. Replace the last line with:',
					{ lang: 'go', code: `ctx, cancel := contextTimeout()
defer cancel()
guild, err := b.touchGuild(ctx, i.GuildID)
if err != nil {
	b.log.Error("coinflip", "guild", i.GuildID, "err", err)
	_ = respondEphemeral(s, i, "I could not load this server.")
	return
}
if !guild.CoinflipEnabled {
	_ = respondEphemeral(s, i, "Coin flips are off in this server.")
	return
}
_ = respond(s, i, domain.CoinSide(rand.IntN(2))+".", false)` },
					{ heading: 'Add a Route', id: 'example-route' },
					{ lang: 'go', code: `// internal/api/coinflip.go
package api

import "github.com/gofiber/fiber/v2"

func (s *Server) putCoinflipEnabled(c *fiber.Ctx) error {
	if !flagPresent(c.Body(), "enabled") {
		return fail(c, fiber.StatusBadRequest, "Choose on or off.")
	}
	var body struct {
		Enabled bool \`json:"enabled"\`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	if err := s.store.SetCoinflipEnabled(c.UserContext(), c.Params("guildID"), body.Enabled); err != nil {
		return s.serverError(c, err, "Could not save that setting.")
	}
	return c.JSON(fiber.Map{"enabled": body.Enabled})
}` },
					'Register it with the others in `internal/api/server.go`. The `guild` group already checks the session and access.',
					{ lang: 'go', code: `guild.Put("/coinflip/enabled", s.putCoinflipEnabled)` },
					{ heading: 'Add the Page', id: 'example-page' },
					'Add `coinflipEnabled: boolean` to `Guild` in `web/src/lib/types.ts`, and the page to `groups` in `web/src/routes/app/[guildId]/+layout.svelte`:',
					{ lang: 'ts', code: `['/coinflip', 'Coin Flips'],` },
					'The layout has already loaded the server, so this page needs no request of its own to open. A page with its own data adds a `+page.ts` that calls `getJSON`.',
					{ lang: 'svelte', code: `<!-- web/src/routes/app/[guildId]/coinflip/+page.svelte -->
<script lang="ts">
	import { Button, Card, Checkbox } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import type { Bundle } from '#lib/types';

	let { data }: { data: { bundle: Bundle } } = $props();
	let enabled = $state(untrack(() => data.bundle.guild.coinflipEnabled));
	let notice = $state('');

	async function save() {
		try {
			await sendJSON(\`/api/guilds/\${data.bundle.guild.id}/coinflip/enabled\`, 'PUT', { enabled });
			notice = 'Saved. Coin flips updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		}
	}
</script>

<PageIntro kicker="Community" title="Coin Flips">Members can run /coinflip.</PageIntro>
<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<Checkbox bind:checked={enabled}>Coin flips on</Checkbox>
	<Button type="button" onclick={save}>Save</Button>
	<Notice text={notice} />
</Card>` },
					{ heading: 'Test It End to End', id: 'example-test' },
					'This test saves the setting through the API, runs the command, and reads what the bot answered.',
					{ lang: 'go', code: `// e2e/coinflip_test.go
//go:build e2e

package e2e_test

import (
	"net/http"
	"testing"
)

func TestCoinflipCanBeTurnedOff(t *testing.T) {
	g := newGuild(t)
	status, body := call(t, http.MethodPut, "/api/guilds/"+g.ID+"/coinflip/enabled",
		map[string]any{"enabled": false}, g.Cookie)
	must(t, status, body, http.StatusOK)

	flip := moderatorCommand(t, g, "coinflip", g.GeneralChannelID)
	stack.Bot.HandleInteraction(flip)
	assertReply(t, flip.ID, "Coin flips are off in this server.")
}` },
					'Last, add the feature to `web/src/lib/help.ts` and the README, so people can find it.'
				]
			}
		]
	},
	{
		slug: 'test-and-ship',
		title: 'Test and Ship',
		intro: 'Test a change, match the style of the code, and get it released.',
		functions: [
			{
				id: 'tests',
				title: 'Tests',
				body: [
					'Unit tests sit beside the code they test. The end-to-end tests run the real API, bot, and SQL, with a stand-in for Discord. No test needs a Discord token.',
					diagram({
						kind: 'boxes',
						height: 330,
						alt: 'Go tests and Playwright both drive the test stack. The stack is the real API and the real bot, using a temporary Postgres database, a stand-in for Discord, and a stand-in for the AI model.',
						caption: 'Everything inside the box starts and stops with the test run.',
						groups: [{ x: 8, y: 98, w: 624, h: 228, title: 'e2e/harness' }],
						boxes: [
							{ x: 60, y: 1, w: 200, title: 'go test ./e2e', note: 'API and bot behavior', tone: 'outside' },
							{ x: 380, y: 1, w: 200, title: 'Playwright', note: 'The dashboard, in web/e2e', tone: 'outside' },
							{ x: 60, y: 132, w: 200, title: 'internal/discord', note: 'The real bot' },
							{ x: 380, y: 132, w: 200, title: 'internal/api', note: 'The real API' },
							{ x: 28, y: 254, w: 176, title: 'discordmock', note: 'Discord REST stand-in' },
							{ x: 232, y: 254, w: 176, title: 'Postgres', note: 'A new database each run', tone: 'store' },
							{ x: 436, y: 254, w: 176, title: 'AI model stand-in', note: 'Fixed answers' }
						],
						arrows: [
							{ points: [[130, 53], [130, 132]], label: 'HandleInteraction', at: [130, 88] },
							{ points: [[220, 53], [220, 72], [430, 72], [430, 132]], label: 'HTTP', at: [325, 76] },
							{ points: [[520, 53], [520, 132]], label: 'HTTP', at: [520, 88] },
							{ points: [[380, 158], [260, 158]] },
							{ points: [[116, 184], [116, 254]] },
							{ points: [[220, 184], [220, 218], [290, 218], [290, 254]] },
							{ points: [[420, 184], [420, 218], [350, 218], [350, 254]] },
							{ points: [[524, 184], [524, 254]] }
						]
					}),
					{
						lang: 'shell',
						code: `# Unit tests
go test ./...

# One end-to-end test
go test -tags e2e -count=1 -run TestThreadCleanupArchives ./e2e

# Type-check the dashboard, then run its browser tests
npm --prefix web run check
npm --prefix web run e2e`
					},
					{
						items: [
							'Start a test with `newGuild(t)`. Each test gets its own server, so tests do not see each other\'s settings.',
							'`stack.Discord` is the stand-in. Use it to add channels and threads, then to read what the bot posted.',
							'Do not wait for the scheduler. Make the row due, then call the job, as `sweepThreads` in `e2e/thread_cleanup_test.go` does.',
							'When the bot starts using a new Discord endpoint, teach it to `internal/discordmock` as well.',
							'To use another Postgres, set `SQUIRRELBOT_TEST_DATABASE_URL`. The user needs to be able to create databases.'
						]
					}
				]
			},
			{
				id: 'conventions',
				title: 'Conventions',
				body: [
					{
						items: [
							'Go code is formatted with `gofmt`. A pull request fails without it.',
							'Return `domain.Invalid` for something the person can fix. Callers use `domain.KindOf` to choose a status and never compare the message.',
							'Write errors as full sentences that say what to do, such as "Choose an idle time from 1 hour to 365 days."',
							'Log with `slog` fields: `b.log.Warn("thread cleanup", "guild", id, "err", err)`. Leave tokens and private answers out.',
							'Pass an audit log reason when the bot changes something in a server.',
							'Dashboard headings use Title Case. `CLAUDE.md` in the repository has the details.',
							'Comments explain why. The code already says what.'
						]
					}
				]
			},
			{
				id: 'pull-requests',
				title: 'Pull Requests and Releases',
				body: [
					'Branch from `main` and open a pull request. The checks run formatting, `go vet`, unit tests with the race detector, both end-to-end suites, a Helm lint, and an image build.',
					{
						items: [
							'Say what changed, why, and how you tested it. Include a screenshot when the dashboard changes.',
							'Mention a new permission, environment variable, or migration, since someone has to act on it.',
							'Every merge to `main` is released, so only merge what is ready to run.',
							'One label picks the version: `release:major`, `release:minor`, `release:patch`, or `release:none`. With no label, it is a patch.'
						]
					},
					'SquirrelBot is licensed under the Mozilla Public License 2.0. Bugs and ideas go in the issues on GitHub.',
					{
						text: 'The code is at',
						link: 'github.com/BoxingOctopusCreative/SquirrelBot',
						href: 'https://github.com/BoxingOctopusCreative/SquirrelBot'
					}
				]
			}
		]
	}
];
