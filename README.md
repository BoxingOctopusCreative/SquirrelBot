# SquirrelBot

SquirrelBot is a Discord moderation bot with a Go API and a SvelteKit admin dashboard. One process holds the Discord gateway, the HTTP API, and a scheduler. Postgres stores guild settings, cases, and sessions.

## What it does

Moderation follows the usual staff tools: warn, kick, ban, timeout, case history, purge, and slowmode. Automod can delete invites, repeated messages, mention piles, walls of caps, and blocked words. The bot also logs message and member events, posts welcome and leave messages, assigns an auto role, and answers prefix commands. A prefix command can be a Lua script: it can reply, DM the member who ran it or members it mentions, fill a Liquid string, react, delete the invoking message, and add or remove roles an admin allowed for that command.

Each server can give the bot its own display name and avatar. Members of that server see them in place of the application name and picture. The username stays the same on every server.

Reaction roles come in role sets. Each set is one message in a channel the admin picks, with up to 20 reactions. Add as many sets as you need. Clicking a reaction grants the role. Removing the reaction takes it away. Each set has its own message text, an optional embed with a title and color, an allowed roles list, and a blocked roles list. When a member without an allowed role, or with a blocked role, clicks a reaction, SquirrelBot removes the reaction and grants nothing. The reaction roles page can create a new role or use one that already exists. The dashboard can create a logging, announcements, roles, or starboard channel under a name you choose. A logging channel is hidden from members.

Starboard reposts a message after enough reactions of the emoji an admin picks. The default emoji is ⭐ and the default limit is 3. A member's reaction on their own message does not count unless the server allows it. Images from NSFW channels stay out unless that is turned on. Channels on the ignore list are skipped, and the starboard channel itself is never posted.

Release notes are off until an admin turns them on and picks a channel. After that, each new release of SquirrelBot is posted there as an embed with what changed, and a role is pinged if one is chosen. The bot reads the releases of this repository from the public GitHub API every 5 minutes, so it needs to reach `api.github.com`. It makes no request while no server has the feature on. Pre-releases are skipped, and a release more than a day old is not posted.

Levels track XP from chat. The default is 15 to 25 XP per message, and one grant per 60 seconds. Level 1 is 100 XP, level 2 is 255, and level 10 is 4,675, the same Mee6 curve Carl-bot uses. A server can blacklist channels and roles, turn on voice XP, post a level-up message, and grant a role at a level. Voice XP is once a minute, and only while two people are in the channel. Deafened members and the AFK channel do not earn it. `/rank` and `/leaderboard` are open to everyone. `/level` adds XP, sets a level, resets one member, backs up and clears the server, restores that backup, or shows the last 25 level ups. Manage Server is required for `/level`.

Thread cleanup watches the channels and forums a moderator picks, in the dashboard or with `/thread-cleanup`. Each one has an idle time, from 1 hour to 365 days, and an action for threads with no message in that long. Archive hides a thread until someone posts in it. Close archives and locks it, so only moderators can reopen it. Delete removes it for good. Close and delete also cover threads Discord already archived by itself. Pinned forum posts are left alone. A delete rule waits 10 minutes before its first check, and each cleanup is listed in the mod log channel.

Channel locks let moderators close a channel with `/lock` and put it back with `/unlock`. While it is locked, only the roles picked in the dashboard, and administrators, can post, use threads, or react. `/archive` does the same, hides the channel from everyone else, and moves it into the archive category. `/unarchive` puts it back where it was. The bot saves the channel's permissions and category before it changes them, so they come back exactly, even after a restart. A role or member with its own permission to post loses it until then. Administrators are not affected, because Discord lets them past every channel permission. Locks are off until an admin turns them on. Moderators need one of the allowed roles to see an archived channel and bring it back.

Mutes stop chosen members from posting, using threads, or reacting. `/mute` takes up to 10 members, and works across the server through a Muted role picked or created in the dashboard, or in one channel with the `channel` option. A `duration` from 1 minute to 366 days ends it on its own, and without one it lasts until `/unmute`. The two kinds are separate, so ending one leaves the other on. Where another role or a member's own permissions would let a muted member talk, the bot adds a rule for that member, and puts back what was there when the mute ends. Mutes hold through channel locks and archives, and when a member leaves and rejoins. Administrators can't be muted, and voice is not affected. Mutes are off until an admin turns them on.

