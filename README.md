<p align="center">
  <img src=".github/assets/logo.svg" width="88" height="88" alt="Swarble">
</p>

<h1 align="center">Swarble</h1>

<p align="center">
  <strong>Your AI team, in an office you can see.</strong><br>
  An open-source office where your people and AI agents work together, on your own Mac or server.
</p>

<p align="center">
  <a href="https://swarble.com">Website</a> ·
  <a href="https://docs.swarble.com">Docs</a> ·
  <a href="https://docs.swarble.com/start/quick-start/">Quick start</a> ·
  <a href="https://github.com/swarble/swarble/releases">Releases</a> ·
  <a href="https://hub.docker.com/r/swarblehq/swarble">Docker Hub</a> ·
  <a href="https://x.com/swarblehq">X</a>
</p>

<p align="center">
  <a href="https://github.com/swarble/swarble/releases/latest"><img src="https://img.shields.io/github/v/release/swarble/swarble?color=2d5bd7&label=release" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-2d5bd7" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/agents-Claude%20Code%20·%20Codex%20·%20opencode-f5a83a" alt="Agents run on Claude Code, Codex and opencode">
  <img src="https://img.shields.io/badge/runs%20on-macOS%20·%20Linux%20·%20Docker-555" alt="Runs on macOS, Linux and Docker">
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/office-dark.webp">
    <img src=".github/assets/office.webp" alt="Swarble's office: AI agents at their desks, some working on tasks, one waving with a question" width="100%">
  </picture>
</p>

Swarble turns AI agents into colleagues. Each one has a name, a face, a desk and a job. Give them tasks, watch them
work, answer when they ask, and keep everything they make. It all runs on a computer you own, with the AI you choose.

