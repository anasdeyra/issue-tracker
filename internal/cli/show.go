package cli

import (
	"flag"
	"fmt"
	"strings"
)

func showCommand() command {
	return command{
		name:    "show",
		summary: "show one Issue with its description and Comments",
		usage:   "<id> [flags]",
		example: "iss show a3f9k --json",
		setup: func(fl *flag.FlagSet) func(Env, []string) int {
			var asJSON bool
			fl.BoolVar(&asJSON, "json", false, "print one JSON object")
			return func(env Env, args []string) int {
				if len(args) != 1 {
					return fail(env, 2, "show takes one Issue ID; run \"iss help show\"")
				}
				return runShow(env, args[0], asJSON)
			}
		},
	}
}

// runShow implements SHOW-1 and SHOW-2.
func runShow(env Env, arg string, asJSON bool) int {
	root, err := trackerRoot(env)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	entries, err := loadEntries(root)
	if err != nil {
		return fail(env, 1, "cannot read .issues/: %v", err)
	}
	e, err := resolve(arg, entries)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	if _, err := withGit(env, root, []*entry{e}); err != nil {
		return fail(env, 1, "%v", err)
	}
	f := e.File

	if asJSON {
		out := showJSON{issueJSON: toJSON(e), Description: f.Description, Comments: []commentJSON{}}
		for _, c := range f.Comments {
			out.Comments = append(out.Comments, commentJSON{c.Time, c.Author, c.Text})
		}
		if err := writeJSON(env.Stdout, out); err != nil {
			return fail(env, 1, "cannot write output: %v", err)
		}
		return 0
	}

	w := env.Stdout
	fmt.Fprintf(w, "%s  %s\n", e.ID, e.Title)
	status := "Status: " + e.Effective
	if e.Effective != e.Status {
		status += " (stored: " + e.Status
		if e.Reason != "" {
			status += "; " + e.Reason
		}
		status += ")"
	}
	fmt.Fprintln(w, status)
	if len(e.Labels) > 0 {
		fmt.Fprintf(w, "Labels: %s\n", strings.Join(e.Labels, ", "))
	}
	if e.Assignee != "" {
		fmt.Fprintf(w, "Assignee: %s\n", e.Assignee)
	}
	fmt.Fprintf(w, "Created: %s\n", e.Created)
	if e.Reopened != "" {
		fmt.Fprintf(w, "Reopened: %s\n", e.Reopened)
	}
	if len(e.Branches) > 0 {
		fmt.Fprintf(w, "Branches: %s\n", strings.Join(e.Branches, ", "))
	}
	fmt.Fprintf(w, "File: %s\n\n", e.Path)
	if f.Description != "" {
		fmt.Fprintf(w, "%s\n\n", f.Description)
	}
	fmt.Fprintf(w, "Comments (%d)\n", len(f.Comments))
	for _, c := range f.Comments {
		fmt.Fprintf(w, "%s %s\n", c.Time, c.Author)
		for _, l := range strings.Split(c.Text, "\n") {
			if l == "" {
				fmt.Fprintln(w)
			} else {
				fmt.Fprintf(w, "  %s\n", l)
			}
		}
	}
	return 0
}
