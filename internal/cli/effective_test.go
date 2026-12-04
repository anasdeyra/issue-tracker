package cli

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// issueFile is a minimal valid Issue file with an extra frontmatter block.
func issueFile(id, status, extra string) string {
	return "---\nid: " + id + "\ntitle: Issue " + id + "\nstatus: " + status + "\ncreated: 2026-12-01T09:00:00Z\n" + extra + "---\n"
}

// trackerRepo is an initialised repository with Issue a3f9k (open), committed.
func trackerRepo(t testing.TB) *testgit.Repo {
	t.Helper()
	repo := initRepo(t)
	repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "open", ""))
	repo.Commit("add a3f9k")
	return repo
}

func showIssue(t *testing.T, dir, id string) issueJSON {
	t.Helper()
	r := runIn(dir, "show", id, "--json")
	if r.code != 0 {
		t.Fatalf("show %s: %+v", id, r)
	}
	var j issueJSON
	if err := json.Unmarshal([]byte(r.stdout), &j); err != nil {
		t.Fatalf("%v\n%s", err, r.stdout)
	}
	return j
}

func TestLinkedBranchMakesInProgress(t *testing.T) {
	t.Parallel()
	// covers: ST-4, ST-5 rule 3, ST-8
	repo := trackerRepo(t)
	repo.Branch("a3f9k-fix-login") // no commits of its own: must not close anything (ADR 0003)
	j := showIssue(t, repo.Dir, "a3f9k")
	if j.EffectiveStatus != "in-progress" || j.EffectiveReason != "branch a3f9k-fix-login exists" || j.Status != "open" ||
		len(j.LinkedBranches) != 1 || j.LinkedBranches[0] != "a3f9k-fix-login" || j.ClosingCommit != nil {
		t.Errorf("got %+v", j)
	}
	r := runIn(repo.Dir, "list")
	if r.code != 0 || r.stdout != "a3f9k  in-progress  Issue a3f9k\n" {
		t.Errorf("list: %+v", r)
	}
	r = runIn(repo.Dir, "show", "a3f9k")
	if !strings.Contains(r.stdout, "Status: in-progress (stored: open; branch a3f9k-fix-login exists)\n") ||
		!strings.Contains(r.stdout, "Branches: a3f9k-fix-login\nFile: .issues/a3f9k-x.md\n") {
		t.Errorf("show: %+v", r)
	}
}

func TestLinkedBranchesSortedAndRemote(t *testing.T) {
	t.Parallel()
	// covers: ST-4, JSON-1
	repo := trackerRepo(t)
	repo.Branch("issue/a3f9k-z")
	repo.Branch("a3f9k-b")
	repo.Branch("other-a3f9k") // last segment does not start with the ID
	clone := repo.Clone()
	clone.Branch("a3f9k-a")
	j := showIssue(t, clone.Dir, "a3f9k")
	want := []string{"a3f9k-a", "origin/a3f9k-b", "origin/issue/a3f9k-z"}
	if strings.Join(j.LinkedBranches, " ") != strings.Join(want, " ") || j.EffectiveReason != "branch a3f9k-a exists" {
		t.Errorf("got %+v", j)
	}
}