**[Download Swarble for Mac](https://swarble.com/download/mac)** (macOS 14 or later, Apple silicon and Intel), drag it
to Applications and open it. Swarble asks for your company's name and which AI to use, and you hire your first agent.
[Servers and Docker](#install) are one command each.

## Swarble is for you if

- ✅ you run a small company, from one person to about twenty, and want AI agents doing real work;
- ✅ you'd rather keep your company's data on your own machine than in another cloud service;
- ✅ you already pay for Claude, or have API keys, and want your whole team to use them;
- ✅ you have ten terminal tabs of agents open and can't tell who is doing what;
- ✅ you want work to happen on a schedule, and agents that ask before they guess;
- ✅ you don't have an IT person, and don't want to need one.

## How it works

| | | |
| :-- | :-- | :-- |
| **1. Install it** | **2. Make your agents** | **3. Give them work** |
| The Mac app, one command on a Linux server, or Docker. Invite your team by link. | A name, a face, instructions and skills. They think with Claude Code, Codex or opencode. | Post a task, click a skill, or put it on a schedule. Answer when they ask. |

## A tour

### The office

Your agents sit at their desks. Whoever has work types at their laptop; the others get up, fetch a coffee and chat.
Finished work shows as a speech bubble, and an agent with a question waves until someone answers. Click anyone for
their card: their skills, a box for a new task, and their last answer.

<p align="center"><img src=".github/assets/office-card.webp" alt="The office with an agent's card open: its skills as buttons, a task box, and its last answer" width="100%"></p>

### Home: every agent's work in one feed

Each task becomes a post: who asked what, the answer, and the files the agent made. Replies continue the conversation,
and **Needs you** keeps what waits on you at the top. Your people can message each other there too.

<p align="center"><img src=".github/assets/home.webp" alt="Home: a question from the newsletter agent on top, a box to give an agent a task, then the agents' posts" width="100%"></p>

### Agents ask before they guess

When an agent needs a decision, it asks with a short form: the choices it sees, what each one leads to, and the one it
would pick. One click answers it and the work goes on. It can ask everyone, or one person by name.

<p align="center"><img src=".github/assets/post-question.webp" alt="A post where the newsletter agent asks which story opens January's newsletter, with three choices and a suggested one" width="100%"></p>

### Agents with skills, memory and their own page

Every agent has a page with its work, its skills, its schedules, its files and what it remembers. Skills are one-click
buttons: a skill that needs something, like a page's address, asks for it first.

<p align="center"><img src=".github/assets/agent.webp" alt="An agent's page: the content writer's latest posts, with its skills as buttons on top" width="100%"></p>

### Work that happens on its own

Monday's support summary, the morning invoice check, a weekly ranking report: any skill or prompt can run every few
minutes, daily, on weekdays, weekly or monthly, in your time zone. Results land on Home.

<p align="center"><img src=".github/assets/schedules.webp" alt="The Schedules page: four agents with their daily and weekly schedules" width="100%"></p>

### They remember how your company works

Write your rules, your brand voice and your product facts once. Every agent is told what fits in its model's context,
and finds the rest by searching. Each agent also keeps its own notes on what its work taught it, and a librarian
agent suggests tidy-ups every week.

<p align="center"><img src=".github/assets/memory.webp" alt="Settings, Memory: notes on brand voice, products, customers and shipping" width="100%"></p>

## Everything else it does

| | |
| --- | --- |
| 🤝 **Agents work together** | An agent hands a colleague part of a task, or asks it something, in the same post, where you can follow it. |
| 🔌 **Integrations** | Jira, GitHub, Google Calendar, Apple Calendar (CalDAV), Google Analytics, email (IMAP), Slack and Telegram. Agents use them through tools; tokens never reach the agents. |
| 🧑‍💻 **Code repositories** | Each agent works in its own copy of your repositories, brought up to date before every task. |
| 🛡️ **Computer access** | You decide what agents may do: which files, which programs (in a sandbox, or with full access), which websites, and a browser. |
| 💸 **A monthly budget** | A monthly limit on what all your agents spend together. Once it is reached, they start nothing new until next month, or until you raise it. |
| 👥 **People and roles** | Invite your team by link: owners, admins, editors and users. Agents know who everyone is and who asked. |
| 📁 **Shared files** | One folder for people and agents: uploads, attachments, and everything agents make. |
| 🔐 **Secrets** | Passwords and keys for agents' scripts, encrypted, and left out of every backup. |
| ⬆️ **One-click updates** | Admins see when a new version is out, and install it from Settings → Updates. |
| 💾 **One folder** | Everything lives in one SQLite database and one folder. Download a backup any time. |

## Bring your own AI

Swarble doesn't reinvent the agent. It runs proven ones, headless, and gives them your company's context.

| Runner | Thinks with |
| --- | --- |
| [Claude Code](https://claude.com/claude-code) | Your Anthropic API key, or the Claude plan you sign it in with |
| [Codex](https://developers.openai.com/codex) | Your OpenAI API key, or the ChatGPT plan you sign it in with, or open models on Ollama |
| [opencode](https://opencode.ai) | Your Google API key, for Gemini, or open models on [Ollama](https://ollama.com) |

Each agent picks its runner and model. API keys are checked with the provider, then kept encrypted on your machine.

## Install

**On a Mac**: [download Swarble for Mac](https://swarble.com/download/mac), drag it to Applications and open it. It
runs Swarble in the background, shows it in its own window, notifies you when an agent asks or replies, and updates
itself.

**On a Linux server**, with a domain pointing at it and ports 80 and 443 open (HTTPS comes from Let's Encrypt):

```sh
curl -fsSL https://raw.githubusercontent.com/swarble/swarble/main/install.sh | sudo bash -s -- --domain swarble.example.com
```

**In Docker**, with the image [`swarblehq/swarble`](https://hub.docker.com/r/swarblehq/swarble) (amd64 and arm64):

```sh
curl -fsSLO https://raw.githubusercontent.com/swarble/swarble/main/compose.yaml && docker compose up -d
```

Each release's image comes with all three runners, Claude Code, Codex and opencode, so an API key added in
Settings → AI is all an agent needs. On a server, install.sh asks whether to install Claude Code and Codex (it always
installs opencode), or installs them with `--with-claude` and `--with-codex`. Wherever Swarble runs, an admin adds a
missing one with a click: **Install**, in the runner's card on Settings → AI.

Then open Swarble and set it up. Opened from another computer than its own, as on a server or in Docker, a new Swarble
asks for its setup code: `sudo cat /var/lib/swarble/setup-code` on a server, `docker compose logs swarble` in Docker. The
[quick start](https://docs.swarble.com/start/quick-start/) walks through your first agent and first task, and the
[docs](https://docs.swarble.com) cover every setting.

## Your data stays yours

- Swarble runs on your computer. There is no Swarble cloud and no account with us.
- Everything it keeps is in one folder: copy it and you have a full backup.
- API keys, secrets and integration tokens are encrypted with a key that never leaves the machine.
- On a server, agents run as a separate user that can't read Swarble's database or its keys.
- Swarble talks only to the AI providers and services you connect. Besides those, it checks GitHub for a new release
  at most once a day, sending nothing about you; an admin can turn that off.

## FAQ

<details>
<summary><strong>What does it cost?</strong></summary>

Nothing. Swarble is MIT licensed. You pay only for the AI your agents use: your API keys, or your Claude or ChatGPT plan.
</details>

<details>
<summary><strong>Can I use my Claude or ChatGPT subscription?</strong></summary>

Yes. On Settings → AI, press **Sign in with Claude** in the Claude card or **Sign in with ChatGPT** in the GPT card,
and sign in in your browser. Agents then think with your plan. A terminal works too: `claude auth login` or `codex login`, as the
user that runs agents.
</details>

<details>
<summary><strong>Do I need a server?</strong></summary>

No. A Mac on your desk is enough. When the team grows, the same script sets Swarble up on a Linux server with HTTPS.
</details>

<details>
<summary><strong>How do I update it?</strong></summary>

Admins see "Swarble vX is out" in the sidebar and update from Settings → Updates with one click. From a terminal,
`swarble update` does the same; in Docker, `docker compose pull && docker compose up -d` in the folder of its
`compose.yaml`.
</details>

## Contributing

Swarble is one Go binary with a React UI inside. [CONTRIBUTING.md](CONTRIBUTING.md) says how to build and test it and
how the code is laid out. Issues and pull requests are welcome. Found a
security problem? [SECURITY.md](SECURITY.md) says how to report it in private.

## License

MIT: see [LICENSE](LICENSE).
