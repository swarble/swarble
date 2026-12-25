# Modules

A module is a feature that some companies need and others don't, such as project management: it lives in a folder
of its own here, is built into the `swarble` binary, and shows nowhere until an admin turns it on in Settings →
Modules. Swarble's core stays the same whichever modules there are, and a module that is off costs agents nothing.

[`projects/`](projects) is the first module, and the example to copy.

**Not shown to people yet.** Modules are kept and maintained here, and their tests run with the rest, but Swarble
runs without them: Settings → Modules, the modules' pages, menus and tabs, their part of an agent's page, their API
and their tools are all missing, and their tables aren't built. To work on them, start Swarble with
`SWARBLE_MODULES=1` (`SWARBLE_MODULES=1 go run . serve`, or in the background service's environment), and turn one on
in Settings → Modules. Showing them to people is for a later version: then `modulesFor` in
[`internal/cli/modules.go`](../internal/cli/modules.go) returns them all, and the documentation (docs.swarble.com) gets
"What people will see" below. Until then, a module's migrations haven't shipped, and may still change; a data folder that ran with
`SWARBLE_MODULES=1` then needs the module's tables dropped, and its row of `module_schema` deleted.

## Module, or something else?

- **A template, a skill or company rules** need no code: a new kind of agent, or a way of working, is a folder in
  [`templates/`](../templates) or a skill. Try that first.
- **A module** is for what a *kind* of company needs, with data, pages and tools of its own: projects, a CRM, a
  support inbox.
- **The core** is for what every company needs, and for what keeps people safe, such as approvals or an audit log:
  a module can be turned off, and safety shouldn't be.

## Where a module lives

```
modules/
├── modules.go              the list of modules: add yours to New
├── projects/               a module's Go side, a package named after its ID
│   ├── projects.go         New: what it adds to Swarble (a module.Module)
│   ├── migrations.go       its tables
│   └── …                   models, queries, handlers, tools, events: a file each
web/src/modules/
├── contract.ts             what a module's pages are given and give (WebModule)
├── index.ts                the list of modules' web sides: add yours to webModules
└── projects/               its pages: index.tsx exports its WebModule; a CSS file of its own
```

## The contract

[`internal/module`](../internal/module/module.go) is all a module sees of Swarble. A module is a `module.Module`:

| Field | |
| --- | --- |
| `ID` | its folder's name: lowercase letters and digits, never changed. Its tables, its API (`/api/m/<ID>`), its pages (`#/m/<ID>`) and its tools' MCP server are named after it |
| `Name`, `Description` | what Settings → Modules shows |
| `Migrations` | its tables, built in order when Swarble starts, whether the module is on or off |
| `Routes(in, admin)` | its API: `in` for everyone signed in, `admin` for admins and owners. Both answer 404 while it is off |
| `Tools(ctx, run)` | what an agent gets of it in a run: an MCP server of tools, and a note the agent is told; nil for nothing. Asked only while it is on |
| `OnEvent(ctx, event)` | what it does when a run ends, an agent is deleted or a person leaves; told whether it is on or off |

A module's `New` takes a `module.Office`, what it uses of Swarble: the database (`DB`), the agents (`Agents`,
`Agent`), the people (`Users`), runs (`Run`), and `StartRun`, which gives an agent a task as a person does, as a post
on Home. Nothing else: a module doesn't import `internal/store`, `internal/runner` or `internal/server`.

## The rules

Swarble checks the first three as it starts, and so does `go test ./modules`.

