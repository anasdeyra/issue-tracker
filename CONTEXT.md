# Issue Tracker

A git-based issue tracker that lives inside the product repository. This file is a glossary only.

## Language

**Issue**:
A unit of tracked work or a reported problem, stored as one Markdown file in the repository.
_Avoid_: ticket, task, bug (a bug is a kind of Issue, not a synonym)

**Tracker**:
The set of Issues in a repository plus the CLI that operates on them.
_Avoid_: board, backlog

**Issue ID**:
A short random identifier, unique without coordination between branches. Assigned at creation and never changes.
_Avoid_: number, key

**Known IDs**:
Every Issue ID that exists or ever existed in the repository (working tree and history). A new Issue ID never equals, prefixes or is prefixed by one.
_Avoid_: used IDs

**Reserved word**:
The ID-shaped first segment of a branch name. A new Issue ID is never equal to, a prefix of, or prefixed by one, so no new Issue can silently link to an existing branch.
_Avoid_: blocked ID

**Status**:
The lifecycle value stored in an Issue file: open, in-progress, paused or closed.
_Avoid_: state, stage

**Stored Status**:
The Status written in an Issue file, as opposed to the Effective Status shown to users.
_Avoid_: raw status

**Frontmatter**:
The block of `key: value` lines at the top of an Issue file, between two `---` lines. It holds the Issue's ID, title, Status and other fields.
_Avoid_: header, metadata

**Slug**:
The lowercase, hyphenated form of an Issue's title at creation, used in its filename after the Issue ID.
_Avoid_: handle

**Linked Branch**:
A git branch whose name, after any prefix directory such as `issue/`, starts with an Issue's ID, tying the branch to that Issue.
_Avoid_: feature branch

**Effective Status**:
The Status shown to users, computed from the stored Status, the Issue's Linked Branches and any Closing Commit.
_Avoid_: derived status, real status

**Default Branch**:
The branch that holds the integrated state of the product, usually `main`. Work counts as done only once it reaches this branch.
_Avoid_: trunk, master (unless that is its actual name)

**Closing Commit**:
A commit on the Default Branch whose message declares that it closes an Issue, with a line `Closes: <id>`.
_Avoid_: fixing commit, closing keyword

**Comment**:
A dated note appended to an Issue by a human or an agent.
_Avoid_: reply, update

**Format version**:
The version of the Issue file format. v1 is the current one. A breaking change adds a `version` key to `config.yml` and ships a migration command in the same release.
_Avoid_: schema version

**Agent**:
An AI coding tool that reads and edits Issues directly as files or through the CLI.
_Avoid_: bot

## Relationships

- A **Tracker** contains zero or more **Issues**.
- An **Issue** has exactly one **Issue ID** and one stored **Status**.
- An **Issue** has zero or more **Linked Branches** and zero or more **Comments**.
- An **Issue** has one **Effective Status**, which equals its stored **Status** unless a **Closing Commit** or a **Linked Branch** changes it.
- A **Closing Commit** makes the **Effective Status** closed. A **Linked Branch** only ever makes it in-progress; merging a branch does not close anything by itself.
- Reopening an **Issue** cancels the effect of every **Closing Commit** made before the reopen.
