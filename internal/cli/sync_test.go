package cli

import (
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

func TestSyncWritesOnlyTheStatusLine(t *testing.T) {
	t.Parallel()
	// covers: SYNC-1, SYNC-2, PR11, FMT-22, ENV-5
	repo := initRepo(t)
	const extra = "labels: [bug]  # keep\nwho: me\n"
	repo.Write(".issues/a3f9k-x.md", "---\nid: a3f9k\ntitle: A\nstatus: open  # note\n"+extra+"created: 2026-12-01T09:00:00Z\n---\n\nBody\n\n## Comments\n\n### 2026-12-02T08:00:00Z amy\nHi\n")
	repo.Write(".issues/b5m2-y.md", issueFile("b5m2", "paused", "reopened: 2020-01-01T00:00:00Z\n"))
	repo.Write(".issues/c7n4-z.md", issueFile("c7n4", "open", ""))   // not closed by anyone
	repo.Write(".issues/d8p3-w.md", issueFile("d8p3", "closed", "")) // already closed
	repo.Commit("add issues")
	repo.Branch("a3f9k-fix")
	repo.Switch("a3f9k-fix")
	repo.Write("fix.txt", "fix")
	repo.Commit("fix\n\nCloses: a3f9k, b5m2, d8p3")
	repo.Switch("main")
	repo.Merge("a3f9k-fix", testgit.MergeCommit)
	repo.Git("branch", "-D", "a3f9k-fix")
	before := map[string]string{}
	for _, f := range []string{"a3f9k-x", "b5m2-y", "c7n4-z", "d8p3-w"} {
		before[f] = readFile(t, repo.Dir+"/.issues/"+f+".md")
	}

	r := statusIn(repo.Dir, "sync")
	if r.code != 0 || r.stderr != "" || r.stdout != ".issues/a3f9k-x.md\n.issues/b5m2-y.md\n" {
		t.Fatalf("got %+v", r)
	}
	if got, want := readFile(t, repo.Dir+"/.issues/a3f9k-x.md"), strings.Replace(before["a3f9k-x"], "status: open", "status: closed", 1); got != want {
		t.Errorf("a3f9k:\n%q\nwant\n%q", got, want)
	}
	if got, want := readFile(t, repo.Dir+"/.issues/b5m2-y.md"), strings.Replace(before["b5m2-y"], "status: paused", "status: closed", 1); got != want {
		t.Errorf("b5m2:\n%q\nwant\n%q", got, want)
	}
	for _, f := range []string{"c7n4-z", "d8p3-w"} {
		if readFile(t, repo.Dir+"/.issues/"+f+".md") != before[f] {
			t.Errorf("%s must not change", f)
		}
	}
	if s := repo.Git("status", "--porcelain"); strings.Count(s, "\n") != 1 || !strings.Contains(s, "a3f9k-x.md") || !strings.Contains(s, "b5m2-y.md") {
		t.Errorf("only the two Issue files may change: %q", s)
	}
	if r := statusIn(repo.Dir, "sync"); r.code != 0 || r.stdout != "nothing to sync\n" {
		t.Errorf("second run: %+v", r)
	}
}

func TestSyncSkipsInProgressThroughBranch(t *testing.T) {
	t.Parallel()
	// covers: SYNC-1, SYNC-2, ST-5 rule 3
	repo := trackerRepo(t)
	repo.Branch("a3f9k-wip")
	before := readFile(t, repo.Dir+"/.issues/a3f9k-x.md")
	r := statusIn(repo.Dir, "sync")
	if r.code != 0 || r.stdout != "nothing to sync\n" {
		t.Errorf("got %+v", r)
	}
	if readFile(t, repo.Dir+"/.issues/a3f9k-x.md") != before {
		t.Error("an Issue that is in-progress through a branch must not be written")
	}
}

func TestSyncEmptyTrackerAndInvalidFile(t *testing.T) {
	t.Parallel()
	// covers: SYNC-2, CLI-11
	repo := initRepo(t)
	if r := statusIn(repo.Dir, "sync"); r.code != 0 || r.stdout != "nothing to sync\n" {
		t.Errorf("empty repo: %+v", r)
	}
	repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "open", ""))
	repo.Write(".issues/bad.md", "no frontmatter\n")
	repo.Commit("add a3f9k\n\nCloses: a3f9k")
	r := statusIn(repo.Dir, "sync")
	if r.code != 0 || r.stdout != ".issues/a3f9k-x.md\n" || !strings.Contains(r.stderr, "warning: skipping .issues/bad.md:1:") {
		t.Errorf("got %+v", r)
	}
	if readFile(t, repo.Dir+"/.issues/bad.md") != "no frontmatter\n" {
		t.Error("invalid file changed")
	}
}

func TestSyncUsage(t *testing.T) {
	t.Parallel()
	// covers: CLI-6
	repo := trackerRepo(t)
	if r := statusIn(repo.Dir, "sync", "a3f9k"); r.code != 2 || r.stdout != "" {
		t.Errorf("got %+v", r)
	}
}
