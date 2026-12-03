package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
)

func reidCommand() command {
	return command{
		name:    "reid",
		summary: "give an Issue file a new ID, for example after two files got the same one",
		usage:   "<file>",
		example: "iss reid .issues/a3f9k-login-fails.md",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) != 1 {
					return fail(env, 2, "reid takes one Issue file; run \"iss help reid\"")
				}
				return runReid(env, args[0])
			}
		},
	}
}

// issueEntry finds the Issue file at arg, a path relative to the current
// directory or absolute (REID-1). Anything but a file directly inside
// .issues/ is an error.
func issueEntry(env Env, root, arg string, entries []*entry) (*entry, error) {
	if !filepath.IsAbs(arg) {
		arg = filepath.Join(env.Dir, arg)
	}
	// Symlinks are resolved so the comparison holds on systems where the
	// temporary or home directory is itself a link.
	dir, err := filepath.EvalSymlinks(filepath.Dir(arg))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", arg, err)
	}
	tracker, err := filepath.EvalSymlinks(filepath.Join(root, ".issues"))
	if err != nil {
		return nil, err
	}
	base := filepath.Base(arg)
	for _, e := range entries {
		if dir == tracker && ".issues/"+base == e.Path {
			return e, nil
		}
	}
	return nil, fmt.Errorf("%s is not an Issue file in .issues/; pass a path like .issues/a3f9k-login-fails.md", arg)
}

// runReid implements REID-1 to REID-3. The new file is written whole before the
// old one is removed, so a failure never loses the Issue (NFR-3).
func runReid(env Env, arg string) int {
	root, err := trackerRoot(env)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	entries, err := loadEntries(root)
	if err != nil {
		return fail(env, 1, "cannot read .issues/: %v", err)
	}
	e, err := issueEntry(env, root, arg, entries)
	if err != nil {
		return fail(env, 1, "%v", err)
	}

	// NFR-4: the old ID and slug go into a path, so check them first. e.ID is
	// the filename ID; it must also be the id value (FMT-3).
	old := e.ID
	if id, _ := e.File.Get("id"); id != old || !issue.ValidID(old) {
		return fail(env, 1, "%s does not have a valid id that matches its file name; fix it by hand first", e.Path)
	}
	slug := strings.TrimPrefix(strings.TrimSuffix(filepath.Base(e.Path), ".md"), old)
	if slug != "" {
		if slug = strings.TrimPrefix(slug, "-"); !slugRe.MatchString(slug) {
			return fail(env, 1, "%s: the slug in the file name must be lowercase letters, digits and single hyphens; rename the file by hand first", e.Path)
		}
	}

	author, err := commentAuthor(root, "")
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	history, err := gitx.AddedIssueFiles(root)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	g, err := loadGitState(env, root, nil)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	// The old ID is in the working tree, so it is in K and cannot be drawn again.
	id := issue.Generate(env.Rand, knownIDs(entries, history), issue.ReservedWords(g.refs))

	f := e.File
	step := func(data []byte, err error) error {
		if err == nil {
			f, err = reparse(f, data)
		}
		return err
	}
	if err := step(issue.SetKey(f, "id", id)); err != nil {
		return fail(env, 1, "%v", err)
	}
	if err := step(issue.AppendComment(f, now(env), author, fmt.Sprintf("Issue ID changed from %s to %s.", old, id))); err != nil {
		return fail(env, 1, "%v", err)
	}

	name := id + ".md"
	if slug != "" {
		name = id + "-" + slug + ".md"
	}
	if err := issue.WriteAtomic(filepath.Join(root, ".issues", name), f.Raw); err != nil {
		return fail(env, 1, "cannot write .issues/%s: %v", name, err)
	}
	if err := os.Remove(filepath.Join(root, e.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(env, 1, "wrote .issues/%s but could not remove %s: %v; remove the old file by hand", name, e.Path, err)
	}

	fmt.Fprintf(env.Stdout, "%s -> %s .issues/%s\n", old, id, name)
	if b := issue.LinkedBranches(old, g.refs, g.defaultBranch); len(b) > 0 {
		fmt.Fprintf(env.Stdout, "Linked Branches with the old ID were not renamed: %s\n", strings.Join(b, ", "))
	}
	return 0
}