Anonymous confessions start with `/confession`, or with the Submit a Confession button on an approved post. That button opens a form for the text and an optional file. The note goes to a review channel, tags the mod role, and shows Approve and Reject. An approved note is posted in the confessions channel without the author's name, with the same button for the next person. A review channel created from the dashboard is hidden from members. Moderators choose either channel in the dashboard, or with `/confession-review` and `/confession-channel`.

A server can offer more than one ticket channel, each with its own purpose. Support tickets start from a panel posted in a channel the server chooses. Open a ticket asks for a subject and what the member needs, then opens a private channel under that channel's category for that member and that channel's support role. The mod role and admin role can manage tickets too. Staff claim a ticket, then close it with a reason. Closing saves a transcript in the dashboard, including the ticket channel name and purpose captured when it was opened, posts a copy in the transcript channel, and deletes the ticket channel ten seconds later. Reopen before then puts the ticket back. Put the bot's role above the support role.

Three jobs get extra attention:

- **Announcements.** The mod team posts an embed now, or schedules it. A role ping is optional. Saved templates use Liquid. `{{ server }}` and `{{ author }}` are filled in when a template is used, and other values are passed in at that time.
- **Admin Firecall Access.** This feature allows admins to grant temporary privilege escalation from one role to another for a given block of time.
- **Server application.** A new member must answer a questionnaire before the deadline. The first question is always "What is your age?". An answer below the minimum age removes them immediately. The default minimum is 18, and a server can set it from 13 to 120. Members who already have an exempt role are not removed, including people who were in the server before the application was turned on. Finishing the questionnaire sends the answers to a review channel and tags the mod role. A moderator approves or rejects it there, or from the Waiting list on the dashboard, which reads the answers from that review message. Approval clears the deadline and adds or removes the roles the server chose. Rejection removes them. The answers stay on that Discord message and are not saved in the database. If no review channel is set, the log channel is used. They get a direct message, an optional warning, and a case if they are removed.

## AI agents

SquirrelBot is also an MCP server, so an AI agent such as Claude can set it up for you. The address is `{PUBLIC_URL}/mcp`, and the AI Agents page in the dashboard shows it with steps to connect. Nothing needs to be configured: the bot serves it on the same port as the dashboard.

The agent signs in with OAuth. You choose whether it can change settings or only view them, then sign in with Discord. It uses the redirect the dashboard already has. A tool call goes through the same routes and checks as the dashboard, so an agent can only open servers its person can open. The `check_setup` tool looks at Discord to confirm a feature works. It reads only the bot's own panels and announcements. There are no tools for members' messages, tickets, confessions, applications, cases, dashboard access, or firecall access. Each person gets 300 tool calls every 10 minutes. The bot logs each change with the tool, the server, and the person.

An app identifies itself with a client metadata document or registers itself. An agent on someone else's servers has to reach `/mcp`, `/oauth/token`, `/oauth/register`, `/oauth/revoke`, and `/.well-known/`, so keep bot challenges and login pages off those paths if you put a proxy in front.

## Discord setup

1. Create an application and a bot at the Discord developer portal.
2. Turn on the **Server Members Intent** and the **Message Content Intent**.
3. Add this redirect: `{PUBLIC_URL}/auth/discord/callback`. The public Terms of Service are at `{PUBLIC_URL}/terms`. The public Privacy Policy is at `{PUBLIC_URL}/privacy`. Discord application verification asks for both URLs.
4. Sign in from the dashboard. Discord signs you in and lists servers where SquirrelBot is already installed and you have Manage Server, or a role saved under Access. Someone with Manage Server chooses those roles. Use Add a server when you want Discord to install the bot on another server you manage. The permission integer is `1494984420438` (view channels, send messages, embed links, attach files, read history, mention roles, manage messages, manage channels, add reactions, change nickname, kick, ban, manage roles, moderate members, manage threads, create public threads, create private threads, and send messages in threads). Change Nickname lets the bot use a display name on that server. Mention roles lets a confession tag the mod role. Attach files lets an approved confession keep an uploaded file. Manage threads and send messages in threads let thread cleanup archive, close, and delete threads. Channel locks and mutes need both create thread permissions, because Discord lets a bot change only permissions it has. Add the server again if an older invite is missing any of these. The same install, without signing in, is:

