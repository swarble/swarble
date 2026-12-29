# Contributing to Swarble

Thanks for helping. This page is for people who work on Swarble's code: how to build and run it, how the code is laid
out, and how a release goes out. Using Swarble is in the documentation, at [docs.swarble.com](https://docs.swarble.com).

## Build and run it

You need Go 1.25 or newer, Node 20 or newer, and at least one runner on your `PATH`: Claude Code (`claude`),
opencode or Codex (`codex`).

```sh
make run        # builds the web UI, then runs Swarble in this terminal (swarble serve)
```

Open <http://localhost:7711> and set it up. Its data is in `~/.swarble-dev`, apart from a Swarble you use on the same
computer (`~/.swarble`, on :7700); `make run DEV_ADDR=127.0.0.1:7722 DEV_DATA=~/other` changes both. On your own computer agents run as you, and Claude Code and Codex think
with the sign-in you have in them, if you have one (`claude auth login`, `codex login`). In VS Code, open the parent folder and press F5: it builds
the UI, runs Swarble under the debugger, with the same address and data, and opens the browser.

To work on the UI with hot reload, `make run`, then `npm run dev` in `web/`: Vite sends `/api` to Swarble on :7711.

Swarble for Mac stops every other `swarble` when it starts its own, so run this one again after opening the app.

| Command | What it does |
| --- | --- |
| `make` | builds `./swarble`: one binary with the web UI and the templates inside |
| `make run` | builds the UI, then `swarble serve` in this terminal, on :7711 with its data in `~/.swarble-dev` |
| `make install` | builds, then installs it on this Mac as a background service, as install.sh does |
| `make test` | `go vet`, the Go tests, the UI's type check, and `npm run i18n:check` (see Languages) |
| `make linux`, `make mac` | `swarble-linux-amd64`, `swarble-linux-arm64`, `swarble-darwin-arm64` and `swarble-darwin-amd64` |
| `make docker` | the Docker image, `swarble:$(VERSION)`, with the web UI and `swarble` built from this folder |

`VERSION` names a build (`swarble version`): `dev` unless you set it.

`docker compose build` puts a release's `swarble` in the image, downloaded from GitHub: the latest, or the one
`SWARBLE_VERSION` names. To try a change in Docker, `make docker` passes the build argument `SWARBLE_FROM=source`
instead, and the version inside is what `git describe` says, unless `VERSION` is set. Compose runs that image when
told its tag, without `--build`: `SWARBLE_VERSION=dev docker compose up -d`.

## How the code is laid out

Each concern is a folder: one file sets it up (`server.go`, `store.go`), then a file per resource. The HTTP side uses
[gin](https://gin-gonic.com); the data models live in `internal/models`, apart from the store. When you add a resource,
add its own model, store and handler files rather than growing shared ones.

| Path | |
| --- | --- |
| `main.go` | the binary: the web UI and templates it carries, then `internal/cli` |
| `internal/cli` | the `swarble` command. `cli.go` lists the commands; `config.go` keeps the settings; `serve.go` runs the server (flags, startup, HTTP or HTTPS, shutdown), and `restart.go` starts it again; `setup.go` and `password.go` set it up and let someone back in; `doctor.go` checks the computer, and `update.go` puts the latest release in place (with `internal/update`); `service.go` installs, starts and stops the background service, with `service_darwin.go` (launchd) and `service_linux.go` (systemd), and `command.go` makes `swarble` a command a Mac's terminals find (a link in `/usr/local/bin` or Homebrew's folder, or else a line in the shell's profile); `status.go` says how it is and opens it |
| `internal/i18n` | the server's words in the company's language: `i18n.go` says a message (`Sprintf`, `Errorf`, `Text`) in the language of the request, from the catalogs in `locales/` (see Languages) |
| `internal/update` | Swarble's releases: `update.go` finds the latest one on GitHub and puts it in this swarble's place, for `swarble update` and the web UI; `checker.go` remembers the latest, for Settings → Updates (at most a check a day, nothing sent about the installation); `manifest.go` reads the latest release's `release.json`, which names the newest Swarble for Mac; `macapp.go` puts that app in place of an older one (also `swarble update-app`); `verify.go` checks a download against the release's `SHA256SUMS`, and on a Mac its Developer ID signature |
| `internal/models` | the data every part shares: `Agent`, `Skill`, `Template`, `Tool`, `Access`, `RunnerInfo`, `Provider`, `Secret`, `Repository`, `Integration`, `User` (with the roles), `Org`, `Invite`, `Run`, `Question`, `Message`, `Unread`, `Schedule`, `Event`, `MemoryFile`, `AgentMemory`, `MemoryBudget`, `MemoryHit`, `NoteVersion`, `Librarian`, `Suggestion`, `Rules`, `File` |
| `internal/store` | where the data is kept. `store.go` opens it, and encrypts what must be; `agents.go`, `skills.go`, `templates.go`, `memory.go`, `agentmemory.go` and `workspaces.go` read and write files (`files.go` their Markdown); `users.go`, `sessions.go`, `invites.go`, `orgs.go` (the accounts, in the home organization's database, and the organizations), `setup.go`, `questions.go`, `messages.go`, `reads.go`, `rules.go`, `providers.go`, `secrets.go`, `repositories.go`, `integrations.go`, `access.go`, `runners.go`, `schedules.go`, `runs.go`, `events.go` and `librarian.go` use SQLite (pure Go, no server), whose tables `migrations.go` builds; `modules.go` builds the modules' tables and keeps which modules are on; `search.go` is the search of the memory and the posts, in an index of its own (`index.db`); `data.go` sizes the data folder and backs it up; `reset.go` deletes it all |
| `internal/runner` | running agents. `runner.go` is the `Runner` interface and what runs share, with what an agent is told; `queue.go` starts queued runs, one at a time per agent, and gathers what each needs; `schedules.go` queues the runs of the schedules that are due; `claude.go`, `opencode.go` and `codex.go` are the three runners; `status.go` checks how each stands and what it is signed in to; `repos.go` keeps the agents' copies of the code repositories; `browser.go` is the browser; `account.go` is the user that runs agents; `briefing.go` decides what of the memory an agent is told, in its budget; `handoffs.go` and `memorytools.go` are Swarble's own tools for runs, passing work, and searching the memory and remembering; `librarian.go` is the librarian's runs and tools; `modules.go` builds the modules' tables, gives them what they use of Swarble, serves their tools to runs and tells them when a run ends |
| `internal/integrations` | the integrations. `integrations.go` is what a kind is, its settings and their test; a file per kind (`jira.go`, `github.go`, `calendar.go`, `googleanalytics.go`, `email.go`, `slack.go`, `telegram.go`) with what agents that use it are told, and `telegram.go` hears the Telegram bots; `host.go` serves each run its tools. Each kind's service and tools are in a folder of their own (`jira/`, `github/`, `calendar/`, `googleanalytics/`, `email/`, `slack/`, `telegram/`), with `mcp/` the MCP server they share and `workspace/` the files of a workspace they may touch |
| `internal/module` | the contract between Swarble and its modules, features a company will turn on when it needs them: `module.go` is what a module is (`Module`), what it uses of Swarble (`Office`), the tools it gives a run and the events it hears; `check.go` checks a module keeps to it, such as touching only its own tables |
| `modules/` | the modules, one folder each, which `modules.go` lists: `projects/` is Projects, and the example of a module. They aren't shown to people yet: Swarble runs without them unless `SWARBLE_MODULES=1` (see [`modules/README.md`](modules/README.md)) |
| `internal/server` | the HTTP side, on [gin](https://gin-gonic.com). `server.go` lists every route, then one file of handlers per resource; `auth.go` sets up and signs people in; `settings.go` has the company's settings, the reset and the person's own account; `memory.go`, `agentmemory.go` and `librarian.go` the company memory, the agents' own and the librarian; `restart.go` restarts Swarble; `updates.go` says whether a newer release is out, and installs it; `data.go` the data folder and its backup; `providermodels.go` asks the providers for their models; `questions.go` answers and cancels agents' questions; `messages.go` keeps what people say to each other; `reads.go` what they read; `middleware.go` checks who is signed in, to which organization, and what their role there lets them do; `modules.go` turns the modules on and off, and adds each one's API under `/api/m/<module>`; `ui.go` serves the embedded UI |
| `web/` | the UI: React, TypeScript, Vite. `App.tsx` is the routes and the sidebar, then a file per page (`Home.tsx` and `Post.tsx`, with `PostCard.tsx` the card of a post they share, `Questions.tsx` agents' questions, and `Runs.tsx` the box that posts a task or a message, `OfficePage.tsx`, `Schedules.tsx`, `NewAgent.tsx`, `AgentPage.tsx`, `Settings.tsx` and its sections, with `Integrations.tsx`, `IntegrationForms.tsx` and `IntegrationMarks.tsx` the integrations'); `cron.ts` turns a schedule's form into its cron expression and back; `AgentFields.tsx` has the parts of an agent's form, and `FacePicker.tsx` its face and color; `Restart.tsx` restarts Swarble, and `Updates.tsx` is Settings → Updates; `office/` is the office view, its room, furniture, people and their strolls, and its sounds (`sounds.ts`), and `AgentCard.tsx` the card an agent's click opens, `PersonCard.tsx` a person's; `roles.ts` says what each role may do, and `peopleContext.ts` holds the people and the person signed in; `i18n/` has the UI's words (see Languages); `modules/` has the modules' pages, a folder each, with `contract.ts` what they are given and give (their pages, their group of the main menu, their tab of an agent's page) and `index.ts` their list, and `ModuleSettings.tsx` is Settings → Modules |
| `templates/` | the agent templates: none ships in this version, so a new agent starts blank. A folder added here (see [`templates/README.md`](templates/README.md)) brings the new-agent gallery back; `internal/store/testdata/templates` holds the tests' |
| `install.sh` | installs Swarble on a Mac, or on a Linux server |
| `Dockerfile`, `compose.yaml` | Swarble's Docker image and how to run it (see the docs' Docker page): a release's `swarble` (`SWARBLE_FROM=release`, the default) or one built from this folder (`SWARBLE_FROM=source`), then Claude Code, Codex and opencode, installed after it so that a new release brings their new versions |

## Languages

A company works in one language, which it picks at setup and an admin changes in Settings → Company: Swarble's screens
are in it, for everyone in the company, and agents write in it (`writeLanguage` in `internal/runner/runner.go`). The
languages a company can pick are `models.Languages`; English is the only one so far, and the one Swarble is written in.

Every piece of text people read comes from a catalog:

- **The web UI** takes its words from `web/src/i18n`, as `t.<area>.<key>`: `t.auth.signIn`, or a function for what has
  a name or a count in it, `t.auth.signInTo(company)`, so that each language says it in its own order, with its own
  plurals and endings. English is `i18n/en/`, an area per file of the UI; `common.ts` has the words many share. A
  module keeps its words in its own folder, as `modules/projects/i18n/` does, through `localized`. Numbers and dates
  are written with `locale()`. `npm run i18n:check` finds text left in the code: words between tags, the attributes
  people read, and strings that read as a sentence. A line that must keep its words in every language, such as an
  example of a command, says `// i18n-ignore`.
- **The server** writes its messages in English in the code, and says them in the company's language, which every
  request's context and Swarble's background work carry (`store.WithLanguage`, `i18n.Language(ctx)`):
  - an API's error, with `writeError(c, status, "…", args…)`, or `writeErr(c, status, err)` for an error made with
    `i18n.Errorf` (a model's check, an integration's test), and `module.Error` / `module.Errorf` for the modules;
  - other text, with `i18n.Sprintf(lang, "…", args…)`: what Swarble stores to show later, such as a run's failure, is
    written in the company's language as it is stored;
  - text kept as data, such as an integration's settings' labels, marked where it is written with `i18n.Mark("…")`
    and said where it is served with `i18n.Say(lang, text)`.

  A message must be written out as a literal string: the test of `internal/i18n` lists them all from the code, and
  fails if one isn't. Text from elsewhere, such as what a service answered, goes out as it is. The terminal
  (`swarble …`), logs, and all Swarble tells agents (prompts, tools, their results) stay in English.

To add a language, say Turkish (`tr`):

1. Write the UI's catalog: copy `web/src/i18n/en/` to `web/src/i18n/tr/`, translate it, name its object `tr`, give it
   the type `Messages` (TypeScript then says what is missing or has the wrong parameters), and add it to `loaders` in
   `web/src/i18n/index.ts`. Do the same for each module's `i18n/`.
2. Write the server's catalog: `go test ./internal/i18n -run TestCatalogs -args -catalog tr` writes
   `internal/i18n/locales/tr.json` with every message, empty; fill each in, keeping its verbs (see
   `internal/i18n/locales/README.md`). Run it again after changing messages: it adds the new ones and drops the old.
3. Add `{Code: "tr", Name: "Turkish", Native: "Türkçe"}` to `models.Languages`: the pickers in setup and Settings →
   Company list it, and agents are told to write in Turkish.

`make test` fails while a catalog lacks a message.

## Tests

`make test` runs everything CI runs. The runners' tests use stand-in scripts for `claude`, `opencode` and `codex`, so
they need none of them installed. The template gallery is tested with the templates in
`internal/store/testdata/templates`; any template added to `templates/` is checked by `go test ./internal/store` too (a valid agent, valid skills, a
description and a category).

## Releases

A release is an annotated tag on `main`, like `v0.1.2`, whose message is the release notes: what changed, for the
people who run Swarble. Settings → Updates links to them as "What's new". Pushing it has GitHub Actions
(`.github/workflows/release.yml`):

1. test Swarble, and build it for Linux and macOS, with read-only access;
2. make the release on GitHub as a draft, with the four programs, `SHA256SUMS`, the Mac app of the latest release,
   and `release.json`, which names the release that app came with;
3. build the Docker image from the code at the tag, for amd64 and arm64, and push it to Docker Hub as
   `swarblehq/swarble:<version>` (and `:<major>.<minor>` and `:latest`, unless it is a release candidate). The
   repository's secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` let it.

Then, on a Mac with Swarble's Developer ID certificate, in the apple repository:

- `make sign-swarble TAG=<tag>` signs swarble for macOS with the Developer ID and notarizes it. Swarble, the Mac app
  and install.sh install only a swarble for macOS signed so, and only a program `SHA256SUMS` lists.
- If the release changes the Mac app: `make version V=<version>` (committed), then `make release TAG=<tag>` and
  `make publish TAG=<tag>`, which add `Swarble.dmg` and `Swarble.zip` and name the app in `release.json`.
- Publish the draft: `gh release edit <tag> --draft=false --latest`.

After that, `install.sh`, `swarble update`, Settings → Updates and the Mac app find the new release, and
`https://swarble.com/download/<file>` sends to its files. Swarble for Mac carries no swarble: it downloads the latest
release the first time it opens, so most releases leave the app alone, and every release carries the newest app.

## Documentation

The documentation site, [docs.swarble.com](https://docs.swarble.com), is where users learn Swarble. When a change
alters what people see, configure or send to the API, update the docs page in the same piece of work.

## Pull requests

Keep a pull request to one change, with its tests, and run `make test` before you send it. By sending one, you agree
that your contribution is licensed under the [MIT license](LICENSE), as Swarble is.
