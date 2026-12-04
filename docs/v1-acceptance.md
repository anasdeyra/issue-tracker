# v1 acceptance

Status: acceptance walk done locally. **v1.0.0 is not tagged and nothing is published.** This repository has no remote and no GitHub access, so the items under "Not verified" below are still open.

Date: 2026-12-03. Walks [PRD §11](prd.md#11-release-criteria-for-v1) line by line. Plan task: [T25](plan-v1.md).

Local environment for every number below: Linux amd64, Intel Core i3-1315U (8 threads), Go 1.27.4, git 2.43.0.

## Not verified

| Item | Why | What closes it |
|---|---|---|
| CI on Linux, macOS and Windows | No remote, so the workflows have never run. | Push, then check the three `test` jobs and the `performance budgets` step. |
| Tests on macOS and Windows | Same. Only Linux amd64 was run. | Same. |
| arm64 execution | The six targets compile, but no arm64 binary was run. | The release smoke job (macOS runner is arm64). |
| NFR-1 on `ubuntu-latest` | Budgets were only measured locally. | The `performance budgets` CI step. |
| GitHub Release with six archives and checksums | The pipeline has never run. `goreleaser` is not installed here, so `goreleaser check` was not run. | Push tag `v0.1.0-rc.1` and check the release and the `smoke` job. |
| `go install github.com/anasdeyra/issue-tracker/cmd/iss@v1.0.0` | The module path is assumed (PRD open question 1) and the repository does not exist. | Run it after the tag exists. |
| License | Not chosen (PRD open question 2). `LICENSE` is a placeholder. | Pick a license and replace the file. |
| Tag `v1.0.0` | Depends on all of the above. | Tag after the release candidate is clean. |
| git older than 2.43 | ENV-2 says 1.8.4 or later. The full suite passed locally on git built from source at 1.8.4.5, 2.0.0, 2.5.0, 2.10.0, 2.17.0, 2.25.0 and 2.43.0, and failed on 1.8.3.1. No CI job runs an old git. | Optional CI job with git 1.8.4. |
| A real Agent run | The optional T21 run was not done. The scenario test follows the README steps by script. | Run an Agent on a sample repository with only `.issues/README.md`. |

## Criterion 1: every command works on all platforms

> Every command in §7 works on Linux, macOS and Windows, for amd64 and arm64.

- Linux amd64: `go test -race ./...` passes (360 tests in 6 packages). Each command has tests in `internal/cli` that run against real git repositories (VER-3).
- Build for all six targets: `CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=0.1.0-rc.1" ./cmd/iss` succeeded for linux, darwin and windows on amd64 and arm64. The linux/amd64 binary prints `iss 0.1.0-rc.1` from `iss version`.
- Windows and macOS: not run. Tests that need a Unix shell skip on Windows (`countGit`); the Windows editor split has a unit test (`TestSplitEditorWindows`).
- Status: **partly verified (Linux only).**

## Criterion 2: every SRD requirement has a passing test

> Every requirement in the SRD has at least one automated test, and the test suite passes on all three operating systems.

- VER-1 check: `go run ./scripts/ver1` lists every requirement ID in `docs/srd.md` (121) and fails when one has no `// covers:` citation in a `*_test.go` file, or when a test cites an ID the SRD does not define. Result: `VER-1: all 121 requirement IDs are cited by a test`, exit 0. CI runs it on `ubuntu-latest`. The script has its own tests (`TestRequirementIDs`, `TestCitedIDs`).
- At the first run, 8 IDs were uncited. Two were already tested and got a correct citation: `FMT-3` (`TestValidateFilenameID`) and `FMT-15` (`TestEditFlagsByteStable` for titles, `TestReidFixesDuplicate` for the rename). Six got a new test:

| ID | New test | What it checks |
|---|---|---|
| ENV-3 | `TestBuildDependencies` (`cmd/iss`) | `go list -deps` shows only the standard library, this module and `go.yaml.in/yaml/v3`. |
| JSON-3 | `TestJSONFieldsOnlyGrow` (`internal/cli`) | Every v1 JSON field exists with its type, in the set and null forms, for `list` and `show`; extra fields are tolerated. |
| NFR-2, VER-4 | `TestCIRunsOnThreeOperatingSystems` (`cmd/iss`) | The CI workflow runs on three operating systems with the format, vet and race steps on Linux and plain `go test` elsewhere. This checks the configuration, not the result of a run. |
| ST-7 | `TestEffectiveStatusIsNeverWrittenExceptBySync` | list, show, validate, edit and comment never write an Effective Status into a file; `sync` writes `closed` and never `in-progress`. |
| VER-2 | `TestRunUsesOnlyInjectedEnvironment` | Parallel in-process runs use only the injected directory, stdin, clock and random source. |

- A citation shows that a test names the requirement, not that the test is complete. NFR-2 and VER-4 can only be proven by CI runs.
- Status: **VER-1 verified locally. Passing on macOS and Windows not verified.**

## Criterion 3: scripted scenarios

All in `internal/cli`, driving `cli.Run` against real git repositories, with a guard that fails if `iss` runs a git command outside SRD §10 (`TestGitGuardRejectsForbiddenCommands`, `TestScenarioIssNeverCommitsOrTouchesIndexOrConfig`).

| Scenario | Test |
|---|---|
| Two branches each create an Issue, then merge: no conflict | `TestScenarioTwoBranchesCreateIssues` |
| Two unfetched clones create the same ID: `validate` reports it, `reid` fixes it | `TestScenarioSameIDInTwoClones` |
| `new`, then `start` shows in-progress, then a Closing Commit merged by merge commit, fast-forward, rebase and squash each shows closed | `TestScenarioStartThenClosingCommitInEveryMergeMode` |
| A `paused` Issue stays paused after `start` | `TestScenarioPausedStaysPausedAfterStart` |
| A reopened Issue stays open although an older Closing Commit exists | `TestScenarioReopenedStaysOpen` |
| An Agent finds an open Issue, adds a Comment and closes it with file edits alone, and `validate` passes | `TestAgentFileOnlyLifecycle` |
| (extra) Two branches comment on the same Issue: the merge conflicts, keeping both passes `validate` | `TestScenarioCommentsOnTwoBranchesConflict` |

- The Agent scenario is a script that follows the steps in `.issues/README.md`; no real Agent ran.
- Status: **verified on Linux.**

## Criterion 4: performance budgets

> Performance budgets in the SRD are met on the reference fixture.

The fixture is built by `testgit.NFR1Fixture` with one `git fast-import` process, in about 2 seconds: 1,000 Issues in the working tree; 10,000 commits on `main`, 500 of them Closing Commits; 100 local and 100 remote-tracking branches, 50 of them Linked Branches; 2,000 Issue files added over history. `TestNFR1Fixture` checks each of these counts.

`TestPerfBudgets` (set `ISS_PERF=1`) builds the real binary, runs each command 12 times, drops the first run and compares the median wall time with the budget. Two runs, local machine:

| Command | Budget | Median, run 1 | Median, run 2 |
|---|---|---|---|
| `iss list` | 200 ms | 96 ms | 98 ms |
| `iss show` | 200 ms | 72 ms | 72 ms |
| `iss validate` | 500 ms | 39 ms | 39 ms |
| `iss new` | 1 s | 457 ms | 455 ms |

`go test -bench NFR1 ./internal/cli` (in process, 20 iterations): list 89 ms, show 69 ms, validate 37 ms, new 458 ms per operation.

- `TestPerfGitProcesses` checks GIT-2 at fixture scale: `list` and `show` run at most 5 git processes, `new` at most 4.
- All budgets are met, so no `.git/iss/` cache was added.
- `new` has the thinnest margin (about 2.2 times). Almost all of its time is the one `git log --all --diff-filter=A` scan for Known IDs (about 0.4 s on this fixture). A slower `ubuntu-latest` runner could get close to 1 s. If the CI step fails, the cache for that scan is the first thing to add (plan §7).
- Status: **met locally. Not measured on `ubuntu-latest`.**

## Criterion 5: binaries and `go install`

> Binaries for all six platform targets are attached to a tagged GitHub Release, and `go install` works.

- Written: `.goreleaser.yaml` (six targets, `CGO_ENABLED=0`, version through `-ldflags -X main.version`, `.tar.gz` archives and `.zip` for Windows, `checksums.txt`), `.github/workflows/release.yml` (runs on `v*` tags, then a smoke job runs `iss version` from the built archive on Linux, macOS and Windows), and `LICENSE`.
- Checked here: both YAML files parse (Python `yaml`), `TestReleaseConfig` pins the targets, `CGO_ENABLED=0`, the ldflags, the Windows zip override and the tag trigger, and the six cross-builds above succeed. GoReleaser itself was not run.
- Not done: tag, release, archives, checksums, smoke job, `go install`.
- Status: **not verified.**

## Result

PRD §11 is not yet fully met: criteria 1, 2 and 4 hold on the local Linux machine, criterion 3 holds on Linux, and criterion 5 is untested. The open steps are in the table at the top. Tag `v1.0.0` only after they are closed, and after a license is chosen.

## Notes for the SRD

- VAL-2 covers frontmatter only. Merge-conflict markers left in a Comments section are not reported by `iss validate`. The README tells people to search for `<<<<<<<` after resolving. The SRD was not changed.
- NFR-1 does not say which Issues the 500 Closing Commits close, or how the branches are spread. The fixture closes Issues 0 to 499, links Issues 500 to 549 through branches, and places every branch on a commit of `main`.
