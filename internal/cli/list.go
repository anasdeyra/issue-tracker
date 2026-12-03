package cli

import (
	"flag"
	"fmt"
	"slices"
	"strings"
)

var statuses = []string{"open", "in-progress", "paused", "closed"}

func listCommand() command {
	return command{
		name:    "list",
		summary: "list Issues, newest first",
		example: "iss list --status in-progress --label bug",
		setup: func(fl *flag.FlagSet) func(Env, []string) int {
			var status, labels listFlag
			var assignee string
			var all, asJSON bool
			fl.Var(&status, "status", "only these Effective Statuses (open, in-progress, paused, closed); repeat or separate with commas")
			fl.Var(&labels, "label", "only Issues with every label given; repeat or separate with commas")
			fl.StringVar(&assignee, "assignee", "", "only Issues assigned to this name")
			fl.BoolVar(&all, "all", false, "include closed Issues; removes the status filter")
			fl.BoolVar(&asJSON, "json", false, "print a JSON array")
			return func(env Env, args []string) int {
				if len(args) > 0 {
					return fail(env, 2, "unexpected argument %q; run \"iss help list\"", args[0])
				}
				for _, s := range status {
					if !slices.Contains(statuses, s) {
						return fail(env, 2, "invalid status %q; use one of %s", s, strings.Join(statuses, ", "))
					}
				}
				return runList(env, status, labels, assignee, all, asJSON)
			}
		},
	}
}

// runList implements LIST-1 to LIST-5.
func runList(env Env, status, labels []string, assignee string, all, asJSON bool) int {
	root, err := trackerRoot(env)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	entries, err := loadEntries(root)
	if err != nil {
		return fail(env, 1, "cannot read .issues/: %v", err)
	}
	valid := warnInvalid(env, entries)
	if _, err := withGit(env, root, valid); err != nil {
		return fail(env, 1, "%v", err)
	}
	var shown []*entry
	for _, e := range valid {
		eff := e.Effective
		switch {
		case all:
		case len(status) > 0:
			if !slices.Contains(status, eff) {
				continue
			}
		case eff == "closed":
			continue
		}
		if assignee != "" && e.Assignee != assignee {
			continue
		}
		if !hasAll(e.Labels, labels) {
			continue
		}
		shown = append(shown, e)
	}
	sortNewestFirst(shown)

	if asJSON {
		out := make([]issueJSON, len(shown))
		for i, e := range shown {
			out[i] = toJSON(e)
		}
		if err := writeJSON(env.Stdout, out); err != nil {
			return fail(env, 1, "cannot write output: %v", err)
		}
		return 0
	}
	idW, stW := 0, 0
	for _, e := range shown {
		idW, stW = max(idW, len(e.ID)), max(stW, len(e.Effective))
	}
	for _, e := range shown {
		line := fmt.Sprintf("%-*s  %-*s  %s", idW, e.ID, stW, e.Effective, e.Title)
		if len(e.Labels) > 0 {
			line += "  [" + strings.Join(e.Labels, ",") + "]"
		}
		if e.Assignee != "" {
			line += "  @" + e.Assignee
		}
		fmt.Fprintln(env.Stdout, line)
	}
	return 0
}

// hasAll reports whether have contains every label in want.
func hasAll(have, want []string) bool {
	for _, w := range want {
		if !slices.Contains(have, w) {
			return false
		}
	}
	return true
}
