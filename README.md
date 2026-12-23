# Swarble

Your company's AI team, on your own server. Swarble is an office where people and AI agents work together: a small
company (1 to 20 people) installs it on a server of its own, its people sign in, start agents from templates, give
them tasks, and keep what they make. Everything stays in one folder on that server.

This is v0.1:

- **Install in one command** on a Mac, as a background service you manage with the `swarble` command, on a Linux
  VPS, with HTTPS from Let's Encrypt, or in Docker. Set it up and configure it in the browser, or from the terminal;
  an admin restarts it from its settings.
- **People:** the first person to open a new Swarble sets it up and becomes its owner. Admins invite the others by
  link. Four roles: owner, admin, editor and user. Each person has a title and a line about themselves, which every
  agent is told, and their Gravatar picture. Every run shows who started it.
- **AI:** agents run on [Claude Code](https://claude.com/claude-code) or [opencode](https://opencode.ai), headless.
  A runner thinks with the company's API key for its provider (Anthropic, OpenAI, Google, or Ollama on a computer of
  yours), which Swarble checks and keeps encrypted, or else with its own sign-in on this computer: Claude Code signed
  in with a Claude plan, say. An admin turns each runner on or off. Swarble has no agent loop of its own.
- **Computer access:** an admin decides what agents may do on the computer: files in their workspace and the
  company's files, or anywhere, commands in a sandbox or not (and which programs), the web (and which sites), and a
  browser.
- **Agents are folders of plain files**, started from templates in this repository: a code reviewer, an SEO expert,
  an ASO expert and a team lead. Each has a face and a color in the office, which people pick.
