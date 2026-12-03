# Issues in this repository

This directory is the issue tracker. An Issue is one Markdown file here: every `.md` file in `.issues/` except this README is an Issue. Issues travel with the code on ordinary git branches. Read and edit them as plain files, or use the `iss` command if it is installed. You can do everything below without it.

## Format

An Issue file is YAML frontmatter, a description, and an optional Comments section:

```markdown
---
id: a3f9k
title: Login fails when password contains a plus sign
status: open  # open | in-progress | paused | closed
labels: [bug, auth]
assignee: anas
created: 2026-12-03T10:15:00Z
---

The login form rejects `a+b`. Expected: it logs in.

## Comments

### 2026-12-03T11:02:00Z claude
Reproduced. The plus sign is decoded as a space.
```

- `id`, `title`, `status` and `created` are required. `labels`, `assignee` and `reopened` are optional. Keep unknown keys as they are.
- The file name is `<id>-<slug>.md`. It must start with the `id`. Do not rename a file when the title changes.
- `created` and `reopened` are UTC times written as `YYYY-MM-DDTHH:MM:SSZ`.
- Statuses: `open` is work to do, `in-progress` is being worked on, `paused` is set aside on purpose, `closed` is done.

## Finding work

Prefer `iss list --json`. It shows the effective status, which also uses git: a branch named `<id>-...` makes an open Issue in-progress, and a commit on the default branch with `Closes: <id>` makes it closed.

When you read the files directly, the stored `status` can lag behind the effective status. An open file may already have a branch, or a fix that has landed.

## Creating an Issue without the CLI

1. Pick 6 characters at random from this alphabet: `23456789abcdefghjkmnpqrstvwxyz` (no `0`, `1`, `i`, `l`, `o`, `u`). That is the `id`.
2. Check that no existing file name in `.issues/` starts with those characters.
3. Make the slug: lowercase the title, replace every run of characters other than `a-z` and `0-9` with one `-`, trim `-` from both ends, cut to 50 characters.
4. Write `.issues/<id>-<slug>.md` as in the example. Set `created` to the current UTC time.

## Adding a Comment

Add the Comment at the end of the file, under a `## Comments` line (add that line if it is missing). Use exactly this heading, then the text:

```
### 2026-12-03T10:15:00Z your-name
Text of the Comment.
```

The time is UTC. Never start a line of Comment text with `### ` followed by a time.

## Closing

Set `status: closed` in the same commit as the fix, and add a line `Closes: <id>` to that commit's message. Several IDs are allowed: `Closes: a3f9k, b2c3d`. The line must be on the default branch to count, so keep it when the work is squashed. Merging a branch does not close an Issue by itself.

## Reopening

Set `status: open` and add `reopened: <current UTC time>`. Without the `reopened` time, an older `Closes:` commit keeps the Issue closed.

## Merge conflicts

If an Issue file has a merge conflict, remove the markers. Keep both sides' Comments. For frontmatter, pick one value for each key. Then run `iss validate`.

## Checking your work

Run `iss validate` when the CLI is available. It reports files that break the format, with the line number. Fix every error before you commit.