```text
https://discord.com/oauth2/authorize?client_id=CLIENT_ID&permissions=1494984420438&integration_type=0&scope=bot%20applications.commands
```

Put the bot's role above every role it assigns. Escalation only grants roles on the allowlist.

Slash commands:

| Command | What it does |
| --- | --- |
| `/warn` `/kick` `/ban` `/timeout` `/untimeout` | Punish a member and record a case |
| `/cases` | Show the last cases for a member |
| `/purge` `/slowmode` | Clean a channel or set its slowmode |
| `/thread-cleanup` | Archive, close, or delete idle threads and forum posts in a channel, or list the channels that have it |
| `/mute` `/unmute` | Stop members from talking, across the server or in one channel, with an optional end time |
| `/lock` `/unlock` | Let only the allowed roles talk in a channel, or put its permissions back |
| `/archive` `/unarchive` | Lock a channel, hide it, and move it to the archive category, or put it back |
| `/announce` | Post or schedule a mod team announcement |
| `/escalate` `/deescalate` `/escalations` | Lend an allowlisted role, end it, or list who has one |
| `/confession` | Send an anonymous confession for moderators to review |
| `/confession-review` `/confession-channel` | Choose the review channel or the public confessions channel |
| `/gate` | Show application status, or post the application message |
| `/rank` | Show a member's level, XP, and leaderboard place |
| `/leaderboard` | List members with the most XP |
| `/level` | Add XP, set a level, reset scores, restore a backup, or show recent level ups |

Prefix commands use the prefix from Welcome, default `!`. Mentioning the bot also works, as in `@SquirrelBot rules`. A saved command is a Lua 5.1 script. `reply` sends one message, and returning a string does the same when `reply` is not called. `reply` and `dm` also take a table for an embed, such as `reply({ title = "Rules", description = "Be nice.", color = "#5865F2" })`; use `{ content = text, embed = {...} }` for text plus an embed, or `embeds = {...}` for up to 10. Embeds take `title`, `description`, `url`, `color` (number or `"#rrggbb"`), `footer` and `author` (text or a table with `iconUrl`), `image`, `thumbnail`, `timestamp = true`, and up to 25 `fields` of `{ name, value, inline }`, within Discord's limits. `liquid` fills `{{ author.name }}`, `{{ author.id }}`, `{{ author.display_name }}`, `{{ args }}`, `{{ guild.name }}`, and `{{ prefix }}`. `dm(text)` sends one direct message to the member who ran the command, and `dm(text, user)` sends one to a member mentioned in the message (listed in `mentions`), at most 5 DMs per run. `react` and `delete` act on the invoking message. `addRole` and `removeRole` only change roles selected for that command. Older commands that are plain text still send that text until you save them again. Each run gets 200 ms and its own short-lived process with no environment and a memory cap, so a runaway script fails on its own without taking the bot down. The Commands page also has a script assistant: describe a command, pick Qwen3.5 397B, DeepSeek V4.1 Flash, or gpt-oss 120B, and it writes the script. SquirrelBot compiles each script it suggests, flags Lua 5.2+ features and unknown Liquid variables or filters, and gives the model one chance to fix them. The chat shows how much of the model's context window it uses, and Compact chat replaces the history with short notes and the latest script. The bot's operator turns it on with `COMMAND_AI_API_KEY`; the chat is kept in the browser tab, not in the database, and each server gets 30 requests every 10 minutes.

## Run it locally

The Developer Guide at `{PUBLIC_URL}/developer-guide` explains how the parts fit together, with diagrams and a worked example.

Copy `.env.example` to `.env` and fill in the Discord token, OAuth client id, OAuth secret, and a `SESSION_SECRET` of at least 32 characters. The process reads that file from the project directory. A variable already set in your shell wins over the file. `PUBLIC_URL` must be the origin you open in the browser. For dashboard development that is `http://localhost:5173`.