func TestClosingCommitClosesAfterEveryMergeMode(t *testing.T) {
	t.Parallel()
	// covers: ST-3, ST-5 rule 2, JSON-1
	modes := map[string]testgit.MergeMode{
		"merge commit": testgit.MergeCommit, "fast-forward": testgit.FastForward,
		"rebase": testgit.Rebase, "squash": testgit.Squash,
	}
	for name, mode := range modes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := trackerRepo(t)
			repo.Branch("a3f9k-fix")
			repo.Switch("a3f9k-fix")
			repo.Write("fix.txt", "fix")
			repo.Commit("fix it\n\nCloses: a3f9k")
			repo.Switch("main")
			if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "in-progress" || j.ClosingCommit != nil {
				t.Fatalf("before the merge: %+v", j)
			}
			repo.Merge("a3f9k-fix", mode)
			j := showIssue(t, repo.Dir, "a3f9k")
			if j.EffectiveStatus != "closed" || !regexp.MustCompile(`^closed by [0-9a-f]{7} on main$`).MatchString(j.EffectiveReason) ||
				j.ClosingCommit == nil || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(*j.ClosingCommit) ||
				!strings.HasPrefix(*j.ClosingCommit, strings.Fields(j.EffectiveReason)[2]) {
				t.Fatalf("after the merge: %+v", j)
			}
			repo.Git("merge-base", "--is-ancestor", *j.ClosingCommit, "main") // reachable from the Default Branch
			if r := runIn(repo.Dir, "list"); r.stdout != "" {
				t.Errorf("closed Issue listed by default: %q", r.stdout)
			}
			if r := runIn(repo.Dir, "list", "--status", "closed"); r.stdout != "a3f9k  closed  Issue a3f9k\n" {
				t.Errorf("list --status closed: %q", r.stdout)
			}
			r := runIn(repo.Dir, "show", "a3f9k")
			if !strings.Contains(r.stdout, "Status: closed (stored: open; closed by ") {
				t.Errorf("show: %q", r.stdout)
			}
		})
	}
}

func TestClosingCommitOnUnmergedBranchDoesNotClose(t *testing.T) {
	t.Parallel()
	// covers: ST-2, ST-3
	repo := trackerRepo(t)
	repo.Branch("a3f9k-fix")
	repo.Switch("a3f9k-fix")
	repo.Commit("fix it\n\nCloses: a3f9k")
	repo.Switch("main")
	j := showIssue(t, repo.Dir, "a3f9k")
	if j.EffectiveStatus != "in-progress" || j.ClosingCommit != nil {
		t.Errorf("got %+v", j)
	}
}

func TestClosingCommitTokensAndLatestWins(t *testing.T) {
	t.Parallel()
	// covers: ST-3
	repo := trackerRepo(t)
	repo.Write(".issues/b4m2n-y.md", issueFile("b4m2n", "open", ""))
	repo.Commit("add b4m2n")
	repo.Commit("one\n\ncloses: b4m2n, nonsense a3f9")
	if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "open" { // a3f9 is not a3f9k
		t.Errorf("a3f9k: %+v", j)
	}
	if j := showIssue(t, repo.Dir, "b4m2n"); j.EffectiveStatus != "closed" {
		t.Errorf("b4m2n: %+v", j)
	}
}

func TestReopenedCancelsOlderClosingCommit(t *testing.T) {
	t.Parallel()
	// covers: ST-5 rule 2, JSON-1
	repo := trackerRepo(t)
	repo.Commit("fix\n\nCloses: a3f9k")
	for _, c := range []struct {
		reopened, want string
		hasCommit      bool
	}{
		{"2099-01-01T00:00:00Z", "open", false},
		{"2000-01-01T00:00:00Z", "closed", true},
	} {
		repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "open", "reopened: "+c.reopened+"\n"))
		j := showIssue(t, repo.Dir, "a3f9k")
		if j.EffectiveStatus != c.want || (j.ClosingCommit != nil) != c.hasCommit {
			t.Errorf("reopened %s: %+v", c.reopened, j)
		}
	}
}

func TestStoredClosedHasNoReason(t *testing.T) {
	t.Parallel()
	// covers: ST-5 rule 1, JSON-1
	repo := trackerRepo(t)
	repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "closed", ""))
	repo.Branch("a3f9k-more")
	if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "closed" || j.EffectiveReason != "" || len(j.LinkedBranches) != 1 {
		t.Errorf("got %+v", j)
	}
}

func TestPausedStaysPausedWithBranch(t *testing.T) {
	t.Parallel()
	// covers: ST-5 rule 4
	repo := trackerRepo(t)
	repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "paused", ""))
	repo.Branch("a3f9k-x")
	if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "paused" || j.EffectiveReason != "" {
		t.Errorf("got %+v", j)
	}
}

