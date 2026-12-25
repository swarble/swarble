# Memory format

This is the binding contract for the memory's files, tools and API: it only grows, so every later Swarble reads what an
earlier one wrote. The documentation's [Reference → Memory format](https://docs.swarble.com/reference/memory-format/)
mirrors this file; a change to the contract updates both in the same piece of work. An earlier Swarble also opens
what a later one wrote. How the pieces are used is on
[Rules and memory](https://docs.swarble.com/use/rules-and-memory/).

## What the contract promises

- **Only additions.** A field, a file, a tool, an argument or an API field is
  never renamed, removed, or given another meaning. A field that isn't there
  means what it meant before it existed. A database migration only builds on
  the ones before it, and a test opens a database of every earlier version.
- **What Swarble doesn't know stays.** Saving a memory keeps front matter
  fields Swarble doesn't know. An update that leaves an API field out, as a
  client older than the field would, keeps its value.
- **What can be made again is a cache.** What people or AI wrote is kept in the
  files or the database, and backed up. What Swarble can rebuild without AI,
  such as the search index (`index.db`) and the text read out of files, is a
  cache: it carries a version, is rebuilt from nothing when the version
  changes, and is left out of backups.

Outside the contract, and free to change in any version: how caches are made,
how much an agent is told, and the wording of what it is told.

## What it is now

### A memory

`memory/<name>.md` in the data folder, in Markdown. A memory without front
matter is all text. Its front matter may have:

- `description`: a line for the index;
- `always`: `true` to be told in every task, `false` to be told only by its
  line in the index. Left out, it is told when it fits.

```markdown
---
description: Our prices, plan by plan
always: true
---

# Pricing
```

### An uploaded file

Any other file in `memory/`. What it is (its description, and whether the
librarian wrote it) is in the database's `memory_files` table.

### In the database

- A memory's versions are in `note_versions`.
- The librarian's suggestions are in `memory_suggestions`.
- Whether the librarian is on, and its agent, is the `librarian` setting.

### An agent's own memory

`MEMORY.md` and `memory-topics/<name>.md` in its workspace, in Markdown. A line
the `remember` tool writes looks like this:

```
- <fact> (<day>, [post <id>](#/posts/<id>))
```

### The tools

Every run has:

| Tool | Arguments |
| --- | --- |
| `search_memory` | `query`, and `scope`: `company`, `own` or `posts` |
| `read_memory` | `ref`: `company:<file>`, `own:<path>` or `post:<id>` |
| `remember` | `fact`, `topic`, `replaces` |

The librarian's run also has `describe_memory_file`, `suggest_note`,
`suggest_delete` and `read_agent_memories`.

### Elsewhere

- An agent's `context_window`, in its `AGENT.md`.
- A run's `input_tokens` and `context_tokens`, in the API.

The memory routes of the API are listed on [HTTP API](https://docs.swarble.com/reference/http-api/#memory).