`make dev` starts Postgres, Air, and the dashboard at `http://localhost:5173`. Air rebuilds the bot when Go files, SQL migrations, or `.env` change. `make bot` and `make web` start those processes on their own, after `make db`.

`make build` writes `bin/squirrelbot` and `web/build`. `make image` builds `squirrelbot:latest` and the next patch version. `make test` runs the Go unit tests. `make test-e2e` runs the API suite against Postgres and a Discord stand-in, then the browser suite against the dashboard. It starts the Compose Postgres if nothing is listening on port 5432.

`make up` runs the bot and Postgres in Docker. In that mode the dashboard is served by the bot on port 8080, so set `PUBLIC_URL` to `http://localhost:8080`. `make down` stops those containers.

`go run ./cmd/squirrelbot` starts one run and exits when you stop it.

## Kubernetes

The chart is `deploy/helm/squirrelbot`. It runs one replica with the Recreate strategy, a read-only root filesystem, and a non-root user. Liveness is `/healthz`. Readiness is `/readyz`, which stays down until Postgres answers and the Discord gateway is ready.

`--set` and a private values file make the chart create the Secret. To use a Secret that already exists, set `existingSecret` to its name. The chart then mounts that Secret and does not create one. The keys are `DATABASE_URL`, `DISCORD_TOKEN`, `DISCORD_CLIENT_ID`, `DISCORD_CLIENT_SECRET`, `SESSION_SECRET`, `AUTOMOD_AI_API_KEY`, and `COMMAND_AI_API_KEY`. `AUTOMOD_AI_API_KEY` is the API key for AI-augmented auto-moderation. Leave it empty to keep that check off. `AUTOMOD_AI_BASE_URL` and `AUTOMOD_AI_MODEL` are not secrets. The chart sets them from `automodAi.baseUrl` and `automodAi.model`. `COMMAND_AI_API_KEY` turns on the script assistant on the Commands page. Leave it empty to keep it off. The chart sets `COMMAND_AI_BASE_URL` from `commandAi.baseUrl`, and the three model ids from `commandAi.qwenModel`, `commandAi.deepseekModel`, and `commandAi.gptOssModel`; empty means OVHcloud's default id.

`deploy/flux/squirrelbot-kustomization.yaml` is an example Flux Kustomization for the published chart. It reconciles `deploy/flux/squirrelbot`, which uses placeholder values. Copy both into your own Flux repository and set `publicUrl` before you use them. Create a Secret named `squirrelbot` in the `squirrelbot` namespace before the first reconcile, with those keys. `AUTOMOD_AI_API_KEY` and `COMMAND_AI_API_KEY` may be empty. Point `sourceRef` at your Flux GitRepository when it is not named `flux-system`. Pin `version` in the HelmRelease to stop automatic upgrades.

```sh
helm upgrade --install squirrelbot deploy/helm/squirrelbot \
  --set publicUrl=https://mod.example.com \
  --set secrets.databaseUrl='postgres://squirrelbot:PASSWORD@db:5432/squirrelbot' \
  --set secrets.discordToken=TOKEN \
  --set secrets.discordClientId=CLIENT_ID \
  --set secrets.discordClientSecret=CLIENT_SECRET \
  --set secrets.sessionSecret=AT_LEAST_32_RANDOM_CHARACTERS
```

Set `postgres.bundled=true` and `postgres.auth.password` to start a bundled Postgres StatefulSet. That database is for a single cluster and a small server. Use an external Postgres for anything you need to restore. `postgres.sslMode` sets the libpq mode on `DATABASE_URL` when the chart writes that URL. Bundled Postgres uses `disable`. An external database uses `require`. An `sslmode` already present in `secrets.databaseUrl` is left as written.

`make image` builds `squirrelbot:latest` and the next patch version from the repository root. The first build is one patch above the chart app version. Later builds increment the patch again. The last version is stored in `build/image-version`. Set `imagePullSecrets` when the registry is private.

## Releases

Every pull request merged into `main` is released. A pull request runs formatting, vet, unit tests with the race detector, end-to-end tests, and a Helm chart lint. It also builds the container image. The release workflow runs the tests again, then publishes the container image, the Helm chart, and the binary archives. Releases run one at a time, in merge order.