- **Skills in one click:** each skill of an agent is a button on its card and its page that runs it, asking first for
  what it needs, if anything (a page's address, say).
- **Home and the office:** Home is every agent's work as posts, and what people say to each other, the latest first,
  with what waits on you on top (**Needs you**) and a box to post a task to any agent, or a message to the people; a
  post opens on a page of its own, where its replies are comments and people reply. The office shows the agents as
  people at their desks, who work at their laptops while they have a task and stroll around when they don't, with
  their sounds, what they said that you haven't read in a speech bubble, and what keeps them from working on their
  plates; click one for its card, to give it a task or run a skill.
- **Tasks with files, and replies:** attach files to a task; reply to a finished run to continue the conversation.
- **Questions:** an agent that needs an answer to go on asks it as a form, with the choices it foresees and the one it
  would pick, for everyone or for one person, a form per issue, and waits: its name in the sidebar, its desk in the
  office, its post and Home's Needs you say so until someone answers, with a click for a short one, or cancels it.
- **Agents work together:** an agent gives a colleague the part of its task that is the colleague's job, hands it
  the whole task, or asks it a question. The colleague does it in the same post, as comments, the post says whom the
  work is with now, and once it is done its answer goes back to the agent that gave it, which goes on with the task.
  A **manager** runs the work of its team, those who report to it, a step at a time.
- **Budgets:** what agents may spend in a month, for all of them together and for each agent. Once a budget is used
  up, its runs wait for the next month, and a Claude Code run stops when it gets there.
- **Schedules:** an agent runs one of its skills, or a prompt, on its own: every few minutes or hours, every day, on
  weekdays, every week or month at a time, or on a cron schedule. The Schedules page lists every agent's.
- **Rules and memory:** the company's rules, which every agent follows; the company memory, memories written in
  Markdown and files that every agent knows, of which each task is told what fits its model's budget and what was found
  for it; each agent's own memory, what its work taught it, which it saves itself and people correct on its page; and
  a librarian, an agent that reviews the memory once a week and suggests changes for people to accept.
- **Code repositories:** on GitHub or another git host, or in a folder of the computer. Each agent picked for one
  works in a copy of its own, brought up to date before each task.
- **Integrations:** Jira, GitHub, Google Calendar, Apple Calendar (or any CalDAV server), Google Analytics, a mailbox,
  Slack and Telegram, connected once for the company and picked for each agent on its page. Agents get tools for them, which
  sign in for them: the tokens and passwords never leave Swarble.
- **Secrets:** passwords, tokens and keys for every agent's commands and scripts, as environment variables.
- **The company's files:** one folder that every person and agent shares, where people upload and attach files and
  agents put what they make: to browse, upload to, download from and delete from. It is a folder on the server that
  an admin picks, and updates never touch.
- **Artifacts:** pages agents publish for people to open again and again, such as a report, a dashboard or a feed's
  news. Each shows its data as it is when it is opened: Swarble fetches it again itself, without AI, from addresses on
  the web, integrations' tools that only read, and the company's files. Each change is a new version.
- **One data folder:** everything stays in a database and a folder on the server, which an admin sees and downloads
  as a backup.

Not in v0.1: boundaries between people (everyone signed in sees every agent and run), a cloud relay, runners on other
machines, and a phone app.

## Install it on a Mac

```sh
curl -fsSL https://raw.githubusercontent.com/swarble/swarble/main/install.sh | bash
```

Run it as yourself, without sudo. It installs Claude Code if it isn't there, then the `swarble` command in
`~/.local/bin`, and runs Swarble as a background service of yours (a launchd agent) that starts whenever you log in.
It asks whether to set Swarble up right there, in the terminal; then it opens it in the browser. From a clone of this
repository, `make install` does the same with the Swarble you built.

Then `swarble` is the command for all of it:

```
Get started
  install                    install Swarble as a background service that starts when you log in, start it, and open it
  setup                      set up a new Swarble here: the company's name, and you, its owner
  open                       open Swarble in the browser, starting it first if it isn't running

Run
  start                      start the background service
  stop                       stop the background service, until you start it again
  restart                    restart the background service, as after changing its settings
  status                     whether Swarble runs, where, and whether it is set up
  logs [-f]                  show Swarble's log; -f follows it
  doctor                     check this computer as Swarble's service sees it, and say what to fix
  serve [flags]              run Swarble in this terminal, until Ctrl-C

Manage
  config [set <key> <value>] show or change how Swarble runs: its address, data folder and runners
  password <email>           give someone a new password, as an admin who forgot theirs
  update [-force]            put the latest release of Swarble in this one's place, and restart the service
  uninstall                  remove the background service; the data stays
  version                    print Swarble's version
  help                       list these commands
```

- **`swarble open`** opens <http://localhost:7700>, starting Swarble first if it isn't running, and installing its
  background service if it isn't installed.
- **`swarble setup`** sets up a new Swarble from the terminal, as its setup page does: the company's name, and your
  name, email and password (`-company`, `-name` and `-email` give them; it asks for the rest).
- **`swarble config`** shows the settings, kept in `~/.swarble/config.json`; `swarble config set addr 0.0.0.0:7700`
  changes one, `swarble config unset addr` puts it back to its default, and `swarble restart` uses them. The keys are
  the flags of `swarble serve`: `addr`, `domain`, `data`, `claude`, `opencode` and `agent-user`.
- **`swarble doctor`** checks this computer as the background service sees it, with its settings and its `PATH`, a
  line per check (*ok*, *note* or *problem*, with what to do): the settings, the data folder, the database (opened
  read-only, for its schema only), `secret.key`, the company's files, the free disk, Claude Code and opencode
  (installed, their version, signed in), git, Node.js and Google Chrome for the browser, the service, and whether
  Swarble answers. It changes nothing, and exits with 1 if something is a problem.
- **`swarble update`** downloads the latest release for this Mac, as install.sh does, unless this is it, puts it in
  place of the swarble that runs, and restarts the background service with it (the runs going stop, as on `swarble
  restart`). `-force` installs it even then, and is needed to replace a development build (`make`, version `dev`).
- **The service** is `~/Library/LaunchAgents/com.swarble.server.plist`, which runs `swarble serve` with the `PATH` of
  the terminal that installed it, so that it finds the runners, git and node as you do. Its log is
  `~/Library/Logs/Swarble/swarble.log` (`swarble logs -f`). `swarble stop` keeps it stopped until `swarble start`, past
  a login too. Agents run as you.

## Install it on a server

On a Linux server (Ubuntu, Debian, Fedora and the like) with systemd, whose DNS name points at it and whose ports 80
and 443 are open:

```sh
curl -fsSL https://raw.githubusercontent.com/swarble/swarble/main/install.sh | sudo bash -s -- --domain swarble.example.com
```

It installs Swarble as a systemd service, and installs Claude Code and opencode. Then open
`https://swarble.example.com` and set it up right away: **whoever opens a new Swarble first becomes its admin**, so
don't leave a new server waiting.

- **Without `--domain`**, Swarble listens on `127.0.0.1:7700` only. Reach it through an SSH tunnel
  (`ssh -L 7700:localhost:7700 your-server`), or put an HTTPS proxy of your own in front of it.
- **`--binary path`** installs a binary you built (`make linux`) instead of the latest release; **`--version v0.1.0`**
  installs that release.
- **`sudo swarble update`** updates Swarble to the latest release and restarts its service; **run install.sh again**
  to update the runners too. The data stays.
- **`sudo swarble doctor`** checks the server as the service sees it: with the unit's flags, as `swarble`, with the
  agent user (its folders' groups and modes, and the runners' sign-ins as `swarble-agent`), and bubblewrap and socat
  for Claude Code's sandbox. Without sudo it says what it couldn't look at.
- **Set it up from the terminal**, instead of the browser: `sudo -u swarble swarble setup -data /var/lib/swarble`.
- **Back up** by copying `/var/lib/swarble`. **Logs:** `journalctl -u swarble -f`, or `swarble logs -f`;
  `sudo swarble restart` restarts it.

It makes two users. `swarble` runs the server and owns the data. `swarble-agent` runs the agents: it can read the
agents' folders and write in their workspaces and the company's files, and nothing else of Swarble's (see
[Security](#security)).

## Run it in Docker

With Docker and Docker Compose, from a clone of this repository:

```sh
docker compose up -d --build
```

It builds Swarble's image, with Claude Code and opencode in it, and runs it at <http://localhost:7700>, on this computer
only. Open it and set it up right away: **whoever opens a new Swarble first becomes its admin**. Then run the
`swarble` and runner commands in the container:

```sh
docker compose exec swarble claude auth login        # think with a Claude plan
docker compose exec swarble opencode auth login      # or with what opencode signs in to
docker compose exec swarble swarble setup            # set it up from the terminal instead
docker compose exec swarble swarble password you@example.com
docker compose logs -f swarble
```

- **Everything it keeps** is in the `swarble` volume, mounted at `/home/swarble`: Swarble's data folder
  (`~/.swarble`) and the runners' sign-ins. Back it up by copying the volume, or with Settings → Company → Advanced →
  *Download a backup*, which leaves the secrets' values out.
- **The runners are in the image**, so they update when it is built again: `docker compose build --pull` and
  `docker compose up -d`. They don't update themselves.
- **Agents run as the container's `swarble` user**, with the container as their boundary: there is no second user,
  as install.sh makes on a server.
- **A browser** for agents needs Google Chrome, which the image leaves out (Google makes it for amd64 only):
  `SWARBLE_WITH_CHROME=true docker compose up -d --build` puts it in.
- **HTTPS:** put a proxy of your own in front of port 7700, or have Swarble get a certificate from Let's Encrypt
  itself: `compose.yaml` says what to change.
- **`docker compose exec swarble swarble doctor`** checks the container. `swarble update` doesn't work there: a new
  image updates Swarble (`git pull`, then `docker compose up -d --build`).
- **Without Compose:** `docker build -t swarble .`, then
  `docker run -d --name swarble -p 127.0.0.1:7700:7700 -v swarble:/home/swarble swarble`. `make docker` builds the
  image too.

## Run it on your computer

You need Go 1.25+, Node 20+, and at least one runner: Claude Code (`claude`) or opencode, on your PATH.

```sh
make run        # builds the web UI, then runs Swarble in this terminal (swarble serve)
```

Open <http://localhost:7700> and set it up. On your own computer, agents run as you: Claude Code thinks with the
sign-in you have in it, if you have one (`claude auth login`). In VS Code, open the parent folder and press F5: that builds the UI, runs
Swarble under the debugger and opens the browser.

`make` builds `./swarble`, one binary with the web UI and the templates inside; `make install` installs it as on a
Mac, above. `swarble serve` runs it in the terminal. Its flags, each of which overrides its setting in
`~/.swarble/config.json` (`swarble config`):

| Flag | Default | |
| --- | --- | --- |
| `-addr` | `127.0.0.1:7700` | where to serve, over HTTP |
| `-domain` | none | serve HTTPS for this name on ports 443 and 80, with a certificate from Let's Encrypt; `-addr` is then unused |
| `-data` | `~/.swarble` | the folder of all Swarble's data |
| `-files` | `files` in the data folder | the folder of the company's files, which every person and agent shares |
| `-claude` | `claude` on PATH | Claude Code's executable |
| `-opencode` | `opencode` on PATH | opencode's executable |
| `-agent-user` | none | the user of this computer that runs agents (Linux only; install.sh sets `swarble-agent`) |

`swarble password <email>` gives that person a new password, which it prints, and signs them out everywhere: for an
admin who forgot theirs, run on the server (`sudo -u swarble swarble password -data /var/lib/swarble
you@example.com`).

To work on the UI with hot reload, run Swarble, then `npm run dev` in `web/`: Vite sends `/api` to Swarble.

## First steps

1. **Setup:** the company's name, and the first owner's name, email and password (at least 8 characters), on its
   page or with `swarble setup`.
2. **Settings → AI:** add an API key of the company's (pick a provider, and paste its key, which Swarble checks with
   the provider; set a spending limit for it in the provider's console), or sign a runner in as the user that runs
   agents. The page shows the command for this computer: `claude auth login`; on a server,
   `sudo -u swarble-agent -H claude auth login`; in Docker, `docker compose exec swarble claude auth login`. A key comes
   first.
3. **Settings → Computer access:** what agents may do on this computer.
4. **New agent:** start from a template or a blank agent, then go through its name and face, instructions, skills,
   what it thinks with and what it may do, a page each, and make it. Click it in the office to give it its first task, or run
   one of its skills.

## Agents

An agent is a folder of plain files, in the data folder's `agents/<id>/`. You can make one in the UI, or write it by
hand, copy it, and keep it in git: Swarble reads the folder before every run.

```
agents/code-reviewer/
├── AGENT.md                          who it is up top; its instructions below
├── skills/
│   └── pull-request-review/
│       └── SKILL.md                  a skill: its name and description up top; how to do it below
└── mcp.json                          tools from MCP servers, optional
```

`AGENT.md`:

```markdown
---
name: Code Reviewer
title: Reviews pull requests
avatar: f07             # its face in the office, optional: f01 to f32
color: teal             # its color, optional: blue, violet, teal, amber, rose, green, orange or slate
runner: claude          # claude or opencode
provider: anthropic     # anthropic, openai, google or ollama
model: sonnet           # as the provider names it; opencode needs one from its catalog
tools: [read, write, run, web]
repositories: [website] # the code repositories it works on, optional
integrations: [acme-jira] # the integrations it uses, by ID, optional
manager: true           # it runs the work of a team, optional
reports_to: lead        # the ID of its manager, optional
budget: 25              # the most its runs may cost a month, in US dollars, optional
context_window: 65536   # how many tokens its model takes at once, optional (see Rules and memory)
---

You review pull requests for a small team. Read the change, then the code around it…
```

- **Tools** are what the agent may do, the same for every runner: `read` files, `write` files, `run` commands, use
  the `web`, and use a `browser`. Without a list, it gets read, write and run. It gets only those that
  [Computer access](#computer-access) allows, and does them without asking anyone, since nobody is there to answer
  while it works.
- **Skills** are in the open [Agent Skills](https://agentskills.io) format, so skills written for Claude Code, opencode
  and other agents work as they are. The agent sees each skill's name and description, and reads its `SKILL.md`
  (and the other files of its folder) when a task calls for it. Each skill is also a button on the agent's page,
  which runs it: a run of its own, told the skill's instructions. A skill whose `SKILL.md` has an `argument-hint`
  (Claude Code's name for it: "the page's address") asks for that first, and the run is told it; one without runs
  in one click.
- **`mcp.json`** gives the agent tools from MCP servers, in Claude Code's format
  (`{"mcpServers": {"github": {...}}}`). Write it by hand; the UI lists the servers it has.

An agent works in a folder of its own, `workspaces/<id>/`, which only it sees: its scratch files and scripts. Its
memory is `MEMORY.md` and `memory-topics/` there (see [Rules and memory](#rules-and-memory)), its copies of the code repositories are in `code/`, and what its
runner keeps of its runs in `.swarble/` (hidden, as every name that starts with a dot). What it makes for people goes
in [the company's files](#the-companys-files), which every agent and person shares; so do the files people attach to
a task, in its `uploads/` folder, and the task names them by their full path. Agents made by
the first Swarble, whose `AGENT.md` names Claude Code's tools and no runner, still work.

### Templates

New agents start from the folders in [`templates/`](templates): each is laid out as an agent's folder, and its
`AGENT.md` adds a `description` for the person picking one and a `category`, its shelf in the gallery (`Marketing`,
`Engineering`), and may say `manager: true`, as the Team Lead's does. The gallery, the first page of making an agent,
searches them and shows them by shelf; a template's page lists its skills, and the agent starts with those left
checked. To add a template, add a folder and send a pull
request: `go test ./internal/store` checks that every template makes a valid agent with valid skills, a description
and a category.

## Runners and AI providers

| Runner | Runs models from | How Swarble runs it |
| --- | --- | --- |
| Claude Code | Anthropic | `claude -p --output-format stream-json …` |
| opencode | OpenAI, Google, Ollama, Anthropic | `opencode run --standalone --format json --auto …` |

Each run is one child process, in the agent's workspace, with the company's files beside it, the task on stdin, and
nothing else of this computer's: no other API keys, settings, `CLAUDE.md` files, skills, memory or MCP servers.

**What a run thinks with.** Settings → AI lists the runners on this computer: where each is installed, its version,
what it is signed in to by itself, and so what it thinks with for each provider (**Check again** checks them anew).
Each has a switch, on until an admin turns it off: the runs of agents on a runner that is off fail, and say so, and
its agents show what they need in the office. A runner that isn't installed can't be turned on: the page says how to
install it, as the user that runs agents, and has a button that restarts Swarble, which then finds it.
A run thinks with:

1. the company's **API key** for its agent's provider, if an admin added one: paid as you go, by the company. Claude
   Code then runs with `--bare`, which reads only `ANTHROPIC_API_KEY`; opencode gets the key in its settings. The
   runner keeps its sessions in the workspace's `.swarble/` folder (`CLAUDE_CONFIG_DIR`, `OPENCODE_DB`), with the
   rest of the company's data.
2. or else the runner's **own sign-in** on this computer, as the user that runs agents: Claude Code signed in with
   `claude auth login` (a Claude plan, or an Anthropic Console account), opencode with `opencode auth login`. Usage
   counts against that account. Claude Code then runs without `--bare`, with none of this computer's settings
   (`--setting-sources ""`), MCP servers (`--strict-mcp-config`) or `CLAUDE.md` files (`claudeMdExcludes`, but those of
   the code repositories), and without a memory of its own (`autoMemoryEnabled: false`). A runner signed in by itself
   keeps its sessions in its own folder (`~/.claude`, opencode's), outside Swarble's.
3. Ollama, on a computer of the company's, at the address an admin gave.

An agent that has none of these can't run, and says so.

- **Claude Code** gets the agent's instructions, and what it knows (below), in `--append-system-prompt`, its tools in
  `--tools`, what it may do without asking in `--allowedTools` and `--settings`, the company's files in `--add-dir`,
  its skills in `--plugin-dir` and its MCP servers in `--mcp-config`. Commands run in Claude Code's sandbox, unless an admin lets them run without it (on
  Linux the sandbox needs `bubblewrap` and `socat`, which install.sh installs).
- **opencode** reads its settings from the folders it works in, so before each run Swarble writes the agent into the
  workspace's `.opencode/` folder: `opencode.json` with what it may do (permission rules, of which the last that
  matches decides), its MCP servers and its provider; `swarble.md` with its instructions and what it knows; and a copy
  of its skills. The next run writes it anew. Its permission rules let it out of the workspace only into the
  company's files.

**What an agent is told** before each task, in this order: who it is, the company's rules, its instructions, what it
may do on this computer, the company memory as its budget allows, its colleagues (the other agents, with their
titles and skills, and which are on its team or its manager), how to publish artifacts, what it can do with each of
its integrations, the names of its secrets with what each is for, its own memory, its copies of the code
repositories and how each is, and what Swarble found in the memory for the task. What changes from task to task comes
last, so that the start stays the same and the AI providers' caches reuse it. Before each run, Swarble copies the company memory into the
workspace's `.memory/` folder (the files that changed since the last copy), so both runners read it without
reaching outside the workspace.

A **reply** continues the runner's session: `--resume` for Claude Code, `--session` for opencode. An opencode session
whose last run filled more than 60% of its model's context window isn't continued: the reply starts a fresh one, told
what the conversation started with and the agent's last reply in it (Claude Code makes room in a long session itself).
A run reports its steps (what the agent says, the tools it uses) as they come, then its reply, its cost and the
tokens its model read, in all its calls and in its last one, which show in the post's details. Replies show as Markdown,
and one of the company's files that the agent links by its path there (or its full path) opens from its reply.

An agent is told the people of the office (their names, roles, titles and what they say about themselves) and who
gave it the task, and that people can answer its reply. When it can't do a task without their answer, or the task
asks it to ask them something, it ends its reply with the question as a **form**, in a tag of its own:

```
<question to="Ada" ref="PROJ-123">{"title": "Claim the free profile?", "about": "What the answer decides.",
"fields": [{"kind": "single", "options": [{"label": "Yes, claim it", "detail": "I'll move PROJ-123 to Todo"},
{"label": "No, skip it", "recommended": true}]}]}</question>
```

- **`to`** is `everyone`, or the name (or first name) of one person; a name of nobody asks everyone. A question for a
  colleague goes with `ask_colleague` instead.
- **`ref`** is the issue it is about, a key or a link. An agent asks about each issue apart, a form each, at most 5 in
  a reply; each is answered on its own, and its answer comes back to the agent at once, while the others still wait.
- **The form** has a `title`, the question in a few words, `about`, what the answer decides, and `fields`: a choice
  among `options` (`single` or `multiple`, with `other` to write in another, each option with what it leads to,
  `detail`, and the one the agent would pick marked `recommended`), or words (`text`), each `optional` or not, at most
  5. Anyone can add a note to an answer. A form that isn't JSON is a question in words.
- The line `<waiting-for-answer/>` that agents ended a question with before forms still works: a question answered in
  words. Any model writes a form as well as another: it is plain text.

Swarble takes the forms out of the reply, and the run **asks** (`asking` in the API) while one of its questions is open.
A question shows everywhere: a "?" beside its agent in the sidebar; in the office, a "?" over its agent, who waves now
and then and stays at its desk, and a plate in front of the desk that opens the question; on its post, and on Home
under **Needs you** for the person it asks (or everyone), where a short one, one choice among a few, is answered with a
click; on the post's page, as a form to fill in, with the choice the agent would pick marked *Suggested*. **Send
answer** gives the answer to the agent as a reply ("Ada answered your question …"), and the agent's next runs there
are told which of its questions still wait, so it doesn't ask them again. A reply written on the post answers the open
questions of the agent it goes to. **Cancel** closes a question without an answer: nobody does what it was about.
Once the agent waits for no other answer in the post, its part ends: the post's own agent's, the whole post, as **Stop
all** does; a colleague's, its part, which goes back to whoever gave it, saying the question was cancelled.

### Agents work together

Every agent can pass every other agent work. Each run gets three tools for it from an MCP server Swarble serves for
that run only, as it serves the tools of integrations (`mcp__swarble__give_work` and the like in Claude Code), and the
agent is told of its colleagues: their IDs, names, titles and skills.

- **`give_work`** gives a colleague a part of its task, when that part is their job: what to do, with all they need
  to know (they don't see the conversation), one of their skills if one fits, and the company's files it needs, by
  their paths: the colleague reads them where they are, with nothing copied. Its answer comes back.
- **`hand_over`** hands a colleague the whole task, when it is theirs rather than the agent's: they take it from
  there, and their reply is the answer to it. Nothing comes back to the agent that handed it over, which does no more
  of it; but if that agent was on a part a colleague gave it, what came of the task goes back to that colleague, as
  the agent's own answer would have. An agent can't hand a task over while it waits for work it gave, nor pass
  anything more in the run that handed it over.
- **`ask_colleague`** asks a colleague a question the agent needs answered to go on: the one that gave it its work,
  when it can't tell what it wants, or one who knows. The colleague answers from what it knows, without doing the
  task, and the answer comes back. A colleague that waits for work it gave can be asked, so that a colleague asks the
  agent that gave it the work; one at work on its own part of the task, or answering another question, can't. An agent
  answering a question can ask in turn, but passes no work.

Then the agent ends its run, saying what it passed to whom; it doesn't wait for it while it runs.

The colleague works on it in the same post, as a comment ("Writer → Analyst: …", with *asks* or *hands over* beside
it for a question or a hand-over) with its answer under it, in a session of its own: each agent in a post continues
its own. Its run is told who passed it the work, and that its reply goes back to them, or is the answer to the task; it is recorded as started by whoever started the task. It may ask the people something, as any
agent may, or give a colleague of its own work in turn. Once it is done (its last run there has ended without
asking anything, and what it gave in turn came back), its answer goes back to the agent that gave the work: Swarble
queues a run of that agent in its own session with the answer and the paths of the company's files the colleague
made. An agent that gave several colleagues work gets their answers together, once all are done. Work that failed, was stopped, or whose colleague was removed goes back too, saying so.

While the work is passed, the post says whom it is with now (**With Analyst**), on Home and on its page, and a reply
goes to that agent; the agent that waits shows a clock beside its name in the sidebar, at its desk in the office and
on its card, which open the post. In the office, an agent that gives a colleague work gets up, walks over to its
desk with the papers, hands them over and walks back. A post shows on the Activities tab of every agent that worked
in it. Its page shows **how the work went**: who asked the agent that started it, and under it what each agent passed
a colleague (a part, or a task it *took over*, or a question it *was asked*), under what it was on when it passed it,
with how each stands (working, waiting to start, asking the people, waiting for its own colleagues, handed to
someone, done, answered, couldn't finish, stopped); a click on one shows its comment. An agent that handed a task
over doesn't wait for it: no clock.

**Stopping.** Stopping a run stops the work it gave colleagues too, and what they gave in turn: that work ends as
stopped, and nothing of it goes back. Stopping a colleague's run stops only it: its work goes back, saying it was
stopped, and the agent that gave it decides what to do. **Stop all**, on the post's page while work passed in it goes
on, stops every run in the post and all the work given there.

So that agents can't keep each other busy, work goes at most 3 steps from what a person or a schedule started (a
hand-over is no step: the colleague takes the place of the agent that handed it over), a task has at most 10 pieces of
work and questions passed in it, an agent can't pass itself work, and a colleague that is already on a part of the
task, or waits for one, can't be given another until it is done. Nor can an agent whose budget, or the company's, is
used up (see [Budgets](#budgets)). The tool says so, and the agent does that part itself.

### Managers

Any agent can be a **manager**, which runs the work of its team: those who report to it. Both are on the agent's edit
page, under **Team**: *It is a manager*, and **Reports to**, which lists the managers, but none that reports to the
agent, however far down. The Team Lead template makes a manager. An agent that stops being a manager, or is deleted,
leaves those who reported to it reporting to its own manager, if it has one. The agent's page and its card in the
office say whom it manages, or whom it reports to.

A manager is told its team, and that its job is to pass the work on, not to do it: it gives each step to whoever on
the team fits it, even a step it could do itself, and does a step only when nobody on the team fits. Each time work
comes to it, from people or back from its team, it decides only the next step, by how its instructions say work goes
through the team: give it to whoever on the team does it, ask the people, or finish the task, passing on what its
team made and saying who did what (writing it up is a step for the team too). What it gives its team comes back to it to decide again, so a step that
finds something new changes what comes next. Its instructions say how work goes through its team, in plain words
("research first when a task needs facts; then the writing; then a check"). Those on its team are told who their
manager is, that what it gives them goes back to it, and to ask it when they can't tell what it wants. A manager may
give its team 30 pieces of work in a task, on top of the 10 for the rest, since running their work is its job.
Any agent can still give work to, and ask, any other, on a team or not.

### Budgets

A **budget** is the most agents' runs may cost in a calendar month (in the server's time zone), in US dollars. The
company has one for all its agents together, which an admin sets in **Settings → Company**, where everyone sees what
agents spent this month against it; and an admin can give each agent one of its own, on its edit page under
**Budget**. A run costs what its runner reports; with a runner's own sign-in, which a plan pays for, that is what the
run would have cost with an API key.

Once a budget is used up, a run of the agents it covers doesn't start: it fails, saying whose budget is used up and
where an admin raises it. Schedules skip their times until then, an agent can't be passed work, and the agent's page
and its card in the office say so. A Claude Code run is told what the budgets leave (`--max-budget-usd`), and stops
when it gets there; an opencode run can't be held to it while it runs, so it can go past it once. The agent's page
shows what it spent this month, against its budget if it has one.

## Computer access

Settings → Computer access, for admins: what agents may do on the computer Swarble runs on. Each agent gets only the
tools picked for it among those allowed here.

- **Files:** in their own workspace and the company's files only, or **anywhere on this computer** that the user that
  runs them can reach, by full path (your projects, say). Either way, never Swarble's database, `secret.key` or
  certificates, nor the other agents' folders and workspaces (their sessions and browser sign-ins are there), and never
  changing the agents' folders or the company memory.
- **Commands:** on or off; **in a sandbox** (Claude Code's: they change only the workspace and the company's files,
  and the same rules keep them from reading Swarble's data) or without one, as you would in a terminal; and **only
  these programs** (`git, npm`), or any. opencode has no sandbox, and keeps to the list: its own tools keep to the
  rules above, but its commands read what the user that runs agents can. Nobody is there to approve a command, and Claude Code holds back some it won't run unasked, such as one of
  many lines: so an agent that runs commands is told to keep each to one line, to write a script to a file in its
  workspace before running it, to keep temporary files in its workspace, and to try another way if one is refused.
- **The web:** on or off, and **only these sites** (`github.com`, `*.acme.com`) for the pages agents read.
- **A browser:** Playwright's MCP server (`npx @playwright/mcp`) driving Google Chrome, which needs Node.js and Chrome
  on the computer: agents open pages, click, type and take screenshots, saved in the company's files' `browser/`
  folder, which their replies show. Each agent has a profile of its own (`.swarble/browser`), so what it signs in to
  stays signed in. Its window shows on the computer's screen if the admin says so.

On a server set up by install.sh, agents run as `swarble-agent`, which can't read Swarble's data; on your own
computer they run as you, and only the runners' rules keep them out of it: Claude Code's for its commands too,
opencode's for its tools only.

## Code repositories

Settings → Code repositories: the code agents work on, which admins add, each with a name (its folder's): **on GitHub
or another git host**, by its HTTPS address (with a token for a private one) or its SSH one (with the SSH keys of the
user that runs agents), or **a folder on this computer** that is a git repository. Swarble checks that it reaches it,
as the user that runs agents, before it adds it (**Save it anyway** adds one it can't reach now).

Everyone picks the repositories of an agent in its settings. Each agent has **a copy of its own**, a git clone in its
workspace's `code/<name>`, made the first time it runs with it. Before each run, Swarble fetches, and brings the copy
up to date while it is on the repository's branch with nothing of the agent's in it; a copy with the agent's work in
it (changes not committed, commits not pushed, a branch of its own) is left as it is. The agent is told how each copy
is. It changes code on a branch of its own, commits there, and pushes it when it can: with the repository's token
(which its runs have, in `GIT_CONFIG_*` variables, out of any command line), or to the folder it was cloned from,
where people merge it. Removing a repository leaves the agents' copies in their workspaces.

## Integrations

Settings → Integrations: the company's connections to outside services, which admins add and everyone sees. Each
kind has a guided form that tests the connection before saving, and lists what the account can see, to pick what
agents work on:

- **Jira:** a Jira Cloud site, with an Atlassian account's API token, and the projects agents work on. Agents search,
  read, create and update issues, move them through their workflow, comment, and download and attach files.
- **GitHub:** a fine-grained access token, and the repositories agents work on. Agents read and search repositories,
  issues and pull requests, open and change issues, open pull requests and comment. They can't merge, and the token
  doesn't reach git: to push code, give the agent a code repository too.
- **Google Calendar:** a Google Cloud service account's key, and the calendars shared with it. **Apple Calendar:**
  iCloud's calendars with an app-specific password, or any CalDAV server's (Fastmail, Nextcloud…). Agents find, read,
  add and change events; they can't delete events or invite people.
- **Google Analytics:** a Google Cloud service account's key, from a project with the Google Analytics Data and Admin
  APIs turned on, which you add to your properties as a Viewer (Admin → Property access management); **Connect**
  checks it can read them and lists the properties it sees, to pick those agents work on (none picked is every one).
  Agents only read: they list the properties with their websites and apps, key events and custom dimensions and
  metrics, look up the dimensions and metrics a property has, run reports over one date range or two to compare
  (filtered, ordered and with totals, with the exact dates and what Google Analytics notes about sampling and
  thresholds), and see who is on the site or app in the last 30 minutes. A report of more than 500 rows is saved as a
  CSV file in the company's files, under `google-analytics/`.
- **Email:** a mailbox over IMAP with an app password (Gmail, iCloud Mail, Fastmail, Yahoo, Zoho or any other). Agents
  search, read, sort and move mail and save drafts; they send only if the integration allows it, and never delete.
- **Slack:** a Slack app the company makes for Swarble from a ready manifest (the form links to Slack's page with it
  filled in) and installs in its workspace, then its bot token, and the channels agents may use. Agents read channels
  and threads, post in their own names, react, and find people.
- **Telegram:** a bot the company makes with @BotFather, then its token. People add the bot to groups with a link
  from the form, which works once, for an hour, and links that group. Agents send messages and files to the linked
  chats and read what was said there in the last 24 hours, which Swarble keeps for them.

Neither Slack nor Telegram needs an address the internet reaches: Swarble calls them, and hears the Telegram bot by
asking Telegram for its updates. There may be several of a kind, like two Jira sites. An integration's ID is made
from its first name (`acme-jira`) and never changes, nor is it used again once removed.

Everyone picks the integrations of an agent on its edit page, under Integrations; its `AGENT.md` lists them by ID.
Each run of the agent gets **tools for each**, as MCP servers that Swarble serves itself, for that run only, on an
address of this computer (`127.0.0.1`) with a key of the run's in it, and the agent is told what it can do with
each. The tools sign in with the integration's settings inside Swarble: its tokens and passwords never reach the run,
its files or its environment, and the address answers nothing once the run has ended. The files the tools save (a
Jira attachment, an email's, a large Google Analytics report) or send (to Jira or Telegram) are the company's files only: they go through an
`os.Root` of its folder, so no path or link reaches outside. Removing an integration takes it off every agent.

## Secrets

Settings → Secrets, for admins: passwords, tokens and keys that agents' commands and scripts need, such as
`SENTRY_AUTH_TOKEN` for sentry-cli or `STRIPE_API_KEY` for a report script. Each has a name, the environment variable
it is in (capital letters, digits and underscores; not one that changes how programs behave, like `PATH` or
`NODE_OPTIONS`, nor one Swarble or the runners set), what it is for, and its value. Every run of every agent gets each
as an environment variable, and is told its name and what it is for, never its value. The value is kept encrypted,
shown again only as a hint of its last 4 characters (`…cdef`, and only for a value of 16 or more), and replaced
but never read back. A backup holds every secret, with what it is for and its hint, but never its value: restored,
each is marked as having none, and agents don't get it until an admin enters it again.

## People

The first person to open a new Swarble sets it up and becomes its owner. Admins invite everyone else with a link
that works once, for 7 days, with the role they pick. Swarble sends no email: an admin copies the link and sends it.
Someone who forgets their password gets a new invite link; an admin or an owner who forgets theirs gets a new password
on the server, with `swarble password <email>` (see [Run it on your computer](#run-it-on-your-computer)).

Each role does everything the ones after it do:

- **Users** work in the office: give agents tasks, answer their questions, reply, stop and retry runs, say something
  to the people on Home, and upload files.
- **Editors** also make, change and run agents (their skills too), their skills and schedules, the company memory
  and each agent's own, accept or decline the librarian's suggestions, and delete files and artifacts.
- **Admins** also manage people and invites (but owners), AI, computer access, code repositories, integrations,
  secrets, the budgets, the rules and the server, and delete agents (at the foot of an agent's edit page).
- **Owners** also manage the owners, and reset the server. There is always one at least: the last can't stop being
  one, or leave.

Pages show only what a role may do, and the API refuses the rest. A Swarble from before roles made its first admin
the owner, its other admins admins, and its members editors.

Everyone changes their own name, password and **profile** in Settings → My account: their title, what they do in a
few words (at most 60 characters), and what they say about themselves (at most 500), which every agent is told, so
it knows whom to ask what. An admin changes anyone's on Settings → People (an owner's only as an owner). People show
as their [Gravatar](https://gravatar.com) picture, which the browser fetches by a hash of their email, over their
initials, which show when they have none. A click on a person, on a post or a message, opens their card: their
picture, name, title, role and what they say about themselves, the questions agents wait for their answer to, and a
box to say something to them on Home.

## Home

**Home**, at the top of the sidebar, is where Swarble opens: every agent's work as posts, and what people say to each
other, where something happened last first. On top, **Needs you** lists the questions agents ask you, or everyone,
the oldest three first (**and N more** shows the rest): a short one, one choice among a few, is answered right there
with a click, the one the agent would pick marked *Suggested*; another opens its post, to answer it. Under it, a box
posts a new task, with files if need be, to the agent picked beside it, or, with **People** picked, a message to the
people, which no agent answers: typing @ names someone (@Ada, or @Ada Lovelace), and the message says whom it names.
Its writer, or an admin, deletes it. While Home shows, what agents said is read, and their speech bubbles in the
office go.

A post shows its agent and when, who asked it what (or the skill they ran, and for what; a run that started on a
schedule has a calendar mark in its corner, which says when the schedule runs and who set it up, and opens the agent's
schedules), the agent's answer, cut to a few lines with *See more*, the files the run made
(pictures as they are, others as chips; those the answer already shows are left out), its latest reply, and how many
replies and files it has. Replying happens only on the post's own page, which a click on the post opens
(`#/posts/<id>`, or `#/posts/<id>/reply` to land in the box): the post in full, with the files given and made and the
steps the agent took, then each reply as a comment with the agent's answer under it, then the box to reply in, and the
details of each run (who started it, when, how long it took and what it cost). Home follows runs as they go, and older
posts load on demand.

A run's files are the company's files written while it ran, but the hidden ones, `uploads/`, where the files people
give go, and those given with the task. Agents share the folder, so a run that goes on beside another may show what
the other made too.

## The office

**Office**, under Home in the sidebar: the agents at their desks. An agent with a task works at its laptop, its desk
lit and what it works on in front of it, with how many tasks wait their turn after it ("· 2 next", in red once one has
waited 10 minutes), and a tick shows over it for a few seconds once it is done; once it has more than two tasks, its
name says how many. What an agent said that you haven't read shows in a speech bubble over its head, the oldest with a
count; opening its card, its page or a post of it reads it. While an admin has turned its runner off, it dozes, in
grey, with a "zz", and a bar over the office says which runner, and where to turn it on. What keeps it from working
is on the plate in front of its desk, which goes to the fix: **Needs setup** (its runner isn't installed, or it has
nothing to think with), **Budget used up**, or, in amber, a tool it has that Computer access turns off (**Its browser
is off**) while the rest of its work goes on. The office has its sounds, made as they play: footsteps, the coffee
machine, the water cooler, the printer, a marker, a chat at a colleague's desk, the sofa, a page, the watering can, keys
at the desks of those at work, and a chime when an agent says something, a "hm?" when it asks, a ding when it is done
and a bonk when a run fails, each from its side of the room. They are off until someone turns them on with the button
at the office's top left, and that choice is kept in the browser. An idle one sips
its coffee, reads, checks its phone, and gets up for a stroll: one goes soon after the office opens, then now and then,
to the coffee corner, the water cooler, the printer, the whiteboard, a window, a colleague's desk, the sofa, the
bookshelf or the plant. One that waits for an answer waves, a "?" over its head, and its plate opens the question. One
that can't work says what it needs. Clicking an agent opens its card: the question it waits for an answer to, what it
is doing (with Stop) or its last answer, a button for each of its skills, a
box to give it a task, and the way to its page. Its page has four tabs: **Activities** (a box to give it a task, and
its posts, as Home shows them), **Skills** and **Schedules**, each with how many it has, and **Memory**; and
**Edit**, its settings, at whose foot an admin deletes it. Its runner is picked from those installed and turned on.

## Schedules

**Schedules**, under Office in the sidebar: what each agent does on its own, by agent. A new schedule's dialog picks the
agent first, then what it does: **Run a skill**, one of the agent's skills (with what the run is for, when the skill
asks for something), or **Write a prompt**, written once:

- **every** so many minutes, hours or days; **every day**, **on weekdays**, **every week** on a day or **every
  month** on a date, at a time, in a time zone (the browser's, to start with); or **on a cron schedule** of five
  fields (`*/30 9-18 * * 1-5`).
- Each time it is due, Swarble queues a run of it, given by whoever made the schedule, which is a post in the agent's
  activities and on Home, with a calendar mark in its corner that says when it runs. A time that comes while the schedule's last run still goes is
  skipped; one that came while Swarble was stopped runs once, as it starts.
- **Run now** runs it once, as whoever clicks; **Pause** stops it until **Resume**; **Edit** changes or deletes it.
  Deleting it, or its agent, leaves its runs.

Each agent's Schedules tab lists its own, and adds one. Everyone can make, change and delete schedules.

## The company's files

The company's files are one folder that every person and agent of the office shares: what people upload, or attach to
a task (in `uploads/`), what agents make, the screenshots of their browser (`browser/`), and the attachments their
integrations save. It is the data folder's `files/`, or another folder an admin picks with `swarble config set files
<folder>` (then `swarble restart`): a folder of its own on a disk that is backed up, say. Updating Swarble never
touches it; a [reset](#resetting-the-server) deletes it, once the admin accepts that.

- **Settings → Files** shows it a folder at a time (**Folders**) or every file, the newest first (**Recent**), found
  by name or by kind (images, other files): see a file, download it, delete it, or upload files into the folder open.
- **Agents** work in a workspace of their own, which only they see, and put what they make for people in the
  company's files, in a folder that fits it. Claude Code gets the folder with `--add-dir`, opencode with a permission
  rule. An agent links a file in its reply by its path there, and the reply opens it; one that names a file by its full
  path is shortened to that.
- **Passing work** to a colleague passes the paths of the files it needs, not copies; the files the colleague made come
  back the same way.
- Two agents may change the same file: the last one wins. An upload whose name is taken gets a number, like
  `report (2).pdf`.

## Artifacts

An artifact is a page an agent publishes for people to open again and again: a report, a dashboard, the news of an
RSS feed, a small web app. Ask for one ("make a page of our industry's news, to keep"), and the agent writes the page,
publishes it, and links it in its reply. **Artifacts**, third in the main menu after Home and Office, lists them, the one published last first;
everyone signed in sees every one, as they see the company's files.

- **Fresh data, without AI.** A page's data comes from its sources, each under a name the page gets it by. Swarble
  fetches them itself, with no agent and no AI, when someone opens the page and its data is older than the page's
  refresh time (15 minutes unless the agent picks another, from 1 minute to a week), and when someone clicks
  **Refresh**. A source that can't be fetched keeps what it gave last, and the page says so. A source is one of:
  - **an address on the web**, fetched with GET: an RSS feed, a JSON API, a CSV. It follows the web rules agents have
    in Computer access (none without the web, only the sites listed if some are), and never reaches this computer or a
    private network. The address and its headers may use a [secret](#secrets) as `${NAME}`, such as an API's key:
    Swarble puts its value in, and the page never sees it;
  - **a tool of an integration** the agent uses, one that only reads, such as Jira's search: opening a page changes
    nothing anywhere. The page keeps it as long as the integration is there;
  - **one of the company's files**, such as a CSV someone keeps up to date.
- **What changes it is the agent.** Reply to the post, or ask any agent: it opens the artifact (a copy of its files
  in its workspace), changes it and publishes it again, as a new version. **Details** lists where the data comes from
  and every version, and goes back to an earlier one, as a new version too. A page that needs an agent's own work
  each time, such as a summary of the news, is one an agent publishes again, on a [schedule](#schedules) say.
- **The agent's side.** Every run gets Swarble's own tools for it: `preview_sources` fetches sources once, as the
  page will get them; `publish_artifact` publishes a folder with an `index.html` (or one HTML file) from the agent's
  workspace or the company's files, with its sources, fetching them once first; `list_artifacts` and
  `open_artifact`. The page gets its data with `swarble.onData((data, info) => …)` from Swarble's helper, which
  every page loads first, and may draw charts with Chart.js, at `/artifact-lib/chart.umd.js`.
- **Sandboxed.** A page is an agent's code, so it runs in a frame with an origin of its own and reaches nothing but
  its own files and its data, which Swarble's UI hands it: no fetch, nothing from other sites, no script but its own
  (see [Security](#security)). Its links open in a new tab.

## Rules and memory

What every agent follows and knows.

- **The rules** are the company's, in Markdown (up to 16 KB), in Settings → Company: every agent is told them in full
  before every task, ahead of its own instructions. Admins change them; everyone reads them.
- **The company memory**, Settings → Memory, is the data folder's `memory/`: memories, Markdown files written in the
  UI (**New memory**), and files people upload, as cards in a grid (drop files on it to upload them; a card opens a
  memory in its editor, or a file to see and download). Write what a new teammate would need to know. Agents can't
  change it. Every save of a memory is kept, the last 50 of each: its **History** brings one back.
- **Each agent's own memory** is in its workspace: `MEMORY.md`, a short index of what its work taught it that helps it
  later (what someone prefers, a decision that was made, where something is, a mistake not to make again), and topic
  files in `memory-topics/` with the details, which `MEMORY.md` points to. The agent saves each as it learns it, with
  the `remember` tool, which adds the day and the post it comes from; what a new fact makes untrue goes to
  `memory-topics/archive.md`, with the day it went. People read it on the Memory tab of the agent's page, correct it,
  or clear it; the agent goes by what they write.

### What an agent is told of the memory

Not all of it: before every task, an agent is told as much of the memory as its **memory budget** allows, so that a
"hello" doesn't carry the whole memory, and a model with a small context window, such as a local one, still has room
to work. The budget is 5% of the model's context window, a token counted as 3 bytes, and at most 12 KB: half for the
company memory, a quarter for the agent's own `MEMORY.md`, and a quarter for what was found for the task. The context
window is the agent's `context_window`, or else what Swarble supposes: 200,000 tokens for Anthropic's models
(1,000,000 with `[1m]`), 128,000 for OpenAI's and Google's, and 32,000 for any other.

- **The company memory**: the memories marked *In every task* (`always: true`), in full; then those marked *When it
  fits* (the default), in full, by name, as long as they fit; and an index of the rest, a line each: a memory's
  description (or its first line), and an uploaded file's. Settings → Memory shows how much of the budget that takes,
  and each card how it is told: *Every task*, *Index*, or *Searched* for one that doesn't fit in the index.
- **Its own memory**: `MEMORY.md` as far as it fits, and the names of its topic files. One longer than that is cut,
  and the agent is asked to move its details into topic files.
- **What was found for the task**: before the run, Swarble searches the company memory and the agent's own memory for
  the task's words, and tells it the best pieces that fit. A greeting finds nothing.

Agents find the rest themselves: they read it in the copy in their workspace, or search it with `search_memory`, which
also searches the office's posts, and read what they find with `read_memory`. The search is Swarble's own, with no AI
provider: SQLite's full-text search on the data folder's `index.db`, without case or diacritics ("musteri" finds
"Müşteri"), finding a word inside another ("fiyat" finds "fiyatlarımız"). It finds words, not meanings, and not across
languages: a question in Turkish finds a memory in English only by the words they share. Of uploaded files, it reads
those in text (Markdown, text, CSV, JSON, YAML, HTML and XML), and of the others their name and description.

### The librarian

An admin turns the **librarian** on in Settings → Memory and picks the agent that does its work. Once a week (or with
**Review now**), that agent reviews the memory, in a run of its own with tools only that run has: it describes the
uploaded files nobody described, and suggests changes to the memories: where they say different things, are out of
date or repeat each other, and what the agents learned in their work that the whole company should know. It changes
no memory itself: anyone of the office accepts or declines each suggestion, with what it would change, in Settings →
Memory → Suggestions. It is off until an admin turns it on, and its runs count against the budgets like any other.

### Memory format

The memory's files, its tools and its API are a contract that only grows: every later Swarble reads what an earlier
one wrote, and an earlier one opens what a later one wrote. So:

- **Only additions.** A field, a file, a tool, an argument or an API field is never renamed, removed, or given another
  meaning. **A field that isn't there means what it meant before it existed.** A database migration only builds on
  the ones before it (a test opens a database of every earlier version).
- **What Swarble doesn't know stays.** Saving a memory keeps the front matter fields Swarble doesn't know, and an
  update that leaves an API field out (as a client older than the field does) keeps its value.
- **What can be made again is a cache.** What people or AI wrote is kept in the files or the database, and backed up.
  What Swarble can make again without AI, such as the search index (`index.db`) and the text read out of files, is a
  cache: it carries a version, is made again from nothing when its version changes, and is left out of backups. How it
  is made, how much an agent is told and the prompt's words may change in any version.

What it is now:

- **A memory** is `memory/<name>.md`, Markdown; a memory without front matter is all text. Its front matter may have
  `description` (a line for the index) and `always` (`true`: in every task; `false`: only by its line in the index;
  none: when it fits).
  ```markdown
  ---
  description: Our prices, plan by plan
  always: true
  ---

  # Pricing
  ```
- **An uploaded file** is any other file in `memory/`; what it is (its description, and whether the librarian wrote
  it) is in the database's `memory_files`. A memory's versions are in `note_versions`; the librarian's suggestions in
  `memory_suggestions`; whether the librarian is on, and its agent, in the `librarian` setting.
- **An agent's own memory** is `MEMORY.md` and `memory-topics/<name>.md` in its workspace, Markdown; a line the
  `remember` tool writes is `- <fact> (<day>, [post <id>](#/posts/<id>))`.
- **The tools** every run has: `search_memory` (`query`, and `scope`: `company`, `own` or `posts`), `read_memory`
  (`ref`, as `company:<file>`, `own:<path>` or `post:<id>`) and `remember` (`fact`, `topic`, `replaces`); and the
  librarian's run: `describe_memory_file`, `suggest_note`, `suggest_delete` and `read_agent_memories`.
- **An agent's** `context_window` in `AGENT.md`, and a run's `input_tokens` and `context_tokens`.

## Restarting

Settings → Company → Advanced → *Restart Swarble*, for an admin: Swarble stops, as it does on Ctrl-C (the runs going
stop; those queued wait), and starts again as a new run of the same command, with the binary on disk now and its
settings as `swarble config` has them, so it finds a runner installed since it started. It keeps its process ID, so
launchd, systemd and Docker see it go on running. It is back within seconds, and the page says so. The AI page has
the same button beside a runner that isn't installed.

## Resetting the server

Settings → Company → Advanced, where the data folder is too → *Reset the server*, for an admin who types the company's
name and accepts, ticking a box of its own, that **all of the company's files** go too: the dialog says so, with how
many there are and the folder they are in, and the server refuses a reset without it. It stops every run and deletes
everything Swarble keeps: people and sign-ins, invites, settings, the AI providers' keys, the secrets, the code
repositories, the integrations, agents with their workspaces, schedules, runs, the artifacts, the company memory with
its history and the librarian's suggestions, the search index,
and every one of the company's files, wherever their folder is. It makes a new `secret.key`. The next person to open Swarble sets it up
again, as on a new install. The HTTPS certificates stay.

## Organizations

Swarble keeps its data as organizations, though it serves one for now, and nothing on its pages shows another: so a
server can host more of them later without changing how anything is kept.

- **The home organization** is today's company: its data is the data folder itself, as above. Another organization
  would have a folder of its own, `orgs/<ID>/` in the data folder (an ID is 12 hex digits), laid out the same, with
  its own `swarble.db`, `secret.key`, agents, workspaces, memory, files and artifacts: so each can be backed up, reset
  or deleted on its own, and no query of one reaches another's data.
- **People sign in to the server**, and are **members** of organizations, with a role, a title and an about in each.
  Their accounts, sign-ins, invites and memberships are in the home organization's database (`users`, `sessions`,
  `invites`, `orgs` and `members`). An invite is to an organization.
- **A request names its organization** in the `X-Swarble-Org` header, by its ID; without it, it is for the home
  organization. `GET /api/info` says which organization a page works in (`organization`), and those of the person that
  Swarble serves, with their role in each (`organizations`). A request for another organization answers 404, and one
  from someone who isn't a member, 403.
- **What serving more takes** is in the code, not the data: a store, queue and Telegram bots for each organization's
  folder (`store.CreateOrg` and `OpenOrg` make and open one), the people's names that runs and the like show joined
  from the accounts, and pages to make, switch and leave organizations.

## Security

- **One data folder**, `-data`, holds everything: `swarble.db` (people, sign-ins, invites, settings, provider keys,
  secrets, code repositories, integrations, schedules and runs, in SQLite), `secret.key`, `agents/`, `workspaces/` (with the agents' memories,
  their copies of the code and their runners' sessions), `memory/`, `files/` (the company's files, unless `-files`
  puts them elsewhere), `artifacts/` (each artifact's versions, and the data its sources gave last), `index.db` (the
search index of the memory and the posts: a cache, left out of backups), `orgs/` (other organizations, none yet: see
  [Organizations](#organizations)) and, with `-domain`, `certs/`. Copying it is the whole backup. Settings → Company → Advanced shows where it is and the room each part takes, and **Download a backup** gives
  all of it as a .tar.gz, the database copied as it is at that moment (`VACUUM INTO`), with the company's files as
  `files/` wherever their folder is. The secrets' values are left out of that copy (see [Secrets](#secrets)), and
  it is written again without a trace of them. The one thing outside it: the sessions of a runner that thinks with its own
  sign-in, in that runner's folder.
- **API keys, secrets, repositories' tokens and integrations' secret settings** are encrypted in the database with
  AES-256-GCM, by `secret.key` beside it. A copy of the database alone gives nobody the keys. A run can read the key
  it uses, the secrets it gets and its repositories' tokens: that is how its runner and its commands use them. It
  never gets its integrations' tokens and passwords: their tools use them inside Swarble (see
  [Integrations](#integrations)). A backup holds `secret.key`, which decrypts the keys, tokens and integrations'
  settings in it: keep it as safe as the server. It holds no secret's value.
- **Setup needs no code:** whoever opens a new Swarble first becomes its owner. Set a new server up as soon as it is
  running, before anyone else can reach it.
- **Sign-in** uses bcrypt password hashes and an HTTP-only, SameSite cookie whose token the database keeps only as a
  hash. Wrong passwords are limited by address. A new password signs its person out everywhere. Changes come only from Swarble's own pages: Go's
  cross-origin protection refuses them from other sites.
- **Files** never run as Swarble's pages, whether an agent made them or someone uploaded them: a file goes out as a
  picture, as plain text or as a download, with a `sandbox` content security policy, which keeps an SVG picture's
  scripts from running too. Uploads and downloads go
  through an `os.Root` of their folder, so no path or link reaches outside it.
- **Artifacts' pages** run an agent's scripts, so they never run as Swarble's pages either. Their files come from
  addresses outside `/api` that Swarble signs with a key it makes at each start, which name the version and last 12
  hours, and need no cookie. They go out with a `sandbox` content security policy: the page has an origin of its own,
  so it can't use the sign-in of whoever opens it; it runs only its own files' scripts and its `<script>` elements
  (by their hashes), never `onclick=` attributes or scripts its data brings in; and it connects nowhere (`connect-src
  'none'`, nothing from other sites). The web UI's own frames show only Swarble's pages (`frame-src 'self'`), so a
  page can't take itself, and what it shows, to another site. Its data reaches it as a message from the UI, which
  fetched it with the person's sign-in. A link the person clicks can still open another site, in a new tab.
- **Artifacts' sources** on the web are fetched by Swarble itself, under the agents' web rules, through no proxy,
  and never from an address of this computer or of a private or shared network (checked as each connection is made,
  so a name can't lead there). Their errors never show a secret's value. A source of an integration runs only tools
  that only read.
- **People's pictures** come from Gravatar: the browser asks gravatar.com for the picture of a hash of each person's
  email (SHA-256), which Swarble gives the people signed in, never the email itself.
- **Swarble calls an AI provider itself** only to check a key and list its models (its `/models` endpoint); runs call
  it through their runner.
- **Two users on a server.** With `-agent-user` (install.sh sets it), every run, and every git command for one,
  starts through `setpriv` as `swarble-agent`, with no capabilities at all and a umask that lets Swarble read and
  delete what it makes. An agent can't read the database, `secret.key`, the search index (which has the other agents'
own memories) or the memory folder (only its copy), can't
  change its own `AGENT.md` or skills, and can't become another user, whatever Computer access allows. Swarble itself runs as `swarble`, with three capabilities from its systemd unit: binding ports 80 and
  443, and switching to `swarble-agent`.
- **On your own computer**, without `-agent-user`, runs are you. What keeps them to what Computer access allows is
  the runners' own rules: Claude Code's sandbox, permission mode and permission rules, and opencode's permission
  rules. Every run of Claude Code is denied reading Swarble's database, `secret.key`, the certificates and the other
  agents' folders and workspaces, and Claude Code holds its sandbox's commands to that too. opencode's commands run
  with no sandbox and can still read what you can, and so can any command out of the sandbox: use a server, or a user
  of your computer made for agents, for anything that matters.

## The code

| Path | |
| --- | --- |
| `main.go` | the binary: the web UI and templates it carries, then `internal/cli` |
| `internal/cli` | the `swarble` command. `cli.go` lists the commands; `config.go` keeps the settings; `serve.go` runs the server (flags, startup, HTTP or HTTPS, shutdown), and `restart.go` starts it again; `setup.go` and `password.go` set it up and let someone back in; `doctor.go` checks the computer, and `update.go` puts the latest release in place; `service.go` installs, starts and stops the background service, with `service_darwin.go` (launchd) and `service_linux.go` (systemd); `status.go` says how it is and opens it |
| `internal/models` | the data every part shares: `Agent`, `Skill`, `Template`, `Tool`, `Access`, `RunnerInfo`, `Provider`, `Secret`, `Repository`, `Integration`, `User` (with the roles), `Org`, `Invite`, `Run`, `Question`, `Message`, `Unread`, `Schedule`, `Event`, `MemoryFile`, `AgentMemory`, `MemoryBudget`, `MemoryHit`, `NoteVersion`, `Librarian`, `Suggestion`, `Rules`, `File`, `Artifact` with its `Source`s |
| `internal/store` | where the data is kept. `store.go` opens it, and encrypts what must be; `agents.go`, `skills.go`, `templates.go`, `memory.go`, `agentmemory.go` and `workspaces.go` read and write files (`files.go` their Markdown); `users.go`, `sessions.go`, `invites.go`, `orgs.go` (the accounts, in the home organization's database, and the organizations), `setup.go`, `questions.go`, `messages.go`, `reads.go`, `rules.go`, `providers.go`, `secrets.go`, `repositories.go`, `integrations.go`, `access.go`, `runners.go`, `schedules.go`, `runs.go`, `events.go`, `artifacts.go` (with the artifacts' files) and `librarian.go` use SQLite (pure Go, no server), whose tables `migrations.go` builds; `modules.go` builds the modules' tables and keeps which modules are on; `search.go` is the search of the memory and the posts, in an index of its own (`index.db`); `data.go` sizes the data folder and backs it up; `reset.go` deletes it all |
| `internal/runner` | running agents. `runner.go` is the `Runner` interface and what runs share, with what an agent is told; `queue.go` starts queued runs, one at a time per agent, and gathers what each needs; `schedules.go` queues the runs of the schedules that are due; `claude.go` and `opencode.go` are the two runners; `status.go` checks how each stands and what it is signed in to; `repos.go` keeps the agents' copies of the code repositories; `browser.go` is the browser; `account.go` is the user that runs agents; `briefing.go` decides what of the memory an agent is told, in its budget; `handoffs.go`, `memorytools.go` and `artifacts.go` are Swarble's own tools for runs, passing work, searching the memory and remembering, and publishing artifacts; `librarian.go` is the librarian's runs and tools; `modules.go` builds the modules' tables, gives them what they use of Swarble, serves their tools to runs and tells them when a run ends |
| `internal/artifacts` | the data of artifacts' pages: `artifacts.go` keeps it fresh, `sources.go` fetches a source, `web.go` an address on the web, under the agents' web rules and never on this computer's network |
| `internal/integrations` | the integrations. `integrations.go` is what a kind is, its settings and their test; a file per kind (`jira.go`, `github.go`, `calendar.go`, `googleanalytics.go`, `email.go`, `slack.go`, `telegram.go`) with what agents that use it are told, and `telegram.go` hears the Telegram bots; `host.go` serves each run its tools, and `sources.go` runs a tool that only reads for an artifact. Each kind's service and tools are in a folder of their own (`jira/`, `github/`, `calendar/`, `googleanalytics/`, `email/`, `slack/`, `telegram/`), with `mcp/` the MCP server they share and `workspace/` the files of a workspace they may touch |
| `internal/module` | the contract between Swarble and its modules, features a company will turn on when it needs them: `module.go` is what a module is (`Module`), what it uses of Swarble (`Office`), the tools it gives a run and the events it hears; `check.go` checks a module keeps to it, such as touching only its own tables |
| `modules/` | the modules, one folder each, which `modules.go` lists: `projects/` is Projects, and the example of a module. They aren't shown to people yet: Swarble runs without them unless `SWARBLE_MODULES=1` (see [`modules/README.md`](modules/README.md)) |
| `internal/server` | the HTTP side, on [gin](https://gin-gonic.com). `server.go` lists every route, then one file of handlers per resource; `auth.go` sets up and signs people in; `settings.go` has the company's settings, the reset and the person's own account; `memory.go`, `agentmemory.go` and `librarian.go` the company memory, the agents' own and the librarian; `restart.go` restarts Swarble; `data.go` the data folder and its backup; `providermodels.go` asks the providers for their models; `questions.go` answers and cancels agents' questions; `messages.go` keeps what people say to each other; `reads.go` what they read; `middleware.go` checks who is signed in, to which organization, and what their role there lets them do; `artifacts.go` the artifacts and their pages' sandboxed files; `modules.go` turns the modules on and off, and adds each one's API under `/api/m/<module>`; `ui.go` serves the embedded UI |
| `web/` | the UI: React, TypeScript, Vite. `App.tsx` is the routes and the sidebar, then a file per page (`Home.tsx` and `Post.tsx`, with `PostCard.tsx` the card of a post they share, `Questions.tsx` agents' questions, and `Runs.tsx` the box that posts a task or a message, `OfficePage.tsx`, `Schedules.tsx`, `NewAgent.tsx`, `AgentPage.tsx`, `Settings.tsx` and its sections, with `Integrations.tsx`, `IntegrationForms.tsx` and `IntegrationMarks.tsx` the integrations'); `cron.ts` turns a schedule's form into its cron expression and back; `AgentFields.tsx` has the parts of an agent's form, and `FacePicker.tsx` its face and color; `Restart.tsx` restarts Swarble; `office/` is the office view, its room, furniture, people and their strolls, and its sounds (`sounds.ts`), and `AgentCard.tsx` the card an agent's click opens, `PersonCard.tsx` a person's; `roles.ts` says what each role may do, and `peopleContext.ts` holds the people and the person signed in; `Artifacts.tsx` lists the artifacts and `ArtifactPage.tsx` shows one; `modules/` has the modules' pages, a folder each, with `contract.ts` what they are given and give (their pages, their group of the main menu, their tab of an agent's page) and `index.ts` their list, and `ModuleSettings.tsx` is Settings → Modules; `public/artifact-lib/swarble.js` is the helper every artifact's page loads, with Chart.js, which the build copies beside it |
| `templates/` | the agent templates |
| `install.sh` | installs Swarble on a Mac, or on a Linux server |
| `Dockerfile`, `compose.yaml` | Swarble's Docker image, with both runners, and how to run it (see [Run it in Docker](#run-it-in-docker)) |

`make test` runs `go vet`, the Go tests (the runners' use stand-in scripts for `claude` and `opencode`) and the UI's
type check. `make linux` builds `swarble-linux-amd64` and `swarble-linux-arm64`, and `make mac` `swarble-darwin-arm64`
and `swarble-darwin-amd64`; pushing a tag like `v0.1.0` has GitHub Actions publish them as a release, which install.sh
downloads.

## API

Every route but the first group needs someone signed in (the session cookie) who is a member of the organization the
request is for: the home organization, or the one the `X-Swarble-Org` header names by its ID (see
[Organizations](#organizations)). Those marked *editor* need an editor, an admin or an owner; *admin*, an admin or an
owner; *owner*, an owner (see [People](#people)).

| | |
| --- | --- |
| `GET /api/state` | `{setup_needed, company, user, boot}`: what the UI needs before anyone signs in; `boot` is another number after a restart |
| `POST /api/setup` | set up a new Swarble (`{company, name, email, password}`): make the first owner and sign them in; answers `{user}`. A person (`user`) is `{id, name, email, role, title, about, gravatar, created_at, last_active_at}`, with their role and profile in the organization |
| `POST /api/signin`, `POST /api/signout` | sign in (`{email, password}`), sign out |
| `GET`, `POST /api/join/{token}` | an invite link's invite; join by it (`{name, email, password}`) |
| `GET /api/info` | the runners, whether each is on (`enabled`), where they are installed, their versions, what they are signed in to and what each thinks with for each provider (`ready`; `?fresh=1` checks them again); the providers; the tools; what agents may do on this computer (`access`), and why there is no browser, if there isn't; how to run a runner's commands here (`agent_user`, `docker`), and whether an admin can restart Swarble (`can_restart`); the organization the request is for (`organization`: `{id, name, role}`), and the person's that Swarble serves (`organizations`) |
| `GET /api/templates` | the agent templates, with their categories and their skills' names, descriptions and inputs |
| `GET /api/models?provider=` | the provider's models, as it lists them (`&fresh=1` asks it again): `{models, error}` |
| `PUT /api/me` | change your name (`{name}`), your profile in the organization (`{title, about}`), or your password (`{password, current_password}`) |
| `GET /api/users` | the members of the organization, by name, with their roles and profiles |
| `GET /api/agents`, `POST /api/agents` | list, with each agent's last run, the run it works on (`running`) and how many wait their turn (`queued`, the oldest since `queued_since`), the runs it waits for answers to (`asking`, the newest first) and its open questions (`questions`, the oldest first), what it said that the person signed in hasn't read (`unread`: `{count, run_id, root_id, text}`, the oldest), the work it passed colleagues and waits for (`waiting`, the oldest first; not a task handed over), how many schedules it has and what its runs cost this month (`spent`); create (*editor*: `{name, title, avatar, color, runner, provider, model, tools, repositories, integrations, manager, reports_to, budget, instructions, template, skills}`: `skills` are those of the template's it starts with, all of them if absent; `reports_to` a manager, never one that reports to it; only an admin gives it a `budget`) |
| `GET`, `PUT /api/agents/{id}` | read, change (*editor*; only an admin changes its `budget`; an agent that stops being a manager leaves its team reporting to its own manager; a `context_window` the body leaves out stays as it is) |
| `GET`, `PUT /api/agents/{id}/memory` | the agent's own memory (`{agent_id, content, size, updated_at, told, topics}`: `told` is how much of `MEMORY.md` it is told, `topics` its topic files); correct `MEMORY.md` (*editor*: `{content}`; empty clears it) |
| `GET`, `PUT`, `DELETE /api/agents/{id}/memory/topics/{name}` | a topic file of its memory, with its text; save one (*editor*: `{content}`; empty deletes it); delete one (*editor*) |
| `GET /api/agents/{id}/skills`, `POST …/skills` | its skills; add one (*editor*: `{name, description, input, instructions}`: `input` is what a run of it needs, if anything) |
| `PUT`, `DELETE /api/agents/{id}/skills/{name}` | *editor:* change a skill (`{description, input, instructions}`), delete it with its folder |
| `GET`, `POST`, `DELETE /api/agents/{id}/files?path=` | the files and folders in a folder of its workspace; upload files there (multipart, `files` fields); delete a file or folder |
| `GET /api/agents/{id}/files/raw?path=` | a file of its workspace; `&download=1` to save it |
| `GET /api/files` | every file of every workspace, the newest first, each with its `agent_id` |
| `GET /api/agents/{id}/runs`, `POST …/runs` | its latest conversations, those it started and those it was given work in, with their replies; give it a task (`{prompt, files}`: `files` are paths in its workspace), or run a skill (*editor*: `{skill, prompt}`: `prompt` is what the run is for, needed when the skill asks for something) |
| `GET /api/schedules` | every agent's schedules, each with its last run |
| `GET /api/agents/{id}/schedules`, `POST …/schedules` | its schedules; add one (*editor*: `{skill, prompt, cron, timezone, enabled}`: a skill, with `prompt` when it asks for something, or a prompt alone; `cron` of five fields or `@every 30m`; `timezone` like `Europe/Istanbul`, the server's if empty) |
| `PUT`, `DELETE /api/schedules/{id}` | *editor:* change a schedule, as adding one takes it (`enabled: false` pauses it); delete it, leaving its runs |
| `POST /api/schedules/{id}/run` | *editor:* run it once now, as the person signed in |
| `GET /api/feed?before=` | Home's posts: the conversations of every agent, the one where something happened last first, 20 at a time, with their replies; `before` is the `last_id` of the last one shown. Each run has the files it `made`; when a schedule started it, the schedule's `schedule_cron` and `schedule_timezone`; when a colleague passed it its task, that agent (`given_by`) and as what (`given_as`: `part`, `hand_over` or `question`); and when it took work colleagues did back, theirs (`back_from`) |
| `GET /api/feed/{id}` | a post: the conversation run `id` is in, its first run with its replies and what agents passed each other in it (`handoffs`: who passed whom what, as what `kind`, and how it stands: `open`, `done`, `back` or `stopped`) |
| `GET /api/runs/{id}` | a run, with its steps; a run has `input_tokens` (what its model read in all its calls, cached or not) and `context_tokens` (in its last call), and `purpose: "librarian"` for the librarian's review |
| `POST /api/runs/{id}/replies` | reply in the run's conversation (`{prompt, files}`), which answers the open questions of the agent it goes to there |
| `GET /api/questions` | the questions agents ask that wait for their answers, the oldest first: `{id, run_id, root_id, agent_id, to, to_name, ref, title, about, fields, status, answer, answered_by, by_name, answered_at, created_at}`; `to` is 0 for everyone. A run's and a post's runs have theirs too (`questions`) |
| `POST /api/questions/{id}/answer` | answer one (`{fields: [{choices, other, text}], note}`, a field each; a question in words takes `{note}`): the answer goes to its agent as a reply in the post, which it answers with (409 if someone answered or cancelled it already) |
| `POST /api/questions/{id}/cancel` | cancel one: nobody does what it was about, and once its agent waits for no other answer in the post, its part of the work ends |
| `GET /api/messages?before=`, `POST /api/messages` | what people say to each other on Home, the newest first, 20 at a time (`before` is the `created_at` of the last one shown): `{id, user_id, user_name, text, files, mentions, created_at}`; say something (`{text, files}`; the people it names with @ are its `mentions`) |
| `DELETE /api/messages/{id}` | delete a message: its writer's, or an admin's |
| `POST /api/reads` | the person signed in read what an agent said (`{agent_id}`), or every agent (`{}`) |
| `POST /api/runs/{id}/stop` | stop a queued or running run, and the work it gave colleagues |
| `POST /api/feed/{id}/stop` | stop the work of the post run `id` is in: every run going in it, and the work agents gave each other there |
| `GET`, `POST /api/memory` | the company memory's files, memories (`note: true`) first, each with how it starts (`preview`), its `description` (for a file, `described_by: "librarian"` if the librarian wrote it) and a memory's `always`; upload files to it (*editor*: multipart, `files` fields) |
| `GET`, `PUT /api/memory/{name}` | a memory, with its text after its front matter; save one (*editor*: `{content, description, always}`: a field left out stays as it is; `always` is `true`, `false` or `null` for "when it fits"; a new memory needs its `content`); for an uploaded file, save its description (`{description}`) |
| `GET /api/memory/{name}/versions`, `GET …/versions/{id}`, `POST …/versions/{id}/restore` | a memory's versions, the newest first (`{id, size, saved_by, created_at}`); one, with its whole file (`content`); bring one back, as a new version |
| `GET /api/memory-budget?window=` | what of the company memory an agent is told before every task, for a model with a context window of `window` tokens (200,000 if none): `{budget, used, full, index, more}` |
| `GET /api/librarian` | the librarian: `{on, agent_id, next_at, last_run_id, updated_by}` |
| `GET /api/suggestions?status=` | what the librarian suggests, the newest first (`?status=open` for those nobody decided): `{id, run_id, name, kind, content, description, reason, current, status, decided_by}`; `kind` is `note`, `delete` or `describe`, `current` what it would change as it is now |
| `POST /api/suggestions/{id}/accept`, `POST …/decline` | *editor:* accept a suggestion, which changes the memory as it says, or decline it (409 if someone decided already) |
| `GET /api/memory/{name}/raw`, `DELETE /api/memory/{name}` | a file of the memory, `?download=1` to save it; delete a memory or file (*editor*) |
| `GET /api/rules` | the company's rules (`{content, updated_by, updated_at}`) |
| `GET /api/artifacts` | every artifact, the one published last first: its current version, who published it in which post (`agent_id`, `run_id`, `post_id`), its `sources`, `refresh_minutes` and when its data was fetched last (`refreshed_at`) |
| `GET`, `DELETE /api/artifacts/{id}` | an artifact, with its `versions` (the newest first) and the address its page loads from for 12 hours (`url`); delete it, with every version (*editor*) |
| `GET`, `POST /api/artifacts/{id}/data` | its page's data (`{version, refreshed_at, sources: {name: {data, error, fetched_at}}}`), fetched again first if it is older than its refresh time; `POST` fetches it again now, unless that was a moment ago |
| `POST /api/artifacts/{id}/restore` | *editor:* go back to a version (`{version}`), as a new version; answers the artifact |
| `GET /artifact/{signed}/{path}` | a file of an artifact's page, by the address `url` gives: no sign-in, sandboxed |
| `GET /api/budget` | the company's monthly budget for all agents, and what their runs cost this month (`{budget, spent, since}`; `budget` 0 for no limit) |
| `GET /api/repositories` | the code repositories |
| `GET /api/integrations` | the integrations, without their secrets (`secrets_set` says which have a value), the kinds there are with their settings, and the manifest of the Slack app to make (`{integrations, types, slack_manifest}`) |
| `DELETE /api/agents/{id}` | *admin:* delete an agent, with its runs, folder and workspace |
| `PUT`, `DELETE /api/users/{id}` | *admin:* change someone's role or profile (`{role, title, about}`, each that it has); take them out of the organization, and with no organization left, their account. Only an owner changes an owner, or makes one; the last owner stays one |
| `GET /api/invites`, `POST /api/invites`, `DELETE /api/invites/{id}` | *admin:* open invites to the organization; make a link (`{role}` → `{invite, token}`: `owner`, `admin`, `editor` or `user`; only an owner invites an owner); cancel one |
| `GET /api/providers`, `PUT`, `DELETE /api/providers/{id}` | *admin:* the AI providers; add or change one with its key (`{key}`) or Ollama's address (`{address}`), checked with the provider first (`force` saves one that doesn't answer); remove one |
| `PUT /api/runners/{id}` | *admin:* turn a runner on or off (`{enabled}`); one that isn't installed doesn't turn on (409) |
| `PUT /api/access` | *admin:* what agents may do on this computer (`{files, commands, sandbox, only, web, sites, browser, browser_window}`) |
| `GET /api/secrets`, `PUT`, `DELETE /api/secrets/{name}` | *admin:* the secrets, without their values; add or change one (`{description, value}`; no value keeps the one it has); delete one |
| `POST /api/repositories`, `PUT`, `DELETE /api/repositories/{name}` | *admin:* add a code repository (`{name, url, branch, token}`), checked first (`force` adds one Swarble can't reach now); change one (`{url, branch, token, clear_token}`); remove one |
| `POST /api/integrations`, `PUT`, `DELETE /api/integrations/{id}` | *admin:* add an integration (`{type, name, values}`; no name names it after its account); change one (`{name, values}`; a secret setting left out or empty keeps its value); remove one, which takes it off every agent |
| `POST /api/integrations/test` | *admin:* test settings without saving them (`{type, values}`, or `{id, values}` for one that exists): `{ok, message}` and what the account can see (`projects`, `repositories`, `calendars`, or `field` and `choices`), and `fill`, the settings that follow from it |
| `POST /api/integrations/{id}/telegram/link`, `GET …/telegram/chats`, `DELETE …/telegram/chats/{chat}` | *admin:* a link that adds the bot to a group and links it (`{bot, group_link, chat_link, command, reads_groups, expires_at}`); the chats linked; unlink one, which the bot leaves |
| `PUT /api/company` | *admin:* rename the company (`{name}`) |
| `PUT /api/budget` | *admin:* the company's monthly budget for all agents, in US dollars (`{budget}`; 0 for no limit) |
| `PUT /api/rules` | *admin:* the company's rules (`{content}`; empty for none) |
| `PUT /api/librarian`, `POST /api/librarian/review` | *admin:* turn the librarian on or off, with its agent (`{on, agent_id}`); have it review the memory now (answers its run; 409 while its last review goes) |
| `GET /api/data` | *admin:* the data folder, and the room each part takes (`{folder, parts: [{name, bytes}]}`) |
| `GET /api/backup` | *admin:* the whole data folder, as a .tar.gz to download |
| `POST /api/reset` | *owner:* reset the server (`{company}`: its name, to confirm) |
| `POST /api/restart` | *admin:* restart Swarble; answers `{boot}` at once (202), and restarts after |

## License

MIT: see [LICENSE](LICENSE).
