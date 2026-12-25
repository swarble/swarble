# Agent templates

A template is an agent to start from: a folder here, laid out as an agent's folder is (`AGENT.md`, and its skills in
`skills/<name>/SKILL.md`), whose `AGENT.md` adds a `description` for the person picking one and a `category`, its
shelf in the gallery (`Marketing`, `Engineering`).

No template ships in this version of Swarble, so a new agent starts blank. When a folder is added here, the new-agent
wizard shows the gallery again: a blank agent first, then the templates, to search and browse by shelf, each with a
page that lists its skills. `go test ./internal/store` checks that every template here makes a valid agent with valid
skills, a description and a category.