A label on the pull request picks the version bump:

| Label | Effect |
| --- | --- |
| `release:major` | v0.1.8 becomes v1.0.0 |
| `release:minor` | v0.1.8 becomes v0.2.0 |
| `release:patch` | v0.1.8 becomes v0.1.9, and so does a pull request with no release label |
| `release:none` | Merge without publishing a release |

The first release is `v0.1.0`. A `release:major` label on that first pull request publishes `v1.0.0`. A check on each pull request fails when it has more than one of these labels, and the check says what merging it will release.

A release is published from a merged pull request, or from a manual run of the Release workflow. Open Actions, choose Release, and run the workflow. The manual run chooses the bump.

To create the labels once:

```sh
gh label create release:major --color B60205 --description "Breaking change: bump the major version"
gh label create release:minor --color FBCA04 --description "New feature: bump the minor version"
gh label create release:patch --color 0E8A16 --description "Fix: bump the patch version (the default)"
gh label create release:none  --color CCCCCC --description "Merge without making a release"
```

The release tags the merge commit. It sets `version` and `appVersion` on the Helm chart it publishes. `deploy/helm/squirrelbot/Chart.yaml` on `main` stays as it was in that merge.

Flux deploys each published chart to production. The HelmRelease lives in `BoxingOctopus/boc-eng-infra` under `apps/squirrelbot`. Flux polls GHCR every 10 minutes. The release workflow also calls a Flux webhook receiver, so a new chart usually rolls out within a minute. The webhook needs two repository secrets: `FLUX_RECEIVER_URL` is the receiver URL, and `FLUX_RECEIVER_TOKEN` matches the `token` key of the `squirrelbot-receiver` Secret in the cluster. Without them the release skips the webhook and Flux picks up the chart on its next poll.

### Release App

`GITHUB_TOKEN` can't create the release tag on a commit that changes `.github/workflows/`. GitHub answers 403, so a pull request that touches CI would fail to release. The release workflow publishes with a token from a GitHub App that has the Workflows permission instead. To set it up once:

1. Create a GitHub App owned by the organization (Settings, Developer settings, GitHub Apps, New GitHub App). Turn off the webhook. Under repository permissions, give it **Contents: Read and write** and **Workflows: Read and write**. Nothing else is needed.
2. Install the App on this repository only.
3. Generate a private key for the App.
4. In this repository's Actions settings, add a **variable** `RELEASE_APP_ID` set to the App ID, and a **secret** `RELEASE_APP_PRIVATE_KEY` holding the whole private key file.

Without `RELEASE_APP_ID` the workflow falls back to `GITHUB_TOKEN`. Releases still work, except for commits that change a workflow. To release one of those, run the Release workflow by hand once a later commit without workflow changes is on `main`.

Each release includes:

- A Linux amd64 archive containing `squirrelbot`, `web/build`, and `LICENSE`. Extract it and run `./squirrelbot` from that directory. For any other platform, build from source.
- The `linux/amd64` image `ghcr.io/boxingoctopuscreative/squirrelbot`, tagged with the version and with `latest`.
- The Helm chart, attached to the GitHub release and published to `oci://ghcr.io/boxingoctopuscreative/charts/squirrelbot`. Each release also carries an `index.yaml`, so Helm can add the release archive as a chart repository.

The chart pulls `ghcr.io/boxingoctopuscreative/squirrelbot` tagged with the chart app version. `make image` builds the local name `squirrelbot`. Set `image.repository=squirrelbot` and `image.tag` to use that image. Install the published chart with the same `--set` values as the local chart, and set `--version` to the release you want.

```sh
helm repo add squirrelbot https://github.com/BoxingOctopusCreative/SquirrelBot/releases/latest/download
helm repo update
helm upgrade --install squirrelbot squirrelbot/squirrelbot --version 0.1.0
```

The image and chart packages on GHCR are public. GitHub has no API for changing package visibility, so set it in each package's settings on GitHub if it ever needs to change.

## License

SquirrelBot is licensed under the Mozilla Public License 2.0. The terms are in [LICENSE](LICENSE).