func TestListStatusFilterUsesEffectiveStatus(t *testing.T) {
	t.Parallel()
	// covers: LIST-1, LIST-2, ST-5
	repo := trackerRepo(t)
	repo.Write(".issues/b4m2n-y.md", issueFile("b4m2n", "open", ""))
	repo.Commit("add b4m2n")
	repo.Branch("b4m2n-work")
	if r := runIn(repo.Dir, "list", "--status", "in-progress"); r.stdout != "b4m2n  in-progress  Issue b4m2n\n" {
		t.Errorf("in-progress: %+v", r)
	}
	if r := runIn(repo.Dir, "list", "--status", "open"); r.stdout != "a3f9k  open  Issue a3f9k\n" {
		t.Errorf("open: %+v", r)
	}
}

func TestDefaultBranchConfig(t *testing.T) {
	t.Parallel()
	// covers: ST-1, FMT-24
	repo := trackerRepo(t)
	repo.Git("checkout", "--quiet", "-b", "develop")
	repo.Commit("fix\n\nCloses: a3f9k")
	if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "open" {
		t.Errorf("default is main, so a commit on develop does not close: %+v", j)
	}
	repo.Write(".issues/config.yml", "# comment\ncolour: blue\ndefault_branch: develop\n")
	j := showIssue(t, repo.Dir, "a3f9k")
	if j.EffectiveStatus != "closed" || !strings.HasSuffix(j.EffectiveReason, " on develop") {
		t.Errorf("default_branch override: %+v", j)
	}
}

func TestInvalidConfigWarnsAndUsesDefaults(t *testing.T) {
	t.Parallel()
	// covers: VAL-7, FMT-24, CLI-11
	repo := trackerRepo(t)
	repo.Write(".issues/config.yml", "- not\n- a mapping\n")
	r := runIn(repo.Dir, "list")
	if r.code != 0 || r.stdout != "a3f9k  open  Issue a3f9k\n" ||
		!strings.HasPrefix(r.stderr, "iss: warning: ignoring .issues/config.yml:1:") || !strings.Contains(r.stderr, "iss validate") {
		t.Errorf("got %+v", r)
	}
}

func TestNoDefaultBranchNeverCloses(t *testing.T) {
	t.Parallel()
	// covers: ST-8, ST-1
	repo := testgit.New(t)
	repo.Git("symbolic-ref", "HEAD", "refs/heads/trunk")
	runIn(repo.Dir, "init")
	repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "open", ""))
	repo.Commit("fix\n\nCloses: a3f9k")
	if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "open" || j.ClosingCommit != nil {
		t.Errorf("got %+v", j)
	}
}

func TestEmptyRepositoryWorks(t *testing.T) {
	t.Parallel()
	// covers: ST-8, GIT-3
	repo := testgit.New(t)
	runIn(repo.Dir, "init")
	repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "open", ""))
	if r := runIn(repo.Dir, "list"); r.code != 0 || r.stdout != "a3f9k  open  Issue a3f9k\n" || r.stderr != "" {
		t.Errorf("list: %+v", r)
	}
	if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "open" || len(j.LinkedBranches) != 0 {
		t.Errorf("show: %+v", j)
	}
}

func TestListAndShowGitProcessCount(t *testing.T) {
	// covers: GIT-2
	repo := trackerRepo(t)
	for i := 0; i < 3; i++ { // more Issues and branches must not add processes
		id := []string{"b4m2n", "c5p7q", "d6r8s"}[i]
		repo.Write(".issues/"+id+"-y.md", issueFile(id, "open", ""))
		repo.Branch(id + "-work")
	}
	repo.Commit("more\n\nCloses: b4m2n")
	for _, args := range [][]string{{"list"}, {"list", "--json"}, {"show", "a3f9k"}, {"show", "b4m2n", "--json"}} {
		calls := countGit(t, func() { runIn(repo.Dir, args...) })
		if len(calls) != 3 { // root, refs, Closing Commits
			t.Errorf("%v: %d git processes: %q", args, len(calls), calls)
		}
	}
}
