# PRD: Git-based Issue Tracker (`iss`)

Status: Draft v3
Date: 2026-12-03
Companion documents: [SRD](srd.md) (how the system must behave), [v1 plan](plan-v1.md) (how we build it), [CONTEXT.md](../CONTEXT.md) (terms), [ADRs](adr/).

## 1. Problem

Teams track work in a hosted tool (GitHub Issues, Linear, Jira) that is separate from the code. This causes three problems:

- **Context is split.** An Issue's history is not in the repository, so it is not versioned, not branched, and not available offline.
- **Agents cannot reach Issues easily.** An AI coding agent needs an API token and a network call to read or update the Issue it is working on. Many agent sandboxes have neither.
- **Status drifts from reality.** Starting and finishing the work that resolves an Issue does not update the Issue.

## 2. Goal

A tracker that lives inside the product repository. Issues are plain Markdown files committed with the code. Humans use a small CLI called `iss`. Agents read and edit the files directly, or use the same CLI. No server, no CI job, no account, no database, no network.

### Non-goals

- Replacing a hosted tracker for non-technical stakeholders.
- Planning features: sprints, estimates, roadmaps, time tracking.
- Real-time collaboration. Issues travel the way code does: through commits, branches and merges.

## 3. Users and jobs

| User | Job to be done |
|---|---|
| **Developer** in a terminal and editor | Capture an Issue in seconds, see what is open, start work on one, and have it close when the fix lands, without leaving the repository. |
| **Agent** (AI coding tool) | Find work, read its full context, record progress as Comments, and close the Issue in the same commit as the fix, using file reads and writes alone if needed. |
| **Maintainer / reviewer** | See Issue changes in the same pull request as the code, as small readable diffs. |

Non-users for v1: people who need a web UI.

### User stories

1. As a developer, I run `iss new "Login fails with a plus sign"` and get an Issue ID and a file, with no setup beyond `iss init`.
2. As a developer, I run `iss list` and see open work, with Issues that someone has started shown as in-progress, even though nobody edited their files.
3. As a developer, I run `iss start a3f9k` and land on a branch for that Issue. When my commit with `Closes: a3f9k` reaches `main`, `iss list` shows the Issue closed.
4. As an Agent, I read `.issues/README.md`, find an open Issue, append a Comment, set `status: closed` in the same commit as my fix, and `iss validate` passes.
5. As a reviewer, I see the new Issue file or the status change in the pull request diff next to the code.
6. As a developer whose clone missed a branch, I learn about a duplicate Issue ID from `iss validate` and fix it with `iss reid`.

## 4. Success metrics

