package gitx_test

import (
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// issueRefs converts git's refs for the pure rules in package issue.
func issueRefs(t *testing.T, root string) []issue.Ref {
	t.Helper()
	refs, err := gitx.Refs(root)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]issue.Ref, len(refs))
	for i, r := range refs {
		out[i] = issue.Ref(r)
	}
	return out
}

func TestEmptyRepository(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	// covers: ST-8, GIT-3
	refs, err := gitx.Refs(r.Dir)
	if err != nil || len(refs) != 0 {
		t.Errorf("Refs = %v, %v", refs, err)
	}
	files, err := gitx.AddedIssueFiles(r.Dir)
	if err != nil || len(files) != 0 {
		t.Errorf("AddedIssueFiles = %v, %v", files, err)
	}
	cands, err := gitx.ClosingCandidates(r.Dir, nil)
	if err != nil || len(cands) != 0 {
		t.Errorf("ClosingCandidates = %v, %v", cands, err)
	}
	d := issue.DefaultBranch(issueRefs(t, r.Dir), "")
	if d != "" || len(issue.LinkedBranches("a3f9k", issueRefs(t, r.Dir), d)) != 0 || len(issue.ReservedWords(issueRefs(t, r.Dir))) != 0 {
		t.Errorf("an empty repository has no Default Branch, Linked Branches or reserved words")
	}
}

