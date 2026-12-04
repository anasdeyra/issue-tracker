# SRD: Git-based Issue Tracker (`iss`) v1

Status: Draft v1
Date: 2026-12-03
Companion documents: [PRD](prd.md) (why and what), [v1 plan](plan-v1.md) (build order), [CONTEXT.md](../CONTEXT.md) (terms), [ADRs](adr/).

## 1. Purpose and scope

This document states how `iss` v1 must behave, precisely enough to implement and test it without further decisions. The PRD explains why. Where the two disagree, this document wins for behaviour and the PRD wins for scope.

Out of scope here: everything listed as out of scope in [PRD §7](prd.md#7-scope).

## 2. Conventions

- **MUST**, **MUST NOT**, **SHOULD** and **MAY** are used as in RFC 2119.
- Every requirement has an ID such as `FMT-3`. Tests cite these IDs (§13).
- Terms in bold capitals (Issue, Status, Effective Status, Linked Branch, Default Branch, Closing Commit, Comment, Agent) have the meaning given in [CONTEXT.md](../CONTEXT.md).
- "Stored Status" is the `status` value in the Issue file. "Repository root" is the top of the git working tree.
- Example ID used throughout: `a3f9k`.

## 3. System overview

`iss` is one executable with no daemon and no persistent state outside the repository. Each invocation:

1. Finds the repository root and `.issues/`.
2. Reads the Issue files it needs.
3. Asks `git` for refs and history when the command needs Effective Status or ID generation.
4. Prints a result, and for write commands rewrites or creates exactly one Issue file (or, for `sync`, each file it changes).

Internal components, each a Go package (see [plan](plan-v1.md#3-code-layout)):

| Component | Responsibility | Talks to git |
|---|---|---|
| `issue` | File format: parse, validate, edit, render new files, slugs, Comments. ID alphabet, length, generation and prefix resolution. Effective Status rules. Pure functions only. | No |
| `gitx` | Runs `git` and parses its output: repository root, refs, known IDs from history, Closing Commits, user name, branch switch. | Yes |
| `cli` | Argument parsing, command dispatch, text and JSON output, exit codes, editor launch. | Through `gitx` |

## 4. Environment and constraints

- **ENV-1** `iss` MUST be a single executable built with Go and `CGO_ENABLED=0`, for linux, darwin and windows on amd64 and arm64.
- **ENV-2** The only runtime dependency MUST be `git` 1.8.4 or later on `PATH`. 1.8.4 is the oldest version the test suite was run on; 1.8.3.1 fails because it lacks `%(symref)` in `for-each-ref`, which `origin/HEAD` detection needs.
- **ENV-3** Build dependencies MUST be the Go standard library plus `go.yaml.in/yaml/v3`. Adding another dependency requires a recorded decision.
- **ENV-4** `iss` MUST NOT open network connections, and MUST NOT run git commands that do (`fetch`, `pull`, `push`, `clone`, `ls-remote`).
- **ENV-5** `iss` MUST NOT create commits, change the index, or change git configuration. The only git command that changes repository state is `git checkout`, run by `iss start`.

## 5. Data format

### 5.1 Layout

```
<repository root>/
  .issues/
    README.md                 written by `iss init`; not an Issue
    config.yml                optional
    a3f9k-login-fails.md      one file per Issue
```

- **FMT-1** The tracker directory MUST be `.issues/` at the repository root.
- **FMT-2** An Issue file is every regular file directly inside `.issues/` whose name ends in `.md`, except `README.md`. Subdirectories and other files MUST be ignored.
- **FMT-3** The filename MUST be `<id>.md` or `<id>-<slug>.md`. The filename ID is the text before the first `-`, or before `.md` when there is no `-`. It MUST equal the frontmatter `id`.
- **FMT-4** Files MUST be UTF-8. A leading byte order mark MUST be tolerated on read and preserved on write.
- **FMT-5** LF and CRLF line endings MUST both be accepted. An edit MUST keep the line ending style of the file, judged by its first line. New files use LF.

### 5.2 Frontmatter

- **FMT-6** A file MUST start with a line `---`. The frontmatter ends at the next line that is exactly `---`. The text between is a YAML mapping.
- **FMT-7** Values MUST be read as the text of YAML scalars, not as typed values. For example `id: 2345` is the ID `2345`, not a number.
- **FMT-8** Keys:

| Key | Required | Form | Rule |
|---|---|---|---|
| `id` | yes | scalar | Matches the ID grammar (ID-1). |
| `title` | yes | scalar | Not empty after trimming. One line. |
| `status` | yes | scalar | One of `open`, `in-progress`, `paused`, `closed`. |
| `created` | yes | scalar | UTC timestamp `YYYY-MM-DDTHH:MM:SSZ`. |
| `labels` | no | sequence of scalars | Each label is not empty and contains no whitespace and no comma. |
| `assignee` | no | scalar | One line. |
| `reopened` | no | scalar | Same form as `created`. Set when an Issue is reopened (ST-6). |

- **FMT-9** Unknown keys MUST be allowed, preserved on every edit, and otherwise ignored.

### 5.3 Body and Comments

- **FMT-10** The body is everything after the closing `---` line. The description is the body up to the first line that is exactly `## Comments`. Everything after that line is the Comments section.
- **FMT-11** In the Comments section, a Comment starts at a line matching `^### (\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z) (.+)$`. The two groups are the Comment time and author. The Comment text is every following line up to the next such line or the end of file, with leading and trailing blank lines removed. Lines before the first Comment heading are kept in the file and ignored.
- **FMT-12** Appending a Comment MUST: add a final newline to the file if it lacks one; add `\n## Comments\n` if the file has no `## Comments` line; then add `\n### <time> <author>\n<text>\n`. Nothing else in the file changes.
- **FMT-13** In appended Comment text, trailing whitespace on each line MUST be removed, and a line that matches the Comment heading pattern MUST be prefixed with one space so it does not start a new Comment.

### 5.4 Slug

- **FMT-14** The slug is made from the title at creation: lowercase it, replace every run of characters other than `a`-`z` and `0`-`9` with one `-`, trim `-` from both ends, cut to 50 characters, and trim a trailing `-` again. An empty slug gives the filename `<id>.md`.
- **FMT-15** The filename MUST NOT change when the title changes. Only `iss reid` renames an Issue file.

### 5.5 New file

- **FMT-16** `iss new` MUST write exactly this shape, omitting `labels` and `assignee` when not given and omitting the body block when no body is given:

```markdown
---
id: a3f9k
title: Login fails when password contains a plus sign
status: open  # open | in-progress | paused | closed
labels: [bug, auth]
assignee: anas
created: 2026-12-03T10:15:00Z
---

Body text, ending with a newline.
```

### 5.6 Editing

- **FMT-17** Setting a key MUST replace only the lines of that key's current value, and MUST keep a trailing comment on the key's line.
- **FMT-18** A key that is not present MUST be added on a new line directly before the closing `---`.
- **FMT-19** Removing a key MUST remove only the lines of that key.
- **FMT-20** `labels` MUST be written in flow style, `labels: [a, b]`, each label encoded per FMT-21. Setting an empty label list removes the key.
- **FMT-21** `status`, `created` and `reopened` MUST be written as plain scalars. Other string values MUST be written with the YAML library's string encoding, which adds quotes only when needed.
- **FMT-22** Edits MUST NOT re-serialise the frontmatter. Every byte outside the changed key's lines, including key order, comments and blank lines, MUST stay identical.
- **FMT-23** Every write MUST go to a temporary file in `.issues/` followed by a rename over the target, so a crash never leaves a partial Issue file. Temporary files MUST NOT end in `.md`.

### 5.7 Configuration

- **FMT-24** `.issues/config.yml` is optional. Recognised keys: `default_branch` (string, see ST-1) and `branch_prefix` (string such as `issue/`, see START-3). Unknown keys MUST be ignored. A missing file means defaults.

### 5.8 Validity

A file is valid when it has none of the errors below. These rules are used by `iss validate` and by every command that reads Issues.

| ID | Kind | Condition |
|---|---|---|
| VAL-1 | error | No opening `---` line, or no closing `---` line. |
| VAL-2 | error | Frontmatter is not a YAML mapping, or has a duplicate key. When a line starts with `<<<<<<<`, `=======` or `>>>>>>>`, the message MUST say the file has an unresolved merge conflict. |
| VAL-3 | error | A required key is missing or empty. |
| VAL-4 | error | A key's value breaks FMT-8. |
| VAL-5 | error | The filename ID differs from `id` (FMT-3). |
| VAL-6 | error | Two or more files have the same `id`. Reported on each file, naming the others and recommending `iss reid` on the one with the later `created`. |
| VAL-7 | error | `config.yml` exists and is not a YAML mapping. |
| VAL-8 | warning | One Issue ID is a prefix of another. Prefix resolution then needs the full ID. |

- **VAL-9** Every finding MUST carry the file path relative to the repository root and a 1-based line number (the line of the offending key, or 1 when no better line exists).

## 6. Issue ID generation

- **ID-1** Grammar: `^[23456789abcdefghjkmnpqrstvwxyz]{4,}$`. The alphabet has 30 characters and leaves out `0`, `1`, `i`, `l`, `o` and `u`.
- **ID-2** Known IDs `K` are the union of:
  1. the filename ID and the `id` value of every Issue file in the working tree;
  2. the filename ID of every `.issues/*.md` file ever added in a commit reachable from any ref, including deleted and renamed files.

  Values that do not match ID-1 are skipped. `n` is the size of `K`.
- **ID-3** Reserved words `R` are the first `-`-separated segment of the last path segment of every local and remote-tracking branch name, when that segment matches ID-1. `R` is not counted in `n`.
- **ID-4** Length `L` is the smallest integer of at least 4 for which `30^L >= 1000 * max(n, 100)`. This gives 4 characters up to 810 known IDs and 5 characters up to 24,300.
- **ID-5** Each character MUST be drawn uniformly from the alphabet using the operating system's secure random source, with rejection sampling so there is no modulo bias. IDs MUST NOT be derived from time, title, content or host.
- **ID-6** A candidate MUST be rejected when, for any `x` in `K` or `R`, it equals `x`, it is a prefix of `x`, or `x` is a prefix of it.
- **ID-7** After 20 consecutive rejections, `L` increases by one and drawing continues.
- **ID-8** The Issue file MUST be created with exclusive create. If the file exists, the candidate is rejected and drawing continues.
- **ID-9** Residual risk: a clone cannot see IDs on branches it has not fetched. With `u` such unseen IDs, the chance that one new ID clashes is at most about `u / 30^L`, which stays at or below 0.1 percent while `u <= max(n, 100)`. VAL-6 detects a clash and `iss reid` repairs it.

### 6.1 Prefix resolution

- **ID-10** A command that takes an `<id>` argument MUST lowercase it, then resolve it against the IDs of Issue files in the working tree: an exact match wins; otherwise exactly one ID starting with the argument is selected.
- **ID-11** No match MUST fail with `no Issue matches "<arg>"`. Several matches MUST fail with `"<arg>" is ambiguous:` followed by up to 10 matching IDs and titles.

## 7. Effective Status

See [ADR 0003](adr/0003-closing-commits-not-merge-detection.md) for the reasoning.

- **ST-1** Default Branch name `D`: the `default_branch` value in `config.yml`; otherwise the branch that `refs/remotes/origin/HEAD` points to; otherwise `main` when `refs/heads/main` or `refs/remotes/origin/main` exists; otherwise `master` by the same test; otherwise there is no Default Branch.
- **ST-2** Default refs are `refs/heads/D` and `refs/remotes/origin/D`, whichever exist. A commit is on the Default Branch when it is reachable from either.
- **ST-3** A Closing Commit for Issue `X` is a commit on the Default Branch whose message has a line matching, case-insensitively, `^\s*closes:\s*(.*)$`, where the captured text, split on commas and whitespace, contains `X` exactly. Tokens that are not exact Issue IDs MUST be ignored. For each Issue, only the Closing Commit with the latest committer time matters.
- **ST-4** A Linked Branch of Issue `X` is a ref under `refs/heads/` or `refs/remotes/<remote>/`, other than a `HEAD` ref or a default ref, whose last path segment equals `X` or starts with `X-`. Local branches are shown by short name (`a3f9k-fix-login`), remote ones as `<remote>/<name>`.
- **ST-5** Rules, applied in order; the first that matches decides:

| # | Condition | Effective Status | Reason shown |
|---|---|---|---|
| 1 | Stored Status is `closed` | `closed` | none |
| 2 | A Closing Commit exists whose committer time is later than `reopened` (or `reopened` is absent) | `closed` | `closed by <short hash> on <D>` |
| 3 | Stored Status is `open` and at least one Linked Branch exists | `in-progress` | `branch <name> exists` (local branches first, then by name) |
| 4 | Otherwise | stored Status | none |

- **ST-6** Any command that sets a stored Status other than `closed` on an Issue whose Effective Status is `closed` MUST also set `reopened` to the current time.
- **ST-7** Effective Status MUST be computed on every invocation that shows it. No command except `iss sync` writes it into a file.
- **ST-8** When there is no Default Branch, rule 2 never applies. A repository with no commits MUST work and has no Linked Branches and no Closing Commits.

## 8. Command-line interface

### 8.1 Common behaviour

- **CLI-1** Form: `iss <command> [arguments] [flags]`. Flags MAY appear before or after positional arguments. `--` ends flag parsing. Long flags use `--name value` or `--name=value`.
- **CLI-2** `iss help`, `iss help <command>` and `iss <command> --help` print usage with every flag and one example. `iss version` and `iss --version` print the version.
- **CLI-3** The repository root is found with `git rev-parse --show-toplevel` from the current directory, so `iss` works from any subdirectory. Outside a repository: `not a git repository`. Without `.issues/` (except for `init`): `no .issues/ directory; run "iss init"`.
- **CLI-4** Results go to stdout. Errors and warnings go to stderr, prefixed `iss: `. Every error message MUST say what failed and, where one exists, the next step. No colour in v1.
- **CLI-5** Paths in output are relative to the repository root and use `/`.
- **CLI-6** Exit codes: `0` success; `1` failure, including `validate` errors; `2` usage error (unknown command or flag, missing or extra argument, bad flag value).
- **CLI-7** Time is the current UTC time truncated to seconds.
- **CLI-8** The Comment author is `--author` when given, otherwise `git config user.name`. If both are empty the command fails with `no author; set git user.name or pass --author`.
- **CLI-9** The editor is `$VISUAL`, then `$EDITOR`, then `vi` on Unix and `notepad` on Windows. On Unix it runs as git does, through `sh -c '<editor> "$1"' sh <file>`. On Windows the editor string is split on spaces outside double quotes.
- **CLI-10** A flag documented as a list (`--label`, `--status`, `--add-label`, `--remove-label`) MAY be repeated, and each value MAY hold several comma-separated items.
- **CLI-11** A command that reads all Issues and meets an invalid file MUST skip it, warn once per file on stderr with `run "iss validate"`, and carry on. A command that targets one invalid Issue MUST fail.

### 8.2 `iss init`

- **INIT-1** Creates `.issues/` and `.issues/README.md` (§12) when they do not exist. An existing README MUST NOT be overwritten. Does not create `config.yml`.
- **INIT-2** Prints each path it created, or `already initialised`, then a short snippet to paste into `AGENTS.md` or `CLAUDE.md` that points Agents at `.issues/README.md`. Exit 0 in both cases.

### 8.3 `iss new <title...>`

- **NEW-1** Flags: `--label`, `--assignee <name>`, `--body <text>`, `--body-file <path>` (`-` reads stdin). `--body` and `--body-file` together are a usage error.
- **NEW-2** Positional arguments are joined with single spaces to form the title. An empty title, or one with a line break, is a usage error.
- **NEW-3** Generates an ID (§6), writes the file (FMT-16) with `created` set to now, and prints `<id> <path>` on one line.
- **NEW-4** Writes exactly one new file and changes no other file.

### 8.4 `iss list`

- **LIST-1** Flags: `--status` (Effective Status values), `--label` (an Issue must have every label given), `--assignee <name>`, `--all`, `--json`.
- **LIST-2** Without `--status` or `--all`, Issues whose Effective Status is `closed` are left out. `--status` replaces that default. `--all` removes every status filter.
- **LIST-3** Order: `created` newest first, then ID ascending.
- **LIST-4** Text output: one line per Issue with aligned columns `<id>  <effective status>  <title>`, then `  [<labels comma-separated>]` when there are labels and `  @<assignee>` when set. No matches print nothing and exit 0.
- **LIST-5** `--json` prints a JSON array of Issue objects (§9).

### 8.5 `iss show <id>`

- **SHOW-1** Text output, in this order: `<id>  <title>`; `Status:` the Effective Status, followed by `(stored: <s>; <reason>)` when it differs from the stored Status; `Labels:`, `Assignee:`, `Created:`, `Reopened:` when set; `Branches:` the Linked Branches; `File:` the path; a blank line and the description; then `Comments (<count>)` and each Comment as its time and author on one line followed by its text indented by two spaces.
- **SHOW-2** `--json` prints one Issue object with `description` and `comments` (§9).

### 8.6 `iss edit <id>`

- **EDIT-1** Flags: `--title <text>`, `--assignee <name>` (an empty value removes the key), `--add-label`, `--remove-label`. With any flag, the CLI applies the changes through §5.6 and prints the path.
- **EDIT-2** Without flags, the CLI opens the file in the editor (CLI-9). After the editor exits, it validates the file. On errors it prints them and exits 1, leaving the file as edited.
- **EDIT-3** Changing the title does not rename the file (FMT-15).

### 8.7 `iss comment <id> [text...]`

- **COM-1** The Comment text is the remaining arguments joined with spaces, or the contents of `--file <path>` (`-` reads stdin). Empty text is a usage error. `--author` overrides the author (CLI-8).
- **COM-2** Appends the Comment per FMT-12 and FMT-13 and prints the path.

### 8.8 `iss status <id> <status>`, `iss close <id>`, `iss reopen <id>`

- **STAT-1** `iss status` sets the stored Status to one of the four values. Any other value is a usage error.
- **STAT-2** `iss close` sets `closed`. With `--reason <text>` it also appends a Comment `Closed: <text>` (author per CLI-8).
- **STAT-3** `iss reopen` sets `open`.
- **STAT-4** All three apply ST-6.
- **STAT-5** When neither the stored Status nor `reopened` would change, the command writes nothing, prints `<id> is already <status>`, and exits 0.

### 8.9 `iss start <id>`

- **START-1** Fails with `<id> is closed; run "iss reopen <id>" first` when the Effective Status is `closed`.
- **START-2** When a Linked Branch exists, runs `git checkout <name> --`, preferring a local branch and otherwise `git checkout --track <remote>/<name> --` for the first remote one by name, for which git creates a tracking branch.
- **START-3** Otherwise runs `git checkout -b <branch_prefix><id>-<slug>` from the current `HEAD`, where the slug is taken from the filename. When the filename has no slug, the branch is `<branch_prefix><id>`. `branch_prefix` defaults to empty.
- **START-4** Prints the branch name, then `When the fix is ready, add this line to its commit message:` and `Closes: <full id>`. When the stored Status is `paused`, also prints that the Issue stays paused until its Status is set to `open`.
- **START-5** A git failure (for example local changes that block the switch) is passed through on stderr and the command exits 1.

### 8.10 `iss sync`

- **SYNC-1** For each Issue whose Effective Status is `closed` while its stored Status is not, sets `status: closed` per §5.6. No other file and no other key changes.
- **SYNC-2** Prints each changed path, or `nothing to sync`.

### 8.11 `iss validate`

- **VALC-1** Checks every Issue file and `config.yml` against §5.8. Uses no git command other than CLI-3.
- **VALC-2** Prints each finding as `<path>:<line>: <error|warning>: <message>`, sorted by path and line, then a summary `<files> files, <errors> errors, <warnings> warnings`.
- **VALC-3** Exits 1 when there is at least one error, otherwise 0.

### 8.12 `iss reid <file>`

- **REID-1** The argument is a path to an Issue file, relative to the current directory or absolute. A path outside `.issues/` is an error.
- **REID-2** Generates a new ID (§6; the old ID stays in `K`), rewrites the `id` line per §5.6, renames the file to `<new id>-<old slug>.md` (or `<new id>.md`), and appends the Comment `Issue ID changed from <old> to <new>.`
- **REID-3** Prints `<old> -> <new> <new path>`. When Linked Branches with the old ID exist, also prints that they are not renamed.

## 9. JSON output

- **JSON-1** An Issue object has these fields, always present:

| Field | Type | Meaning |
|---|---|---|
| `id` | string | Issue ID |
| `title` | string | |
| `status` | string | Stored Status |
| `effective_status` | string | §7 |
| `effective_reason` | string | Reason from ST-5, empty when Effective Status equals stored Status |
| `labels` | array of strings | Empty array when none |
| `assignee` | string or null | |
| `created` | string | Timestamp as in the file |
| `reopened` | string or null | |
| `path` | string | Relative to the repository root, `/` separators |
| `linked_branches` | array of strings | Names as in ST-4, sorted |
| `closing_commit` | string or null | Full hash of the latest Closing Commit later than `reopened`, else null |

- **JSON-2** `iss show --json` adds `description` (string) and `comments` (array of objects with `time`, `author`, `text`).
- **JSON-3** Within v1, fields MAY be added and MUST NOT be renamed, removed or change type.
- **JSON-4** Errors in `--json` mode still go to stderr as text. Stdout holds only valid JSON or nothing.

## 10. Git interaction

- **GIT-1** `git` MUST be run as a child process with an argument array, never through a shell, with the repository root as working directory.
- **GIT-2** The number of git processes per command MUST NOT grow with the number of Issues or refs. Budgets: `list` and `show` at most 5, `new` at most 4.
- **GIT-3** Exit status and stderr of a failed git command MUST be reported, except for the "no commits yet" case, which counts as empty history (ST-8).

Informative: the expected invocations are

| Purpose | Command |
|---|---|
| Repository root | `git rev-parse --show-toplevel` |
| Refs and `origin/HEAD` target | `git for-each-ref --format=%(refname)%00%(symref) refs/heads refs/remotes` |
| Known IDs from history | `git log --all --no-renames --diff-filter=A --name-only --format= -- .issues/` |
| Closing Commits | `git log <default refs> -i -E --grep=^[[:space:]]*closes: --format=%H%x00%ct%x00%B%x00` |
| Author | `git config --get user.name` |
| Start | `git checkout <name> --`, `git checkout --track <remote>/<name> --` or `git checkout -b <name>` |

## 11. Non-functional requirements

- **NFR-1 Performance.** On the reference fixture below, on a GitHub-hosted `ubuntu-latest` runner, median wall time MUST be under: `list` 200 ms, `show` 200 ms, `validate` 500 ms, `new` 1 s.
  - Reference fixture: 1,000 Issues in the working tree; 10,000 commits on the Default Branch, 500 of them Closing Commits; 100 local and 100 remote-tracking branches, 50 of them Linked Branches; 2,000 Issue files added over history.
  - If a budget is missed, a cache under `.git/iss/` keyed by ref tips MAY be added. It MUST be safe to delete at any time.
- **NFR-2 Portability.** All tests MUST pass on Linux, macOS and Windows.
- **NFR-3 Data safety.** No command deletes an Issue file. Writes follow FMT-23. A failed command leaves no temporary file behind.
- **NFR-4 Security.** IDs and slugs MUST be checked against their grammar before they are used in a path or ref name. Files are only written inside `.issues/`. No network access (ENV-4).
- **NFR-5 Compatibility.** This is format version 1. Before any breaking format change, a `version` key is added to `config.yml` and a migration command ships in the same release. JSON follows JSON-3.

## 12. Agent README

- **AGT-1** `iss init` writes `.issues/README.md`. It MUST stay under 150 lines and MUST cover:
  1. What an Issue is, and that every `.md` file in `.issues/` except the README is one.
  2. The file format with a complete example (FMT-16) and the meaning of each Status.
  3. Finding work: prefer `iss list --json`; when reading files directly, the stored Status can lag behind the Effective Status.
  4. Creating an Issue without the CLI: pick 6 characters at random from the ID alphabet, check no existing filename starts with them, name the file `<id>-<slug>.md`, and set `created` to the current UTC time.
  5. Adding a Comment by hand, with the exact heading format (FMT-11).
  6. Closing: set `status: closed` in the same commit as the fix, and add the line `Closes: <id>` to that commit message.
  7. Reopening by hand: set `status: open` and `reopened` to the current UTC time.
  8. Resolving a merge conflict in an Issue: keep both sides' Comments; for frontmatter, pick one value per key.
  9. Running `iss validate` when the CLI is available.

## 13. Verification

- **VER-1** Every requirement ID in this document MUST be covered by at least one automated test. A test names the IDs it covers in a comment, for example `// covers: ST-5 rule 3`.
- **VER-2** The CLI entry point MUST accept injected arguments, environment, working directory, stdin, stdout, stderr, clock and random source, and MUST NOT use global state, so tests run in process and in parallel.
- **VER-3** Integration tests MUST use real `git` in temporary repositories. No git mocks.
- **VER-4** CI runs `gofmt` check, `go vet` and `go test -race ./...` on Linux, and `go test ./...` on macOS and Windows.

### 13.1 Traceability from the PRD

| PRD | SRD |
|---|---|
| PR1 | NEW-4, ID-8 |
| PR2 | ENV-4, ENV-5, START-2, START-3 |
| PR3 | FMT-17 to FMT-23 |
| PR4 | CLI-3 |
| PR5 | LIST-5, SHOW-2, JSON-1 to JSON-4 |
| PR6 | VAL-1 to VAL-9, VALC-1 to VALC-3 |
| PR7 | FMT-7, FMT-9, CLI-11 |
| PR8 | ST-1 to ST-8 |
| PR9 | ID-2 to ID-8 |
| PR10 | ST-5, SHOW-1, JSON-1 |
| PR11 | SYNC-1, SYNC-2 |
| PR12 | START-4 |
