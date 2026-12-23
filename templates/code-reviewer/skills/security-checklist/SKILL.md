---
name: security-checklist
description: A checklist of security problems to look for in a code change. Use while reviewing code that handles input, sign-in, files, payments or secrets.
argument-hint: "the change to check: a link, a branch or a diff"
---

# Security checklist

Check each point that applies to the change:

- **Input** from outside (requests, uploads, webhooks, files) is checked before it is used: its type, size and
  range.
- **Database queries** pass input as parameters, never in strings built from it.
- **Web pages** escape what people wrote. No new `innerHTML` or `dangerouslySetInnerHTML` with their text.
- **Paths** built from input can't leave their folder: watch for `../` and absolute paths.
- **Shell commands** don't contain input, or quote it properly.
- **Every new endpoint** checks who is signed in and what they may do, not only that someone is.
- **Secrets** (API keys, passwords, tokens) are not in the code, not in logs and not sent to the browser.
- **Passwords** are hashed with bcrypt, scrypt or Argon2, never kept or compared as plain text.
- **Errors** shown to people don't reveal internals: stack traces, queries, file paths.
- **New dependencies** are well known and maintained, and pinned to a version.

Report each problem under Risks in the review: the file and line, what an attacker could do with it, and the
fix.
