package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
)

// trackerRoot returns the repository root once it has a .issues/ directory
// (CLI-3). init does not use it, because it creates the directory.
func trackerRoot(env Env) (string, error) {
	root, err := gitx.Root(env.Dir)
	if errors.Is(err, gitx.ErrNotRepository) {
		return "", errors.New("not a git repository")
	}
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(filepath.Join(root, ".issues")); err != nil || !st.IsDir() {
		return "", errors.New(`no .issues/ directory; run "iss init"`)
	}
	return root, nil
}

// entry is one Issue file as loaded from the working tree.
type entry struct {
	File *issue.File
	Path string // relative to the repository root, "/" separators (CLI-5)
	ID   string // filename ID (FMT-3)
	// Err is the first error finding of an invalid file, "" for a valid one.
	// The fields below are only filled for valid files.
	Err                                        string
	Title, Status, Created, Assignee, Reopened string
	Labels                                     []string
	// Set by gitState.fill: the Effective Status with its reason (ST-5), the
	// Linked Branches in ST-4 order and the Closing Commit that applies.
	Effective, Reason string
	Branches          []string
	Closing           *issue.Commit
}

// loadEntries reads every Issue file in .issues/ (FMT-2) and validates the set
// (VAL-1 to VAL-6). Entries come in filename order.
func loadEntries(root string) ([]*entry, error) {
	des, err := os.ReadDir(filepath.Join(root, ".issues"))
	if err != nil {
		return nil, err
	}
	var files []*issue.File
	for _, de := range des {
		name := de.Name()
		if !de.Type().IsRegular() || !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, ".issues", name))
		if err != nil {
			return nil, err
		}
		f, _ := issue.Parse(".issues/"+name, data) // a parse error is also in f.Err
		files = append(files, f)
	}

	firstErr := map[string]string{}
	for _, fd := range issue.Validate(files) { // sorted by path, then line
		if _, seen := firstErr[fd.Path]; fd.Kind == issue.SevError && !seen {
			firstErr[fd.Path] = fmt.Sprintf("%s:%d: %s", fd.Path, fd.Line, fd.Message)
		}
	}
	entries := make([]*entry, len(files))
	for i, f := range files {
		e := &entry{File: f, Path: f.Name, ID: issue.FilenameID(f.Name), Err: firstErr[f.Name]}
		if e.Err == "" {
			e.Title, _ = f.Get("title")
			e.Status, _ = f.Get("status")
			e.Created, _ = f.Get("created")
			e.Assignee, _ = f.Get("assignee")
			e.Reopened, _ = f.Get("reopened")
			if k := f.Key("labels"); k != nil {
				e.Labels = k.Items
			}
		}
		entries[i] = e
	}
	return entries, nil
}

// gitState is what the git-aware rules need, read once per command: the
// configuration, the refs and the latest Closing Commit of each Issue.
type gitState struct {
	cfg           issue.Config
	refs          []issue.Ref
	defaultBranch string
	closing       map[string]issue.Commit
}

// loadGitState reads config.yml, then asks git for the refs and for the
// Closing Commits of ids: two git processes, however many Issues there are
// (GIT-2). An unusable config.yml is reported and replaced by defaults.
func loadGitState(env Env, root string, ids []string) (*gitState, error) {
	g := &gitState{}
	cfgPath := ".issues/config.yml"
	data, err := os.ReadFile(filepath.Join(root, cfgPath))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("cannot read %s: %w", cfgPath, err)
	}
	if err == nil {
		if fs := issue.ValidateConfig(cfgPath, data); len(fs) > 0 {
			fmt.Fprintf(env.Stderr, "iss: warning: ignoring %s:%d: %s; run \"iss validate\"\n", cfgPath, fs[0].Line, fs[0].Message)
		} else {
			g.cfg = issue.ParseConfig(data)
		}
	}
	refs, err := gitx.Refs(root)
	if err != nil {
		return nil, err
	}
	g.refs = make([]issue.Ref, len(refs))
	for i, r := range refs {
		g.refs[i] = issue.Ref(r)
	}
	g.defaultBranch = issue.DefaultBranch(g.refs, g.cfg.DefaultBranch)
	cands, err := gitx.ClosingCandidates(root, issue.DefaultRefs(g.refs, g.defaultBranch))
	if err != nil {
		return nil, err
	}
	ic := make([]issue.Commit, len(cands))
	for i, c := range cands {
		ic[i] = issue.Commit(c)
	}
	g.closing = issue.ClosingCommits(ic, ids)
	return g, nil
}

