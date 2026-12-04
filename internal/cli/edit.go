package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/anasdeyra/issue-tracker/internal/issue"
)

func editCommand() command {
	return command{
		name:    "edit",
		summary: "change an Issue with flags, or in your editor when there are none",
		usage:   "<id> [flags]",
		example: `iss edit a3f9k --title "Login fails with a plus sign" --add-label auth`,
		setup: func(fl *flag.FlagSet) func(Env, []string) int {
			var title, assignee string
			var add, remove listFlag
			fl.StringVar(&title, "title", "", "new title; the file name does not change")
			fl.StringVar(&assignee, "assignee", "", "new assignee; an empty value removes it")
			fl.Var(&add, "add-label", "label to add; repeat or separate with commas")
			fl.Var(&remove, "remove-label", "label to remove; repeat or separate with commas")
			return func(env Env, args []string) int {
				if len(args) != 1 {
					return fail(env, 2, "edit takes one Issue ID; run \"iss help edit\"")
				}
				given := map[string]bool{}
				fl.Visit(func(f *flag.Flag) { given[f.Name] = true })
				if len(given) == 0 {
					return runEditorEdit(env, args[0])
				}
				switch {
				case given["title"] && strings.TrimSpace(title) == "":
					return fail(env, 2, "title is empty; run \"iss help edit\"")
				case strings.ContainsAny(title, "\r\n"):
					return fail(env, 2, "title must be a single line; run \"iss help edit\"")
				case strings.ContainsAny(assignee, "\r\n"):
					return fail(env, 2, "assignee must be a single line; run \"iss help edit\"")
				}
				for _, l := range append(slices.Clone(add), remove...) {
					if strings.ContainsAny(l, " \t\r\n") {
						return fail(env, 2, "label %q must not contain whitespace; run \"iss help edit\"", l)
					}
				}
				return runFlagEdit(env, args[0], func(f *issue.File, cur []string) (*issue.File, error) {
					return applyEdits(f, cur, given, title, assignee, add, remove)
				})
			}
		},
	}
}

// applyEdits patches f with the given flags, one key at a time (EDIT-1). Each
// step goes through the byte-stable edits of §5.6 (FMT-22).
func applyEdits(f *issue.File, labels []string, given map[string]bool, title, assignee string, add, remove []string) (*issue.File, error) {
	step := func(data []byte, err error) error {
		if err == nil {
			f, err = reparse(f, data)
		}
		return err
	}
	if given["title"] {
		if err := step(issue.SetKey(f, "title", title)); err != nil {
			return nil, err
		}
	}
	if given["assignee"] {
		var err error
		if assignee == "" {
			err = step(issue.RemoveKey(f, "assignee"))
		} else {
			err = step(issue.SetKey(f, "assignee", assignee))
		}
		if err != nil {
			return nil, err
		}
	}
	if len(add)+len(remove) > 0 {
		next := slices.Clone(labels)
		for _, l := range add {
			if !slices.Contains(next, l) {
				next = append(next, l)
			}
		}
		next = slices.DeleteFunc(next, func(l string) bool { return slices.Contains(remove, l) })
		if !slices.Equal(next, labels) {
			if err := step(issue.SetLabels(f, next)); err != nil {
				return nil, err
			}
		}
	}
	return f, nil
}

// runFlagEdit applies edit to the Issue and prints its path (EDIT-1).
func runFlagEdit(env Env, arg string, edit func(*issue.File, []string) (*issue.File, error)) int {
	root, e, err := loadOne(env, arg)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	nf, err := edit(e.File, e.Labels)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	if string(nf.Raw) != string(e.File.Raw) {
		if err := writeIssue(root, e, nf.Raw); err != nil {
			return fail(env, 1, "%v", err)
		}
	}
	fmt.Fprintln(env.Stdout, e.Path)
	return 0
}

// runEditorEdit implements EDIT-2: open the file in the editor, then validate
// it. The editor is the one thing besides `git checkout` that changes state
// outside iss's own writes: it is the user's choice, not a git command.
func runEditorEdit(env Env, arg string) int {
	root, e, err := loadOne(env, arg)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	if err := runEditor(env, filepath.Join(root, e.Path)); err != nil {
		return fail(env, 1, "the editor failed: %v; the file is as the editor left it", err)
	}
	entries, err := loadEntries(root)
	if err != nil {
		return fail(env, 1, "cannot read .issues/: %v", err)
	}
	var files []*issue.File
	found := false
	for _, x := range entries {
		files = append(files, x.File)
		found = found || x.Path == e.Path
	}
	if !found {
		return fail(env, 1, "%s is gone after editing; restore it and run \"iss validate\"", e.Path)
	}
	bad := false
	for _, fd := range issue.Validate(files) {
		if fd.Path == e.Path && fd.Kind == issue.SevError {
			fmt.Fprintf(env.Stderr, "iss: %s:%d: error: %s\n", fd.Path, fd.Line, fd.Message)
			bad = true
		}
	}
	if bad {
		return fail(env, 1, "%s is invalid and stays as you left it; fix it and run \"iss validate\"", e.Path)
	}
	fmt.Fprintln(env.Stdout, e.Path)
	return 0
}
