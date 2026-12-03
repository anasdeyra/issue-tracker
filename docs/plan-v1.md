# v1 plan: `iss`

Status: Draft v1
Date: 2026-12-03
Inputs: [PRD](prd.md) (scope and release criteria), [SRD](srd.md) (normative behaviour), [CONTEXT.md](../CONTEXT.md), [ADRs](adr/).

This plan is written for AI agents and a human reviewer. Each task is sized for one agent session and one pull request. A task names the SRD requirements it covers, the files it touches, and a check that proves it is done.

## 1. Definition of done for v1

v1 is done when every release criterion in [PRD §11](prd.md#11-release-criteria-for-v1) holds and tag `v1.0.0` is published. In practice:

- All tasks below are merged.
- Every SRD requirement ID is cited by at least one passing test (VER-1).
- CI is green on Linux, macOS and Windows.
- The performance budgets in NFR-1 are met on the reference fixture.
- Release binaries for six targets are on GitHub Releases and `go install` works.

## 2. Working agreement

Every task, whoever does it, follows these rules.

1. **One task, one branch, one pull request.** Until `iss` can create Issues (T09), name branches `t<nn>-<slug>`, for example `t03-parse`. After the dogfooding step (D1), use `iss start <id>` and put `Closes: <id>` in the final commit.
2. **Tests first.** Write the failing tests for the task's SRD IDs, then the code. Each test cites what it covers: `// covers: FMT-17`.
3. **Before opening the pull request**, all three pass with no output or failures:
   ```sh
   gofmt -l .
   go vet ./...
   go test -race ./...
   ```
4. **No new dependencies.** Only the standard library and `go.yaml.in/yaml/v3` (ENV-3). Ask before adding anything else.
5. **The SRD is the contract.** If it is wrong, unclear or silent on something the task needs, stop and raise it. Fix the SRD in the same pull request only after agreement. Never diverge silently.
6. **New domain words go into [CONTEXT.md](../CONTEXT.md)** in the same pull request.
7. **Keep pull requests small.** Aim for under 400 changed lines, not counting `testdata/`.
8. **Agent brief template.** To hand a task to an agent: "Implement T<nn> from `docs/plan-v1.md`. Read the SRD sections it lists and the working agreement in §2 of the plan. Stop and ask if the SRD does not settle something."

## 3. Code layout

```
cmd/iss/main.go              Calls cli.Run with the real environment and exits with its code.
internal/cli/                One file per command (init.go, new.go, list.go, ...), plus
                             run.go (dispatch, flags, Env), output.go (text and JSON).
internal/cli/agentreadme.md  The .issues/README.md text, embedded with go:embed.
internal/issue/              Pure logic, no git and no I/O beyond byte slices:
                             parse.go, validate.go, edit.go, render.go, slug.go,
                             id.go, status.go, closing.go.
internal/issue/testdata/     Golden input and output files for byte-stability tests.
internal/gitx/               Runs git and parses its output: run.go, refs.go, history.go.
internal/testgit/            Test helpers that build temporary git repositories.
.github/workflows/ci.yml     Format, vet and test on three operating systems.
.github/workflows/release.yml  GoReleaser on tag.
.goreleaser.yaml
```

Rules: `issue` never imports `gitx` or `cli`. `gitx` returns raw data (ref names, hashes, times, messages), and `issue` holds every rule that interprets it. `cli.Run` receives an `Env` with arguments, environment variables, working directory, stdin, stdout, stderr, a clock and a random source (VER-2).

## 4. Milestones

| Milestone | Tasks | Outcome |
|---|---|---|
| M0 Foundation | T01–T02 | Buildable skeleton, CI on three operating systems, git test harness. |
| M1 Format and creation | T03–T10, D1 | `iss init`, `iss new`, `iss list`, `iss show` work with stored Status. The project starts tracking its own tasks with `iss`. |
| M2 Git-aware status | T11–T13 | Effective Status everywhere, and `iss start`. |
| M3 Lifecycle | T14–T17 | `edit`, `comment`, `status`, `close`, `reopen`, `sync`. |
| M4 Safety | T18–T21 | `validate`, `reid`, and the PRD scenario suite. |
| M5 Release | T22–T25 | Performance proven, docs, release pipeline, `v1.0.0`. |

### Dependency graph

```mermaid
graph LR
  T01 --> T02 & T03 & T06
  T02 --> T07 & T08
  T03 --> T04 & T05 & T11
  T05 & T06 & T07 & T08 --> T09
  T04 & T09 --> T10
  T10 --> D1
  T07 & T10 & T11 --> T12
  T12 --> T13 & T17
  T05 & T10 --> T14 & T15
  T12 & T15 --> T16
  T04 & T08 --> T18
  T09 & T15 --> T19
  T13 & T16 & T17 & T18 & T19 --> T20
  T18 --> T21
  T12 --> T22
  T01 --> T24
  T20 & T21 --> T23
  T22 & T23 & T24 --> T25
```

### Parallel tracks

After T01, three tracks can run at once:

- **Format track:** T03, then T04, T05 and T11 in parallel.
- **ID track:** T06.
- **Git track:** T02, then T07 and T08 in parallel.

They join at T09. After T12, the M3 tasks T14, T15 and T17 can run in parallel, and T22 (performance) can start. T24 (release pipeline) can be done at any point after T01, once the repository and license questions are settled.

## 5. Tasks

Sizes: **S** is a few hours, **M** is about a day, **L** is two to three days, for one person or one focused agent session.

### M0 Foundation

#### T01 Module skeleton and CI — S

- **Depends on:** nothing.
- **Covers:** CLI-1, CLI-2, CLI-4, CLI-6, VER-2, VER-4, ENV-1, NFR-2.
- **Files:** `go.mod`, `cmd/iss/main.go`, `internal/cli/run.go`, `internal/cli/run_test.go`, `.github/workflows/ci.yml`, `.gitignore`.
- **Do:**
  - `go mod init github.com/anasdeyra/issue-tracker` (path to confirm, PRD open question 1).
  - `cli.Run(env Env) int` with command dispatch, `help`, `version` (a `version` variable set by `-ldflags` at release, `dev` otherwise), and exit codes.
  - Flag parsing with the standard `flag` package, per command `FlagSet`. Allow flags after positional arguments by calling `Parse` again on the remaining arguments after taking each positional one.
  - CI: `gofmt -l .` must print nothing, `go vet ./...`, `go test -race ./...` on `ubuntu-latest`; `go test ./...` on `macos-latest` and `windows-latest`. Go version from `go.mod`.
- **Done when:** `iss help` and `iss version` exit 0; an unknown command and an unknown flag exit 2 with a message on stderr; `iss new "a b" --label x` parses the flag after the positional argument (tested with a stub command); CI is green on all three operating systems.

#### T02 Git runner and test harness — M

- **Depends on:** T01.
- **Covers:** GIT-1, GIT-3, CLI-3, VER-3.
- **Files:** `internal/gitx/run.go`, `internal/gitx/run_test.go`, `internal/testgit/testgit.go`.
- **Do:**
  - `gitx.Run(dir string, args ...string) (stdout []byte, err error)`: argument array, no shell, error includes git's stderr. `gitx.Root(dir)` for the repository root.
  - `testgit.New(t)` creates a repository in `t.TempDir()` with `user.name`, `user.email`, `core.autocrlf=false` and `init.defaultBranch=main` set locally. Helpers: `Write`, `Commit(msg)`, `Branch`, `Switch`, `Clone`, and `Merge(branch, mode)` where mode is one of merge commit, fast-forward, rebase, squash.
- **Done when:** a test builds a repository, makes commits and merges a branch in each of the four modes on all three operating systems; `gitx.Root` works from a subdirectory and fails with `not a git repository` outside one.

### M1 Format and creation

#### T03 Parse Issue files — M

- **Depends on:** T01.
- **Covers:** FMT-2 to FMT-11.
- **Files:** `internal/issue/parse.go`, `internal/issue/parse_test.go`, `internal/issue/testdata/parse/*`.
- **Do:**
  - `Parse(name string, data []byte) (*File, error)`. Split frontmatter by lines, tolerate a byte order mark and CRLF. Decode frontmatter into a `yaml.Node` and read every value as scalar text (FMT-7). Record the line span of each top-level key for later edits.
  - Split description and Comments (FMT-10, FMT-11).
  - Keep the original bytes in `File` so edits can patch them.
- **Done when:** golden tests pass for LF, CRLF, a byte order mark, unknown keys, a numeric-looking ID (`2345`), a block-scalar title, Comment text that contains `### ` lines, and a file with no Comments section.

#### T04 Validity rules — S

- **Depends on:** T03.
- **Covers:** VAL-1 to VAL-9.
- **Files:** `internal/issue/validate.go`, `internal/issue/validate_test.go`.
- **Do:** `Validate(files) []Finding` with path, line, kind and message. Duplicate and prefix checks work across the whole set. Merge-conflict markers get the dedicated message.
- **Done when:** one table test per VAL rule, each asserting the exact line number.

#### T05 Edit and render — L

- **Depends on:** T03.
- **Covers:** FMT-12 to FMT-23, NFR-3.
- **Files:** `internal/issue/edit.go`, `internal/issue/render.go`, `internal/issue/slug.go`, tests, `internal/issue/testdata/edit/*`.
- **Do:**
  - `SetKey`, `RemoveKey`, `SetLabels`, `AppendComment` return new bytes. Find a key's span as its column-0 `key:` line plus the following indented lines; use YAML only to read values. This keeps every other byte identical (FMT-22).
  - Keep the trailing comment on a replaced line (FMT-17). Encode values per FMT-21.
  - `RenderNew` produces FMT-16 exactly. `Slug` follows FMT-14.
  - `WriteAtomic(path, data)`: temporary file in the same directory (not ending in `.md`), then rename (FMT-23).
- **Done when:** golden tests show that each edit changes only the intended lines, for LF and CRLF files, with unknown keys, comments and blank lines around the edited key; slug table test covers punctuation, non-ASCII titles and the 50-character cut.

#### T06 Issue IDs — M

- **Depends on:** T01.
- **Covers:** ID-1, ID-4 to ID-7, ID-10, ID-11, PR9.
- **Files:** `internal/issue/id.go`, `internal/issue/id_test.go`.
- **Do:** `ValidID`, `Length(n)`, `Generate(r io.Reader, known, reserved []string) string`, `Resolve(arg string, ids []string) (string, error)`. Use a sorted slice and binary search for the prefix checks, so generation stays fast with 10,000 known IDs.
- **Done when:**
  - `Length` table: 4 up to 810 known IDs, 5 from 811 to 24,300, 6 above.
  - Property test: with 10,000 random known IDs of mixed lengths, 100,000 generated IDs never equal, prefix or get prefixed by a known one.
  - A fixed random source that always hits known IDs forces the length to grow after 20 rejections.
  - Character distribution test: chi-squared over 300,000 draws shows no bias.
  - `Resolve` covers exact match, unique prefix, uppercase input, no match and ambiguous input.

#### T07 Git queries — M

- **Depends on:** T02.
- **Covers:** ID-2, ID-3, ST-1 to ST-4, ST-8, GIT-2, FMT-24 (`default_branch`).
- **Files:** `internal/gitx/refs.go`, `internal/gitx/history.go`, `internal/issue/closing.go`, tests.
- **Do:**
  - `gitx.Refs(root)` returns every ref under `refs/heads` and `refs/remotes` with its symref target (one `for-each-ref`).
  - `gitx.AddedIssueFiles(root)` returns every `.issues/*.md` name ever added on any ref (one `git log --all`).
  - `gitx.ClosingCandidates(root, refs)` returns hash, committer time and message for commits on the default refs that match the `closes:` grep.
  - `gitx.UserName(root)`.
  - Pure functions in `issue`: `DefaultBranch(refs, config)`, `LinkedBranches(id, refs, defaultBranch)`, `ReservedWords(refs)`, `ClosingCommits(candidates, ids)`.
  - Every function returns empty results in a repository with no commits.
- **Done when:** integration tests on real repositories cover `origin/HEAD`, the `main` and `master` fallbacks, a `default_branch` override, prefix directories (`issue/a3f9k-x`), remote branches, a deleted and a renamed Issue file still appearing in history, `Closes:` with several IDs, lowercase `closes:`, non-ID tokens, and an empty repository.

#### T08 `iss init` and the Agent README — S

- **Depends on:** T02.
- **Covers:** INIT-1, INIT-2, AGT-1, CLI-3, FMT-1.
- **Files:** `internal/cli/init.go`, `internal/cli/agentreadme.md`, `internal/cli/init_test.go`.
- **Do:** create `.issues/` and the README; never overwrite an existing README; print the `AGENTS.md` snippet. Write the README to cover the nine points in AGT-1.
- **Done when:** tests cover a fresh repository, a second run (`already initialised`, README unchanged), a run from a subdirectory, and a run outside a repository. A test checks the README is under 150 lines and mentions `Closes:`, `reopened` and the ID alphabet.

#### T09 `iss new` — M

- **Depends on:** T05, T06, T07, T08.
- **Covers:** NEW-1 to NEW-4, ID-2, ID-3, ID-8, CLI-7, CLI-10.
- **Files:** `internal/cli/new.go`, `internal/cli/new_test.go`.
- **Do:** build `K` from the working tree and history, `R` from refs, generate the ID, render, create the file with `O_EXCL`, print `<id> <path>`.
- **Done when:** tests assert exactly one new file and an unchanged `git status` otherwise (NEW-4); flags after the title work; `--body-file -` reads stdin; a title with a line break exits 2; an ID that only exists in history (file deleted) or only on another branch is never reused; a branch named `<candidate>-x` blocks that candidate.

#### T10 `iss list` and `iss show` with stored Status — M

- **Depends on:** T04, T09.
- **Covers:** LIST-1 to LIST-5, SHOW-1, SHOW-2, JSON-1 to JSON-4, ID-10, ID-11, CLI-5, CLI-11.
- **Files:** `internal/cli/list.go`, `internal/cli/show.go`, `internal/cli/output.go`, tests, `internal/cli/testdata/*.golden`.
- **Do:** load all Issues, skip invalid ones with one warning each, filter, sort, print. Effective Status equals stored Status until T12, behind one function `effective(issue)` that T12 replaces.
- **Done when:** golden text and JSON outputs for an empty tracker, several Issues with and without labels and assignee, filters combined, an invalid file present (warning, exit 0), and `show` by exact ID, by prefix, ambiguous and unknown.

#### D1 Dogfood checkpoint — S

- **Depends on:** T10.
- **Do:** build `iss`, run `iss init` in this repository, and create one Issue for each remaining task (T11 to T25) with label `v1` and the task number in the title. Commit them. From here on, use `iss start` for each task and close it with `Closes: <id>`.
- **Done when:** `iss list` in this repository shows the remaining tasks.

### M2 Git-aware status

#### T11 Effective Status rules — S

- **Depends on:** T03.
- **Covers:** ST-5, ST-6 (the decision part).
- **Files:** `internal/issue/status.go`, `internal/issue/status_test.go`.
- **Do:** `Effective(stored, reopened, closing *Commit, branches []string, defaultBranch string) (status, reason string)` as a pure function, plus `NeedsReopenedStamp(effectiveBefore, newStored string) bool` for ST-6.
- **Done when:** a table test has a row for every rule and every stored Status, including `paused` with a branch, `closed` with a branch, a Closing Commit older than `reopened`, one newer than `reopened`, and the reason text for each.

#### T12 Effective Status in `list` and `show` — M

- **Depends on:** T07, T10, T11.
- **Covers:** ST-1 to ST-5, ST-7, ST-8, PR8, PR10, GIT-2.
- **Files:** `internal/cli/load.go` (one place that loads Issues plus git state), `internal/cli/list.go`, `internal/cli/show.go`, tests.
- **Do:** replace `effective(issue)` with the real computation. Run at most three git processes for `list` and `show`. Fill `effective_reason`, `linked_branches` and `closing_commit` in JSON.
- **Done when:** integration tests on real repositories show: a new branch from `iss start`-style naming makes an Issue in-progress; an empty branch never makes it closed; a Closing Commit closes it after each of the four merge modes; a Closing Commit only on an unmerged branch does not; `--status in-progress` filters on Effective Status; a test counts git invocations.

#### T13 `iss start` — S

- **Depends on:** T12.
- **Covers:** START-1 to START-5, FMT-24 (`branch_prefix`), NFR-4 (ref names).
- **Files:** `internal/cli/start.go`, `internal/cli/start_test.go`.
- **Do:** refuse closed Issues; switch to an existing Linked Branch (local first, then remote); otherwise create `<branch_prefix><id>-<slug>` from `HEAD`; print the branch and the `Closes:` line; note when the Issue is paused.
- **Done when:** tests cover a new branch, an existing local branch, a remote-only branch (tracking branch created), `branch_prefix: issue/`, a closed Issue, a paused Issue, and a switch blocked by local changes (exit 1, git's message shown).

### M3 Lifecycle

#### T14 `iss edit` — M

- **Depends on:** T05, T10.
- **Covers:** EDIT-1 to EDIT-3, CLI-9.
- **Files:** `internal/cli/edit.go`, `internal/cli/editor.go`, tests.
- **Do:** flag edits through T05; editor launch per CLI-9; validate after the editor exits.
- **Done when:** flag tests assert byte-stable diffs; `--assignee ""` removes the key; an editor test on Unix uses a shell script as `$VISUAL` that rewrites the file, once validly and once invalidly (exit 1, file kept); the Windows quote-aware split has a unit test.

#### T15 `iss comment` — S

- **Depends on:** T05, T10.
- **Covers:** COM-1, COM-2, CLI-8, FMT-12, FMT-13.
- **Files:** `internal/cli/comment.go`, `internal/cli/comment_test.go`.
- **Done when:** tests cover joined arguments, `--file -`, `--author`, the `git config user.name` fallback, the no-author error, the first Comment on a file without a Comments section, and text containing a heading-like line.

#### T16 `iss status`, `iss close`, `iss reopen` — S

- **Depends on:** T12, T15.
- **Covers:** STAT-1 to STAT-5, ST-6.
- **Files:** `internal/cli/status.go`, `internal/cli/status_test.go`.
- **Done when:** tests cover each Status value, an invalid value (exit 2), `close --reason` adding `Closed: <text>`, `reopen` after a Closing Commit setting `reopened` and making the Effective Status open again, and the no-change message.

#### T17 `iss sync` — S

- **Depends on:** T12.
- **Covers:** SYNC-1, SYNC-2, PR11.
- **Files:** `internal/cli/sync.go`, `internal/cli/sync_test.go`.
- **Done when:** after a Closing Commit merges, `sync` changes only the `status` line of that Issue's file; Issues that are in-progress through a branch are not written; a second run prints `nothing to sync`.

### M4 Safety

#### T18 `iss validate` — S

- **Depends on:** T04, T08.
- **Covers:** VALC-1 to VALC-3, VAL-7.
- **Files:** `internal/cli/validate.go`, `internal/cli/validate_test.go`.
- **Done when:** golden output for a clean tracker, every VAL rule, a file with merge-conflict markers, and an invalid `config.yml`; exit codes 0 and 1; a test asserts no git process runs beyond finding the root.

#### T19 `iss reid` — S

- **Depends on:** T09, T15.
- **Covers:** REID-1 to REID-3, NFR-4 (paths).
- **Files:** `internal/cli/reid.go`, `internal/cli/reid_test.go`.
- **Done when:** after two files share an ID, `reid` on one gives it a new ID, renames it with the same slug, appends the Comment, and `validate` passes; a path outside `.issues/` fails; a Linked Branch with the old ID triggers the note.

#### T20 PRD scenario suite — M

- **Depends on:** T13, T16, T17, T18, T19.
- **Covers:** PRD §11 scenarios, PR1 to PR12 end to end, ID-9, ENV-4, ENV-5.
- **Files:** `internal/cli/scenario_test.go`.
- **Do:** one test per PRD §11 scenario, driving `cli.Run` against real repositories:
  1. Two branches each run `iss new`, then merge: no conflict, both files present.
  2. Two clones with no fetch between them and a fixed random source create the same ID; after merging, `validate` fails with VAL-6; `reid` fixes it.
  3. `new`, `start` (in-progress), Closing Commit merged by merge commit, fast-forward, rebase and squash: closed in each case.
  4. A paused Issue stays paused after `start`.
  5. A reopened Issue stays open although an older Closing Commit exists.
  6. Two branches each comment on the same Issue: the merge conflicts; resolving by keeping both passes `validate`, and `show` lists both Comments.
- **Done when:** all six pass on three operating systems, and a guard in the suite records every git invocation and fails if one is not in the SRD §10 list (no `commit`, `fetch`, `push` or other command outside it).

#### T21 Agent file-only scenario — S

- **Depends on:** T18.
- **Covers:** PRD §4 Agent autonomy, AGT-1.
- **Files:** `internal/cli/agent_scenario_test.go`.
- **Do:** follow only the steps written in `.issues/README.md`, using file reads and writes and no `iss` command except `validate` at the end: create an Issue by hand, add a Comment, close it with `status: closed` in a commit carrying `Closes: <id>`, then reopen it by hand.
- **Done when:** `validate` passes after each step, and `iss list --all --json` agrees with what the files say. Optionally, run a real Agent once against a sample repository with only the README as instructions, and record the result in the pull request.

### M5 Release

#### T22 Performance fixture and budgets — M

- **Depends on:** T12 (and T09 for `new`).
- **Covers:** NFR-1, GIT-2.
- **Files:** `internal/testgit/fixture.go`, `internal/cli/bench_test.go`.
- **Do:**
  - Build the NFR-1 reference fixture with `git fast-import` (one process, seconds), not one `git commit` per commit.
  - Benchmarks for `list`, `show`, `validate` and `new`, plus a test behind an environment flag that fails when a median exceeds its budget. Run that test in CI on `ubuntu-latest` only.
  - Only if a budget is missed: add the cache allowed by NFR-1, starting with the Closing Commit scan keyed by the default refs' tips.
- **Done when:** the budget test passes in CI; results are written in the pull request description.

#### T23 User documentation — S

- **Depends on:** T20, T21.
- **Covers:** CLI-2, NFR-5 (documented format version), ENV-2 (documented minimum git version).
- **Files:** `README.md`, `docs/format.md` (optional, can link to SRD §5), help texts in `internal/cli/`.
- **Do:** README with install, a two-minute quickstart that matches the PRD time-to-first-Issue metric, the command table, the Closing Commit convention, the merge-conflict rule for Comments, and `git fetch --prune` for stale branches. Check every `--help` text has an example.
- **Done when:** a person new to the project follows the quickstart from install to a closed Issue in under two minutes.

#### T24 Release pipeline — S

- **Depends on:** T01, and PRD open questions 1 (repository) and 2 (license).
- **Covers:** ENV-1, PRD §11 release criteria.
- **Files:** `.goreleaser.yaml`, `.github/workflows/release.yml`, `LICENSE`.
- **Do:** GoReleaser builds linux, darwin and windows for amd64 and arm64 with `CGO_ENABLED=0`, sets the version with `-ldflags`, makes `.tar.gz` archives (`.zip` on Windows) and a checksum file. The workflow runs on `v*` tags. A follow-up job runs `iss version` from the built archive on `ubuntu-latest`, `macos-latest` and `windows-latest`.
- **Done when:** a pre-release tag such as `v0.1.0-rc.1` produces a GitHub Release with six archives and checksums, and the smoke job passes.

#### T25 v1 acceptance and tag — S

- **Depends on:** T22, T23, T24.
- **Do:** walk PRD §11 line by line and record evidence (test names, CI links, benchmark numbers) in the release pull request. Run a script that lists every SRD requirement ID and fails if one is not cited in a test (VER-1). Tag `v1.0.0`. Check `go install github.com/anasdeyra/issue-tracker/cmd/iss@v1.0.0`.
- **Done when:** the release is published and every PRD §11 line has evidence.

## 6. Test strategy

| Layer | Where | What | Speed |
|---|---|---|---|
| Unit | `internal/issue` | Parsing, validity, byte-stable edits (golden files), IDs (property and distribution tests), Effective Status table | Milliseconds, no git |
| Integration | `internal/gitx`, `internal/cli` | Each command against real temporary repositories through `cli.Run` | Seconds |
| Scenario | `internal/cli/scenario_test.go`, `agent_scenario_test.go` | PRD §11 end to end | Seconds |
| Performance | `internal/cli/bench_test.go` | NFR-1 budgets on the reference fixture | CI on Linux only |

Practical notes:

- **Determinism.** Inject the clock and the random source through `Env`. Golden files must not contain real times or random IDs.
- **Windows.** GitHub's Windows runners set `core.autocrlf=true`. Test repositories set it to `false` (T02), and a dedicated test covers a CRLF Issue file. Compare paths with `/` (CLI-5).
- **Golden files.** Update them with `go test ./... -update` behind a test flag, and review the diff in the pull request.
- **Coverage of requirements.** The VER-1 script from T25 can run in CI from T20 on, as a warning first and an error at T25.

## 7. Risks during the build

| Risk | Sign | Response |
|---|---|---|
| Byte-stable edits are harder than expected | T05 golden tests keep failing on edge cases | Restrict edits to the line-span approach in T05 and reject, with a clear error, frontmatter shapes it cannot edit safely, such as flow mappings spanning lines. Hand edits stay possible. |
| `git log --grep` behaves differently across git versions or platforms | T07 tests fail on one operating system | Drop `--grep` and filter messages in Go. It costs more output, not more processes. |
| History scans are too slow on the fixture | T22 budget test fails | Add the NFR-1 cache for the Closing Commit scan first, then for known IDs. |
| Squash merges lose the `Closes:` line on some hosts | Scenario 3 passes locally, but real squash merges stay open | Document putting the line in the pull request description or squash message. Revisit a hosted-integration feature after v1. |
| Agents ignore the README | T21's optional real-Agent run fails | Shorten the README and move the workflow steps to the top; make the `init` snippet for `AGENTS.md` more explicit. |

## 8. After v1

Candidates, not commitments. Each needs its own PRD change.

- A `prepare-commit-msg` hook, installed on request, that adds `Closes: <id>` on a Linked Branch.
- Structured close reasons (`resolution`), if people ask to filter by them.
- One file per Comment, if Comment conflicts prove painful (would change ADR 0001).
- Shell completion and coloured output.
- TUI or a static HTML board.
- Import from GitHub Issues.
- A cache for very large repositories, if NFR-1 was met without one.