// fill sets the Effective Status, Linked Branches and Closing Commit of every
// valid entry (ST-5, ST-7). Every command reads Effective Status from there.
func (g *gitState) fill(entries []*entry) {
	for _, e := range entries {
		e.Branches = issue.LinkedBranches(e.ID, g.refs, g.defaultBranch)
		e.Closing = nil
		if c, ok := g.closing[e.ID]; ok && issue.ClosingApplies(&c, e.Reopened) {
			e.Closing = &c
		}
		e.Effective, e.Reason = issue.Effective(e.Status, e.Reopened, e.Closing, e.Branches, g.defaultBranch)
	}
}

// withGit loads the git state for entries and fills them, so list, show and
// start share one code path.
func withGit(env Env, root string, entries []*entry) (*gitState, error) {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}
	g, err := loadGitState(env, root, ids)
	if err != nil {
		return nil, err
	}
	g.fill(entries)
	return g, nil
}

// warnInvalid prints one warning per invalid file and returns the valid
// entries (CLI-11).
func warnInvalid(env Env, entries []*entry) []*entry {
	var valid []*entry
	for _, e := range entries {
		if e.Err != "" {
			fmt.Fprintf(env.Stderr, "iss: warning: skipping %s; run \"iss validate\"\n", e.Err)
			continue
		}
		valid = append(valid, e)
	}
	return valid
}

// resolve picks the one Issue an <id> argument names (ID-10, ID-11). It looks
// at every file, so an invalid file that matches fails instead of being
// skipped.
func resolve(arg string, entries []*entry) (*entry, error) {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}
	id, err := issue.Resolve(arg, issue.SortIDs(ids))
	var amb *issue.AmbiguousError
	if errors.As(err, &amb) {
		var b strings.Builder
		fmt.Fprintf(&b, "%q is ambiguous:", amb.Arg)
		for _, m := range amb.Matches[:min(len(amb.Matches), 10)] {
			title, _ := byID(entries, m).File.Get("title")
			fmt.Fprintf(&b, "\n  %s  %s", m, title)
		}
		return nil, errors.New(b.String())
	}
	if err != nil {
		return nil, err
	}
	e := byID(entries, id)
	for _, x := range entries { // duplicate IDs are invalid files (VAL-6)
		if x.ID == id && x.Err != "" {
			e = x
		}
	}
	if e.Err != "" {
		return nil, fmt.Errorf("cannot use an invalid Issue file: %s; run \"iss validate\"", e.Err)
	}
	return e, nil
}

func byID(entries []*entry, id string) *entry {
	for _, e := range entries {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// knownIDs returns the Known IDs K (ID-2) as issue.Generate wants them: the
// filename IDs and id values of the working tree plus the filename IDs of
// every Issue file ever added in history.
func knownIDs(entries []*entry, history []string) []string {
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.ID)
		if id, ok := e.File.Get("id"); ok {
			ids = append(ids, id)
		}
	}
	for _, name := range history {
		ids = append(ids, issue.FilenameID(name))
	}
	return issue.SortIDs(ids)
}

// sortNewestFirst orders entries by created, newest first, then ID (LIST-3).
// The fixed timestamp format makes string order time order.
func sortNewestFirst(entries []*entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Created != b.Created {
			return a.Created > b.Created
		}
		return a.ID < b.ID
	})
}

// loadOne resolves the one Issue an <id> argument names, for the commands that
// edit it (CLI-11: an invalid target fails).
func loadOne(env Env, arg string) (root string, e *entry, err error) {
	if root, err = trackerRoot(env); err != nil {
		return "", nil, err
	}
	entries, err := loadEntries(root)
	if err != nil {
		return "", nil, fmt.Errorf("cannot read .issues/: %w", err)
	}
	e, err = resolve(arg, entries)
	return root, e, err
}

// writeIssue replaces the Issue file of e with data (FMT-23).
func writeIssue(root string, e *entry, data []byte) error {
	if err := issue.WriteAtomic(filepath.Join(root, e.Path), data); err != nil {
		return fmt.Errorf("cannot write %s: %w", e.Path, err)
	}
	return nil
}

// reparse reads the edited bytes back, so the next edit patches them.
func reparse(f *issue.File, data []byte) (*issue.File, error) {
	nf, _ := issue.Parse(f.Name, data)
	return nf, nf.Err
}

// timeLayout is the timestamp form of FMT-8, for `reopened` (CLI-7).
const timeLayout = "2006-01-02T15:04:05Z"
