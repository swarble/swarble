---
name: pull-request-review
description: Reviews a pull request for bugs, risks and unclear code. Use when asked to review a pull request, a diff or a branch.
argument-hint: "the pull request's link, or a repository and its branch"
---

# Reviewing a pull request

## 1. Get the change

- A pull request link on GitHub: if `gh` is installed and signed in, run `gh pr view <link>` and
  `gh pr diff <link>`. If not, read `<link>.diff` with the web tools: this works for public repositories.
- A repository and a branch: clone the repository into your workspace (or fetch, if it is there from an
  earlier task) and run `git diff <base>...<branch>`.
- A diff pasted into the task: use that.

If you can't get the change, say exactly what you tried, and ask for the diff to be pasted into the task.

## 2. Understand it

Read the description first: what is the change for? Then read each changed file, and the code around each
change: the callers of a changed function, its tests, the types it uses.

## 3. Look for, in this order

1. **Bugs**: wrong results, crashes, off-by-one errors, missing error handling, races, and edge cases that
   break: empty, zero, very large, missing, duplicated.
2. **Risks**: security (use the security-checklist skill), data loss, database migrations, slow paths on large
   inputs, and changes to public APIs that break their callers.
3. **Unclear code**: names that mislead, logic that needs a comment, tests that don't test what they claim.

Skip style that a formatter or a linter would catch. Don't suggest rewrites the change doesn't need.

## 4. Write the review

Save it as `review-<number>.md` (or `review-<branch>.md`):

    # Review of <the pull request's title>

    <One or two sentences: what the change does, and whether it is ready to merge.>

    ## Bugs
    - `path/to/file.go:42`: what is wrong, why, and how to fix it.

    ## Risks
    - ...

    ## Unclear code
    - ...

Leave out a section with nothing in it. Order the points by how much they matter, and quote the line when it
helps. If you are not sure a point is a bug, say so, and say what would settle it.
