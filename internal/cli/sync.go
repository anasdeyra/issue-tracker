package cli

import (
	"flag"
	"fmt"

	"github.com/anasdeyra/issue-tracker/internal/issue"
)

func syncCommand() command {
	return command{
		name:    "sync",
		summary: "write status: closed into Issues that a Closing Commit closed",
		example: "iss sync",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) > 0 {
					return fail(env, 2, "sync takes no arguments; run \"iss help sync\"")
				}
				return runSync(env)
			}
		},
	}
}

// runSync implements SYNC-1 and SYNC-2. Only the status line changes, and only
// for Issues whose Effective Status is closed while the stored one is not;
// in-progress through a branch is never written (ST-7).
func runSync(env Env) int {
	root, err := trackerRoot(env)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	all, err := loadEntries(root)
	if err != nil {
		return fail(env, 1, "cannot read .issues/: %v", err)
	}
	entries := warnInvalid(env, all)
	if _, err := withGit(env, root, entries); err != nil {
		return fail(env, 1, "%v", err)
	}
	changed := 0
	for _, e := range entries {
		if e.Effective != "closed" || e.Status == "closed" {
			continue
		}
		data, err := issue.SetKey(e.File, "status", "closed")
		if err == nil {
			err = writeIssue(root, e, data)
		}
		if err != nil {
			return fail(env, 1, "%v", err)
		}
		fmt.Fprintln(env.Stdout, e.Path)
		changed++
	}
	if changed == 0 {
		fmt.Fprintln(env.Stdout, "nothing to sync")
	}
	return 0
}