1. **Its tables only.** Every table, index and trigger it makes is named `<ID>_…`, and it refers to no table of
   Swarble's or of another module, not even by a foreign key: it reads Swarble's data through `Office`, keeps IDs
   (an agent's ID, a run's ID, a person's ID) in its own columns, and hears in `OnEvent` when one goes away.
2. **Migrations only add.** Never change a migration that shipped: add a step. Data only gains: a column a newer
   version adds has a default that means what the older one did. No `PRAGMA`: the database's version is Swarble's.
3. **One connection.** Swarble's SQLite has a single connection: read all the rows of a query (and close them)
   before the next query, or it waits forever.
4. **Small context.** Give tools only to the agents that were given the module (`run.Chosen`, from their edit page),
   or to a run doing the module's own work, such as a task someone asked of it. Keep the note to a few sentences.
5. **Any provider.** Agents run on Claude Code and on opencode, with any model: tools over MCP and a note in plain
   Markdown are all a module may count on. Write tool descriptions and errors for the model to act on.
6. **No secrets in its tables.** Backups carry the database. A password or a token belongs in Settings → Secrets, or
   in an integration, whose tools sign in for agents.
7. **People decide what costs money.** A module doesn't start runs by itself, and its tools don't let one agent
   start another's work: a person asks (`StartRun` from a handler), or a schedule does.
8. **Errors for people.** Its API answers `{"error": "…"}` with a sentence a person can act on (`module.Error`, or
   `module.Said` for an error made with `module.Errorf`), and `module.Fail` for the rest.
9. **Words in the company's language.** What people read is written in English, as literal strings, and said in the
   company's language (see "Languages" in CONTRIBUTING.md): its errors as above; its `Name` and `Description` marked
   with `i18n.Mark`; what it writes for people to read later (a note on a task) with `i18n.Sprintf(i18n.Language(ctx),
   …)` as it saves it; and its pages' words in a catalog of its own, as `web/src/modules/projects/i18n/` is. What its
   tools tell agents stays in English.

## Its pages

`web/src/modules/<ID>/index.tsx` exports a `WebModule` ([`contract.ts`](../web/src/modules/contract.ts)). What it adds
shows only while the module is on:

| Field | |
| --- | --- |
| `id` | as on its Go side |
| `icon` | its mark, in Settings → Modules |
| `Page` | its pages, at `#/m/<ID>/…`: it gets the rest of the address as `sub`, with the agents, the info and the person signed in |
| `menu` | optional: its links in the main menu, each a `label`, an `icon` and a `sub` (`""` for its first page). They show in a group of their own, named after the module, between Files and the agents; the one whose `sub` starts the page's address is the current one |
| `agentTab` | optional: a tab of every agent's page, after Memory, at `#/agents/<agent>/m/<ID>`: a `label`, and a `Tab` that gets the agent |

It calls its API with `moduleCall` (`api.ts`), uses the UI's pieces (`ui.tsx`, `avatars.tsx`, `Markdown.tsx`, the
icons' `Icon`), and keeps its styles in a CSS file of its own, its classes named `<ID>-…`.

## Adding one

1. Make `modules/<ID>/` with a `New(office module.Office) *module.Module`, and add it to `New` in `modules.go`.
2. Make `web/src/modules/<ID>/` with its `WebModule`, and add it to `webModules` in `web/src/modules/index.ts`.
3. Test it as [`projects/projects_test.go`](projects/projects_test.go) does: a real store, queue and server, with its
   API, tools and events.
4. Say what it does in the documentation (a page under Using Swarble), and list its API in Reference → HTTP API.
5. `make test`, then send a pull request.

## What people will see

This is the documentation's page for when modules are shown to people.

A module is a feature Swarble has that a company turns on when it needs it, such as project management. Settings →
Modules lists them, for everyone; an admin turns each on or off. A module that is off shows nowhere, and costs agents
nothing: none of its tools, and nothing in what they are told. Turning one off hides it and keeps its data, which is
there again once it is back on. Modules are built into the binary, from `modules/`, one folder each, so
there is nothing to install.

What a module that is on may add:

- **Pages**, at `#/m/<module>/…`, with its links in the main menu in a group of their own, named after the module,
  between Files and the agents.
- **A tab of every agent's page**, after Memory, at `#/agents/<agent>/m/<module>`.
- **Tools for agents**, served to their runs by Swarble over MCP like its own, with a few lines on how to use them in
  what the agent is told before its task. Most modules give them only to the agents that were given the module, on
  the agent's page under **Edit → Modules** (its `AGENT.md` lists them as `modules: [projects]`), so that the other
  agents' context stays small. A module may also give its tools for its own work, such as a task someone asked an
  agent to do.
- **Its data**, in tables of its own in `swarble.db`: backups carry it, and a reset deletes it.

### Projects

The office's work, in projects with tasks on a board of four columns: To do, Doing, Review and Done. Everyone signed
in sees and changes them; only an admin deletes a project, with its tasks.

- **A task** has a title, a description in Markdown, a column, and who has it: an agent, a person, or nobody yet.
  Drag it to another column, or change it on its page.
- **Asking an agent to work on it.** On the task's page, *Ask Writer to work on it* gives the agent the task, with
  anything the person adds, as a post on Home like any other: replies and colleagues' work happen there. The task
  moves to Doing, and *See its work* opens the post. The agent's runs in that post get the projects tools, whether
  it was given the module or not, and are told to keep the task up to date: to move it to Review with a note of what
  it did and where, and to leave Done to the people, who move it there once they have checked it.
- **Notes.** A task keeps what happened to it, by whom: added, moved, given to someone, asked of an agent, and each
  reply of its runs; people and agents add notes of their own.
- **Agents given the module** (Edit → Modules) get the tools in every task: `list_projects`, `list_tasks`, `read_task`,
  `create_task`, `update_task` and `create_project`. Giving a task to a colleague doesn't start its work: a person
  asks it to, so that agents don't start each other's work outside a conversation's limits.
- **In the main menu**, under Projects: *All projects*, and *My tasks*, the tasks given to the person signed in, in
  every project, by column.
- **On an agent's page**, the *Tasks* tab lists the tasks given to it, by column, and which it works on now.
- An agent that is deleted, or a person who leaves, gives their tasks back to nobody.

## Their API

As the documentation's API table will list them; every route needs someone signed in, and those marked *admin* an admin.

| | |
| --- | --- |
| `GET /api/modules` | the modules Swarble has, on or off (`[{id, name, description, on}]`) |
| `/api/m/{module}/…` | a module's own API, answering 404 while it is off. Projects: `GET`, `POST …/projects` (`{name, description}`); `GET …/projects/{id}` (`{project, tasks}`), `PUT` (`{name, description}`), `DELETE` (*admin*); `POST …/projects/{id}/tasks` (`{title, description, status, agent_id, user_id}`); `GET …/tasks?agent=&user=&status=`; `GET …/tasks/{id}` (`{task, notes}`), `PUT` (`{title, description, status, agent_id, user_id, note}`, each optional), `DELETE`; `POST …/tasks/{id}/notes` (`{text}`); `POST …/tasks/{id}/start` (`{more}`: asks its agent to work on it, answers `{task, run}`); `GET …/people` (`[{id, name}]`, who a task may be given to) |
| `PUT /api/modules/{id}` | *admin:* turn a module on or off (`{on}`); turning it off keeps its data |