func TestRefs(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	r.Commit("first")
	r.Branch("a3f9k-fix")
	r.Branch("issue/b2c3d-x")
	clone := r.Clone()

	// covers: ST-1, ST-4, ID-3, FMT-24
	got := issueRefs(t, clone.Dir)
	want := []issue.Ref{
		{Name: "refs/heads/main"},
		{Name: "refs/remotes/origin/HEAD", Symref: "refs/remotes/origin/main"},
		{Name: "refs/remotes/origin/a3f9k-fix"},
		{Name: "refs/remotes/origin/issue/b2c3d-x"},
		{Name: "refs/remotes/origin/main"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if d := issue.DefaultBranch(got, ""); d != "main" {
		t.Errorf("origin/HEAD: default branch %q", d)
	}
	if d := issue.DefaultBranch(got, "develop"); d != "develop" {
		t.Errorf("default_branch override: %q", d)
	}
	if b := issue.LinkedBranches("b2c3d", got, "main"); !reflect.DeepEqual(b, []string{"origin/issue/b2c3d-x"}) {
		t.Errorf("remote branch with a prefix directory: %v", b)
	}
	if w := issue.ReservedWords(got); !reflect.DeepEqual(w, []string{"a3f9k", "b2c3d"}) {
		t.Errorf("reserved words: %v", w)
	}

	// Local branches with prefix directories.
	got = issueRefs(t, r.Dir)
	if b := issue.LinkedBranches("b2c3d", got, "main"); !reflect.DeepEqual(b, []string{"issue/b2c3d-x"}) {
		t.Errorf("local branch with a prefix directory: %v", b)
	}
}

func TestDefaultBranchFallbacks(t *testing.T) {
	t.Parallel()
	// covers: ST-1, ST-2
	main := testgit.New(t)
	main.Commit("c")
	if d := issue.DefaultBranch(issueRefs(t, main.Dir), ""); d != "main" {
		t.Errorf("main fallback: %q", d)
	}

	master := testgit.New(t)
	master.Git("symbolic-ref", "HEAD", "refs/heads/master")
	master.Commit("c")
	refs := issueRefs(t, master.Dir)
	d := issue.DefaultBranch(refs, "")
	if d != "master" {
		t.Errorf("master fallback: %q", d)
	}
	if got := issue.DefaultRefs(refs, d); !reflect.DeepEqual(got, []string{"refs/heads/master"}) {
		t.Errorf("default refs: %v", got)
	}

	other := testgit.New(t)
	other.Git("symbolic-ref", "HEAD", "refs/heads/trunk")
	other.Commit("c")
	if d := issue.DefaultBranch(issueRefs(t, other.Dir), ""); d != "" {
		t.Errorf("no default branch expected, got %q", d)
	}
}

func TestAddedIssueFiles(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	r.Write(".issues/a3f9k-first.md", "x")
	r.Write(".issues/README.md", "x")
	r.Write(".issues/config.yml", "x")
	r.Write(".issues/sub/b2c3d-nested.md", "x")
	r.Write("docs/c4d5e-elsewhere.md", "x")
	r.Commit("add")
	r.Git("rm", "--quiet", ".issues/a3f9k-first.md") // deleted, still in history
	r.Commit("delete")
	r.Git("mv", ".issues/README.md", ".issues/d5e6f-renamed.md")
	r.Commit("rename")

	// An Issue added only on another branch counts too.
	r.Branch("topic")
	r.Switch("topic")
	r.Write(".issues/e6f7g-branch.md", "x")
	r.Commit("on topic")
	r.Switch("main")

	// covers: ID-2, GIT-2
	got, err := gitx.AddedIssueFiles(r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{"README.md", "a3f9k-first.md", "d5e6f-renamed.md", "e6f7g-branch.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	var ids []string
	for _, f := range got {
		ids = append(ids, issue.FilenameID(f))
	}
	if got := issue.SortIDs(ids); !reflect.DeepEqual(got, []string{"a3f9k", "d5e6f", "e6f7g"}) {
		t.Errorf("IDs: %v", got)
	}
}

func TestClosingCandidates(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	r.Commit("start")
	before := time.Now().Add(-5 * time.Second)
	one := r.Commit("Fix login\n\nCloses: a3f9k, b2c3d\n")
	two := r.Commit("lowercase\n\ncloses: c4d5e")
	r.Commit("no closing line here")
	r.Commit("mentions it mid-line: closes: a3f9k")
	r.Commit("Closes:") // matches the grep, holds no ID

	r.Branch("topic")
	r.Switch("topic")
	onTopic := r.Commit("Closes: d5e6f")
	r.Switch("main")

	// covers: ST-2, ST-3, GIT-2
	got, err := gitx.ClosingCandidates(r.Dir, []string{"refs/heads/main"})
	if err != nil {
		t.Fatal(err)
	}
	var hashes []string
	for _, c := range got {
		hashes = append(hashes, c.Hash)
	}
	slices.Sort(hashes)
	// The commit with a bare "Closes:" is a candidate; issue.ClosingCommits finds no ID in it.
	if len(got) != 3 || !slices.Contains(hashes, one) || !slices.Contains(hashes, two) || slices.Contains(hashes, onTopic) {
		t.Fatalf("candidates %v; want %s and %s and the bare one, not %s", hashes, one, two, onTopic)
	}
	for _, c := range got {
		if c.Hash == one {
			if c.Message != "Fix login\n\nCloses: a3f9k, b2c3d\n" {
				t.Errorf("message %q", c.Message)
			}
			if c.Time.Before(before) || c.Time.After(time.Now().Add(5*time.Second)) {
				t.Errorf("committer time %v", c.Time)
			}
			if want := r.Git("log", "-1", "--format=%ct", one); want != strconv.FormatInt(c.Time.Unix(), 10) {
				t.Errorf("time %d, git says %s", c.Time.Unix(), want)
			}
		}
	}

	// Both refs together see the topic branch too; the rules pick the IDs.
	both, err := gitx.ClosingCandidates(r.Dir, []string{"refs/heads/main", "refs/heads/topic"})
	if err != nil || len(both) != 4 {
		t.Fatalf("both refs: %d candidates, %v", len(both), err)
	}
	cs := make([]issue.Commit, len(both))
	for i, c := range both {
		cs[i] = issue.Commit(c)
	}
	byID := issue.ClosingCommits(cs, []string{"a3f9k", "b2c3d", "c4d5e", "d5e6f"})
	if len(byID) != 4 || byID["a3f9k"].Hash != one || byID["c4d5e"].Hash != two || byID["d5e6f"].Hash != onTopic {
		t.Errorf("ClosingCommits: %v", byID)
	}
}

func TestClosingCandidatesMergeModes(t *testing.T) {
	t.Parallel()
	// covers: ST-3, ADR 0003
	for name, mode := range map[string]testgit.MergeMode{
		"merge commit": testgit.MergeCommit, "fast-forward": testgit.FastForward,
		"rebase": testgit.Rebase, "squash": testgit.Squash,
	} {
		r := testgit.New(t)
		r.Commit("start")
		r.Branch("a3f9k-fix")
		r.Switch("a3f9k-fix")
		r.Commit("fix\n\nCloses: a3f9k")
		r.Switch("main")
		got, _ := gitx.ClosingCandidates(r.Dir, []string{"refs/heads/main"})
		if len(got) != 0 {
			t.Errorf("%s: an unmerged branch must not close anything", name)
		}
		r.Merge("a3f9k-fix", mode)
		got, err := gitx.ClosingCandidates(r.Dir, []string{"refs/heads/main"})
		if err != nil || len(got) == 0 {
			t.Errorf("%s: want a candidate, got %v, %v", name, got, err)
		}
	}
}

func TestUserName(t *testing.T) {
	// Not parallel: it changes the environment, and parallel tests wait.
	r := testgit.New(t)
	// covers: CLI-8
	if got, err := gitx.UserName(r.Dir); err != nil || got != "Test User" {
		t.Errorf("got %q, %v", got, err)
	}
	r.Git("config", "--local", "--unset", "user.name")
	empty := t.TempDir() + "/gitconfig"
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// GIT_CONFIG_GLOBAL needs git 2.32; HOME and XDG cover older git.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got, err := gitx.UserName(r.Dir); err != nil || got != "" {
		t.Errorf("unset: got %q, %v; want empty and no error", got, err)
	}
}
