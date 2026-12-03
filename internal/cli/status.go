package cli

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/anasdeyra/issue-tracker/internal/issue"
)

func statusCommand() command {
	return command{
		name:    "status",
		summary: "set the stored Status of an Issue",
		usage:   "<id> <open|in-progress|paused|closed>",
		example: "iss status a3f9k paused",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) != 2 {
					return fail(env, 2, "status takes an Issue ID and a Status; run \"iss help status\"")
				}
				if !slices.Contains(statuses, args[1]) {
					return fail(env, 2, "unknown Status %q; use %s; run \"iss help status\"", args[1], strings.Join(statuses, ", "))
				}
				return runStatus(env, args[0], args[1], "", "")
			}
		},
	}
}

func closeCommand() command {
	return command{
		name:    "close",
		summary: "set an Issue to closed",
		usage:   "<id> [flags]",
		example: `iss close a3f9k --reason "Fixed in v1.2"`,
		setup: func(fl *flag.FlagSet) func(Env, []string) int {
			var reason, author string
			fl.StringVar(&reason, "reason", "", "also append the Comment \"Closed: <text>\"")
			fl.StringVar(&author, "author", "", "author of that Comment; default is git config user.name")
			return func(env Env, args []string) int {
				if len(args) != 1 {
					return fail(env, 2, "close takes one Issue ID; run \"iss help close\"")
				}
				return runStatus(env, args[0], "closed", strings.TrimSpace(reason), author)
			}
		},
	}
}

func reopenCommand() command {
	return command{
		name:    "reopen",
		summary: "set an Issue to open",
		usage:   "<id>",
		example: "iss reopen a3f9k",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) != 1 {
					return fail(env, 2, "reopen takes one Issue ID; run \"iss help reopen\"")
				}
				return runStatus(env, args[0], "open", "", "")
			}
		},
	}
}

// runStatus implements STAT-1 to STAT-5. reason and author are the `close --reason` Comment text and its author.
func runStatus(env Env, arg, status, reason, author string) int {
	root, e, err := loadOne(env, arg)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	if _, err := withGit(env, root, []*entry{e}); err != nil { // ST-6 needs the Effective Status
		return fail(env, 1, "%v", err)
	}
	t := now(env)
	f := e.File
	step := func(data []byte, err error) error {
		if err == nil {
			f, err = reparse(f, data)
		}
		return err
	}
	if err := step(issue.SetKey(f, "status", status)); err != nil {
		return fail(env, 1, "%v", err)
	}
	if issue.NeedsReopenedStamp(e.Effective, status) {
		if err := step(issue.SetKey(f, "reopened", t.Format(timeLayout))); err != nil {
			return fail(env, 1, "%v", err)
		}
	}
	// shortcut: close --reason on an Issue that is already closed writes
	// nothing, not even the Comment (STAT-5 read literally); upgrade if people
	// expect the reason to land.
	if string(f.Raw) == string(e.File.Raw) {
		fmt.Fprintf(env.Stdout, "%s is already %s\n", e.ID, status)
		return 0
	}
	if reason != "" {
		author, err := commentAuthor(root, author)
		if err != nil {
			return fail(env, 1, "%v", err)
		}
		if err := step(issue.AppendComment(f, t, author, "Closed: "+reason)); err != nil {
			return fail(env, 1, "%v", err)
		}
	}
	if err := writeIssue(root, e, f.Raw); err != nil {
		return fail(env, 1, "%v", err)
	}
	fmt.Fprintf(env.Stdout, "%s is now %s\n", e.ID, status)
	return 0
}
