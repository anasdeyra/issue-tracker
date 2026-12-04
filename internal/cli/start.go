package cli

import (
	"errors"
	"flag"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
)

func startCommand() command {
	return command{
		name:    "start",
		summary: "switch to the branch of an Issue, creating it when needed",
		usage:   "<id>",
		example: "iss start a3f9k",
		setup: func(fl *flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) != 1 {
					return fail(env, 2, "start takes one Issue ID; run \"iss help start\"")
				}
				return runStart(env, args[0])
			}
		},
	}
}

var (
	slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// A prefix must not start with "-" (git would read the name as an option)
	// and may only use characters that need no quoting; git checks the rest.
	prefixRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]*$`)
)

// runStart implements START-1 to START-5.
func runStart(env Env, arg string) int {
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
	g, err := withGit(env, root, []*entry{e})
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	if e.Effective == "closed" {
		return fail(env, 1, "%s is closed; run \"iss reopen %s\" first", e.ID, e.ID)
	}
	if !issue.ValidID(e.ID) { // NFR-4: the ID goes into a ref name
		return fail(env, 1, "%s is not a valid Issue ID; run \"iss validate\"", e.ID)
	}

	var branch string
	var gitArgs []string
	switch {
	case len(e.Branches) > 0 && slices.ContainsFunc(g.refs, func(r issue.Ref) bool { return r.Name == "refs/heads/"+e.Branches[0] }):
		branch = e.Branches[0] // local Linked Branches come first
		gitArgs = []string{branch, "--"}
	case len(e.Branches) > 0:
		// A remote Linked Branch is "<remote>/<name>"; --track makes the
		// local branch "<name>" without guessing between remotes.
		_, branch, _ = strings.Cut(e.Branches[0], "/")
		gitArgs = []string{"--track", e.Branches[0], "--"}
	default:
		prefix := g.cfg.BranchPrefix
		if prefix != "" && !prefixRe.MatchString(prefix) {
			return fail(env, 1, "branch_prefix %q in .issues/config.yml cannot start a branch name; use letters, digits and . _ / - only, not starting with - or .", prefix)
		}
		branch = prefix + e.ID
		if slug := branchSlug(e); slug != "" {
			branch += "-" + slug
		}
		gitArgs = []string{"-b", branch}
	}
	if err := gitx.Checkout(root, gitArgs...); err != nil {
		var ge *gitx.Error
		if errors.As(err, &ge) {
			return fail(env, 1, "git checkout failed: %s", strings.TrimSpace(ge.Stderr))
		}
		return fail(env, 1, "%v", err)
	}

	w := env.Stdout
	fmt.Fprintf(w, "%s\nWhen the fix is ready, add this line to its commit message:\nCloses: %s\n", branch, e.ID)
	if e.Status == "paused" {
		fmt.Fprintf(w, "%s is paused and stays paused until its Status is set to open: iss status %s open\n", e.ID, e.ID)
	}
	return 0
}

// branchSlug returns the slug of the Issue file name (START-3), or "" when
// there is none or it does not fit the slug grammar (NFR-4).
func branchSlug(e *entry) string {
	base := strings.TrimSuffix(path.Base(e.Path), ".md")
	slug, ok := strings.CutPrefix(base, e.ID+"-")
	if !ok || !slugRe.MatchString(slug) {
		return ""
	}
	return slug
}