- **Time to first Issue.** A new user creates, lists and closes an Issue within 2 minutes of installing the CLI, with no configuration beyond `iss init`.
- **Agent autonomy.** An Agent completes the full Issue lifecycle (create, comment, close) using only file reads and writes, with zero tool-specific setup, and `iss validate` passes afterwards.
- **Merge friendliness.** Two branches that create different Issues merge with no conflict. Two branches that edit the same Issue produce a readable conflict that is resolved by hand in under a minute.
- **ID safety.** A new Issue ID never collides with an ID the clone can see. Between clones that have not fetched each other, the chance that a new ID clashes is at most 0.1 percent, as long as the unseen Issues are no more numerous than the seen ones ([SRD §6](srd.md#6-issue-id-generation)).
- **Speed.** `iss list` over 1,000 Issues, including Effective Status, returns in under 200 ms on the reference fixture ([SRD §11](srd.md#11-non-functional-requirements)).

## 5. Prior art

| Tool | How it stores Issues | Why it does not meet this goal |
|---|---|---|
| Hosted trackers (GitHub Issues, Linear, Jira) | Server database | Needs network, accounts and API tokens. Not versioned with the code. |
| git-bug | Git objects under custom refs, no files in the tree | Agents cannot read or edit Issues with plain file access. Issues are not part of pull request diffs. |
| Backlog.md | Markdown files in the repository | Sequential task numbers, so two branches that each create a task can pick the same number. |

`iss` combines plain files in the main tree (ADR 0001) with IDs that need no coordination between branches (ADR 0002) and status computed from git (ADR 0003).

## 6. Decisions

| Decision | Choice | Record |
|---|---|---|
| Primary users | Humans and Agents, equally | this PRD |
| Storage | One Markdown file per Issue in the main tree, under `.issues/` | [ADR 0001](adr/0001-issues-as-files-in-main-tree.md) |
| Issue ID | Short random ID, repo-aware collision avoidance. No numbers, no server, no CI | [ADR 0002](adr/0002-random-ids-with-repo-aware-collision-avoidance.md) |
| Status set | `open`, `in-progress`, `paused`, `closed` | this PRD |
| Status automation | Effective Status computed from git. A Linked Branch makes an Issue in-progress. Only a Closing Commit closes it | [ADR 0003](adr/0003-closing-commits-not-merge-detection.md) |
| Comments | Appended to the Issue file. Concurrent Comments on one Issue conflict on merge, resolved by keeping both | [ADR 0001](adr/0001-issues-as-files-in-main-tree.md) |
| Close reason | `iss close --reason` appends a Comment. No structured resolution field in v1 | this PRD |
| `iss sync` | Writes `closed` into files whose Effective Status is closed. Never writes `in-progress` | this PRD |
| v1 interface | CLI only | this PRD |
| CLI name | `iss` | this PRD |
| Implementation | Go, single static binary, shells out to `git` | this PRD |
| Distribution | `go install`, plus prebuilt binaries on GitHub Releases | this PRD |
| Comment author | `git config user.name`, overridable with `--author` | this PRD |
| Linked Branch name | `<id>-<slug>`, optionally under a prefix directory such as `issue/` | this PRD |

Terms are defined in [CONTEXT.md](../CONTEXT.md).

## 7. Scope

### In scope (v1)

1. **Issue file format.** Markdown with YAML frontmatter under `.issues/`, documented and stable so Agents can edit by hand. The filename starts with the Issue ID and is never renamed, except by `iss reid`.
2. **Commands.**

   | Command | Purpose |
   |---|---|
   | `iss init` | Create `.issues/` and a README that teaches Agents the format and workflow. |
   | `iss new <title>` | Create an Issue. Flags for labels, assignee and body. |
   | `iss list` | List Issues, filtered by Effective Status, label and assignee. `--json` for tools. |
   | `iss show <id>` | Show one Issue with its Comments, Linked Branches and the reason for its Effective Status. `--json` for tools. |
   | `iss edit <id>` | Open the file in the editor, or set fields with flags. |
   | `iss comment <id> <text>` | Append a Comment. |
   | `iss status <id> <status>` | Set the stored Status. `iss close` (with optional `--reason`) and `iss reopen` are shortcuts. |
   | `iss start <id>` | Create or switch to the Issue's Linked Branch, and print the Closing Commit line to use. |
   | `iss sync` | Write `closed` into files whose Effective Status is closed. |
   | `iss validate` | Check every Issue file. For CI and pre-commit use. |
   | `iss reid <file>` | Give an Issue a new ID after a duplicate is found. |

3. **ID prefixes.** Any unambiguous prefix of an Issue ID works on the command line. An exact match always wins.
4. **Closing Commits.** A line `Closes: <id>` in any commit message on the Default Branch closes that Issue, whatever merge strategy brought it there.

### Out of scope (v1)

- Incremental Issue numbers, a central ID server, or a numbering CI job (ADR 0002).
- Closing an Issue by detecting a merged branch without a Closing Commit (ADR 0003).
- Web UI, TUI, or a generated HTML board.
- Import from or sync with GitHub, Linear or Jira.
- Notifications, permissions, user accounts.
- Attachments beyond what Markdown links allow.
- Priorities, estimates, sprints, time tracking. Labels such as `p1` cover priority.
- Structured close reasons such as `wontfix` or `duplicate`.
- Cross-repository Issues.
- Git hooks installed by the CLI.
- Showing Issues that exist only on other branches. `iss list` shows the Issues in the current working tree.
- Homebrew, Scoop and other package managers.

## 8. Key behaviours

These are summaries. The SRD is normative.

- **Issue file.** YAML frontmatter with `id`, `title`, `status`, `created` and optional `labels`, `assignee`, `reopened`. Unknown keys are kept. The Markdown body holds the description and then a `## Comments` section with one dated heading per Comment ([SRD §5](srd.md#5-data-format)).
- **Issue IDs.** Drawn at random from 30 unambiguous characters. The length grows with the number of Issues the repository has ever had, starting at 4. Candidates that equal, prefix or are prefixed by any known ID are rejected ([SRD §6](srd.md#6-issue-id-generation)).
- **Effective Status.** Stored `closed` stays closed. A Closing Commit newer than the last reopen makes the Issue closed. Otherwise an open Issue with a Linked Branch is in-progress. Otherwise the stored Status applies. `paused` is never overridden by a branch ([SRD §7](srd.md#7-effective-status)).
- **Safety.** The CLI never commits, pushes, fetches or contacts a network. Every write touches one Issue file and keeps unrelated bytes unchanged.

## 9. Product requirements

| ID | Requirement |
|---|---|
| PR1 | Creating an Issue writes exactly one new file and touches no other file. |
| PR2 | Every command works offline. The CLI never commits, pushes or fetches. `iss start` only creates or switches a branch. |
| PR3 | A command that changes an Issue rewrites only that Issue's file and keeps unrelated content byte for byte. |
| PR4 | The CLI works from any subdirectory of the repository. |
| PR5 | `iss list` and `iss show` offer `--json` with a documented schema that only grows, including stored and Effective Status. |
| PR6 | `iss validate` exits non-zero and names the file and line of every error, including duplicate IDs and a filename that does not match its `id`. |
| PR7 | A hand-written file that passes `iss validate` is accepted by every command. |
| PR8 | Effective Status follows ADR 0003 for merge commits, fast-forwards, rebases and squashes. A newly started branch never makes an Issue closed. |
| PR9 | A generated ID never equals, prefixes or is prefixed by a known ID. |
| PR10 | `iss show` and `iss list` explain an Effective Status that differs from the stored Status, for example "closed by 4e1c2a9 on main". |
| PR11 | `iss sync` changes only files whose Effective Status is closed while their stored Status is not. |
| PR12 | `iss start` prints the exact `Closes: <id>` line to put in the fixing commit. |

The SRD breaks each of these into testable software requirements.

## 10. Risks and tradeoffs

| Risk | Impact | Mitigation |
|---|---|---|
| Forgotten Closing Commit | A merged fix leaves its Issue open, and in-progress while the branch exists. | `iss start` prints the line. The Agent README makes it part of the workflow. `iss close` in the fix commit works as well. |
| Stale stored Status | An Agent reading files sees `open` for an Issue closed by a Closing Commit. | Agents close in the fix commit. `iss sync` writes `closed` back. `iss list --json` is the source of truth. |
| Residual ID clash | Two clones that never fetched each other pick the same ID. Git reports no conflict because the slugs differ. | Probability bounded by design. `iss validate` detects it and `iss reid` repairs it. |
| Concurrent edits to one Issue | Merge conflict in frontmatter or at the end of the Comments. | One field per line, Comments only appended, and "keep both" as the documented resolution. `iss validate` after resolution. |
| Per-branch stored Status | The same Issue can show different stored values on two branches until they merge. | Effective Status reads shared refs, so it agrees across branches for in-progress and closed. |
| Stale remote branches | A remote branch deleted upstream but not pruned locally keeps an Issue in-progress. | Documented: `git fetch --prune`. |
| Branch name looks like an ID | A branch such as `next-release` would link to an Issue whose ID is `next`. | The generator never issues an ID equal to the first segment of an existing branch name. |
| Scan cost in large repositories | Reading history on every `iss new` and `iss list` gets slow. | Performance budget measured on a fixture. A cache keyed by ref tips is added only if the budget is missed. |
| No numeric order | IDs do not show which Issue is newer. | Sort by `created`. |

## 11. Release criteria for v1

- Every command in §7 works on Linux, macOS and Windows, for amd64 and arm64.
- Every requirement in the SRD has at least one automated test, and the test suite passes on all three operating systems.
- Scripted scenarios pass:
  - Two branches each create an Issue, then merge: no conflict.
  - Two unfetched clones create the same ID: `iss validate` reports it, `iss reid` fixes it.
  - `iss new`, then `iss start` shows in-progress, then a Closing Commit merged by merge commit, fast-forward, rebase and squash each shows closed.
  - A `paused` Issue stays paused after `iss start`.
  - A reopened Issue stays open although an older Closing Commit exists.
  - An Agent, given only the repository, finds an open Issue, adds a Comment and closes it with file edits alone, and `iss validate` passes.
- Performance budgets in the SRD are met on the reference fixture.
- Binaries for all six platform targets are attached to a tagged GitHub Release, and `go install` works.

## 12. Open questions

1. **Repository and module path.** Assumed `github.com/anasdeyra/issue-tracker` until the GitHub repository exists. Blocks the release workflow only.
2. **License.** Not chosen. Blocks the first public release only.

## 13. Plan

Milestones, tasks and their order are in the [v1 plan](plan-v1.md).
