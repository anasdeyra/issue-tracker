<img src="assets/icon.svg" width="64" height="64" alt="">

# issue-tracker

Created in [T3 Code](https://t3.codes).

`iss` is an issue tracker that lives inside your git repository. An Issue is a Markdown file in `.issues/`, committed with the code. There is no server, no account, no database and no network access. People use the `iss` command. AI coding agents can use it too, or read and edit the files directly.

## Install

```sh
go install github.com/anasdeyra/issue-tracker/cmd/iss@latest
```

`iss` is one binary. Its only runtime dependency is git 1.8.4 or later on your `PATH`.

## Quickstart

Run this in any git repository. It takes about two minutes.

```sh
iss init                                   # creates .issues/ and its README
git add .issues && git commit -m "Track issues"

iss new "Login fails with a plus sign" --label bug
# a3f9k .issues/a3f9k-login-fails-with-a-plus-sign.md
iss list
# a3f9k  open  Login fails with a plus sign  [bug]

iss start a3f9k                            # switches to the branch a3f9k-login-fails-with-a-plus-sign
# ...fix the bug, then commit the fix with this line in the message:
git add -A && git commit -m "Fix login with a plus sign" -m "Closes: a3f9k"

git checkout main && git merge --no-ff --no-edit a3f9k-login-fails-with-a-plus-sign
iss list --all
# a3f9k  closed  Login fails with a plus sign  [bug]
```

Your ID will differ from `a3f9k`. Any unambiguous prefix of an ID works on the command line, for example `iss start a3f`.

## Commands

| Command | What it does |
|---|---|
| `iss init` | Create `.issues/` and a README that teaches agents the format. |
| `iss new <title>` | Create an Issue. Flags: `--label`, `--assignee`, `--body`, `--body-file`. |
| `iss list` | List open Issues, newest first. Flags: `--status`, `--label`, `--assignee`, `--all`, `--json`. |
| `iss show <id>` | Show one Issue with its Comments, branches and the reason for its status. `--json` for tools. |
| `iss edit <id>` | Change the title, assignee or labels with flags, or open the file in your editor. |
| `iss comment <id> <text>` | Append a Comment. |
| `iss status <id> <status>` | Set the stored Status: `open`, `in-progress`, `paused` or `closed`. |
| `iss close <id>` | Set `closed`. `--reason <text>` also adds a Comment. |
| `iss reopen <id>` | Set `open`. |
| `iss start <id>` | Create or switch to the Issue's branch and print the `Closes:` line to use. |
| `iss sync` | Write `status: closed` into Issues that a Closing Commit has closed. |
| `iss validate` | Check every Issue file. Exits 1 on errors, so it suits CI and pre-commit hooks. |
| `iss reid <file>` | Give an Issue a new ID after a duplicate. |

Run `iss help <command>` for the flags and an example. `iss` never commits, pushes, fetches or touches the network. The only git command it changes anything with is `git checkout`, run by `iss start`.

## How an Issue closes

The status you see is computed from git every time:

- A commit on the default branch (`main` or `master`, or `default_branch` in `.issues/config.yml`) whose message has a line `Closes: <id>` closes the Issue. This works for merge commits, fast-forwards, rebases and squashes.
- Otherwise an `open` Issue with a branch named `<id>` or `<id>-<slug>` (also under a prefix such as `issue/`) is shown as `in-progress`.
- A `paused` Issue stays paused whatever branches exist. `iss reopen` cancels every older `Closes:` commit.

Merging a branch does not close anything by itself. Put the line in the commit that fixes the problem: `Closes: a3f9k`. Several IDs are allowed: `Closes: a3f9k, b2c3d`. With a squash merge, make sure the line ends up in the squash commit message, because hosts differ in what they keep.

`iss show <id>` explains a status that differs from the stored one, for example `closed by 4e1c2a9 on main`. `iss sync` writes `closed` into the files if you also want the stored value to agree.

## Comments and merge conflicts

Comments are appended at the end of the Issue file. When two branches comment on the same Issue, the merge conflicts at the end of that file. Resolve it by keeping both Comments: delete only the marker lines (`<<<<<<<`, `=======`, `>>>>>>>`). For frontmatter conflicts, pick one value per key. Then run `iss validate`. It flags markers in the frontmatter but not in the Comments section, so also search the file for `<<<<<<<` after you resolve.

## Duplicate IDs

IDs are random, so two clones that have not fetched each other can, rarely, pick the same one. `iss validate` reports it and names the file to change. Run `iss reid .issues/<file>` on that file.

## Stale branches

A remote branch that was deleted upstream but is still in your clone keeps its Issue `in-progress`. Remove such branches with:

```sh
git fetch --prune
```

## Format and compatibility

The file format is described in [SRD section 5](docs/srd.md#5-data-format). This is format version 1. Before any breaking change, a `version` key is added to `.issues/config.yml` and a migration command ships in the same release. The `--json` output of `iss list` and `iss show` only grows: fields are never renamed, removed or retyped within v1.

Agents can work with the files alone. `iss init` writes `.issues/README.md` for them, and prints a snippet to paste into `AGENTS.md` or `CLAUDE.md`.

## License

The license has not been chosen yet. [LICENSE](LICENSE) is a placeholder that must be replaced before the first public release.

## More

- [PRD](docs/prd.md): why and what. [SRD](docs/srd.md): exact behaviour. [Plan](docs/plan-v1.md): build order. [CONTEXT.md](CONTEXT.md): the terms used. [ADRs](docs/adr/): decisions.
- Develop: `gofmt -l .`, `go vet ./...` and `go test -race ./...` must pass. `ISS_PERF=1 go test ./internal/cli -run TestPerf` runs the performance budgets.
