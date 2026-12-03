# Effective Status is computed from git, and only a Closing Commit closes an Issue

The CLI shows an Effective Status computed from git at read time. It never writes a status change into an Issue file implicitly. An existing Linked Branch makes an open Issue in-progress. Only a Closing Commit, a commit on the Default Branch whose message has a line `Closes: <id>`, makes an Issue closed. Merging a Linked Branch closes nothing by itself.

We rejected detecting merged Linked Branches through ancestry and `git cherry`. A branch with no commits of its own has the same shape as a branch that was merged by fast-forward, so `iss start` would close the Issue the moment work began. Squash merges are invisible to both checks. A line in a commit message survives merge commits, fast-forwards and rebases, and survives a squash whenever the line is in the squash message. Finding these lines costs one `git log` over the Default Branch and needs no hook, server or CI job.

We also rejected writing `in-progress` into the file at `iss start`. That change stays invisible on every other branch until it merges, which defeats the point of showing work in progress.

Consequences:

- A merge without a Closing Commit leaves the Issue open. The line has to be taught: `iss start` prints it, and `.issues/README.md` states it for Agents.
- `iss reopen` records a `reopened` time. Closing Commits older than that time are ignored, so an old fix cannot keep a reopened Issue closed.
- The stored Status in a file can lag behind the Effective Status. Agents are told to close an Issue in the same commit as its fix, and `iss sync` writes `closed` back into files on demand.
