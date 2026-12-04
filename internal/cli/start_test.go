package cli

import (
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

const closesHint = "When the fix is ready, add this line to its commit message:\nCloses: a3f9k\n"

func currentBranch(r *testgit.Repo) string { return r.Git("rev-parse", "--abbrev-ref", "HEAD") }

func TestStartCreatesBranch(t *testing.T) {
	t.Parallel()
	// covers: START-3, START-4, ENV-5, PR2, PR12
	repo := trackerRepo(t)
	repo.Branch("other")
	repo.Switch("other")
	head := repo.Git("rev-parse", "HEAD")
	r := runIn(repo.Dir, "start", "A3F") // prefix, upper case (ID-10)
	if r.code != 0 || r.stderr != "" || r.stdout != "a3f9k-x\n"+closesHint {
		t.Fatalf("got %+v", r)
	}
	if b := currentBranch(repo); b != "a3f9k-x" {
		t.Errorf("branch %q", b)
	}
	if got := repo.Git("rev-parse", "HEAD"); got != head {
		t.Errorf("new branch must start at the current HEAD")
	}
	if s := repo.Git("status", "--porcelain"); s != "" {
		t.Errorf("start must not change any file: %q", s)
	}
	if r := runIn(repo.Dir, "list"); r.stdout != "a3f9k  in-progress  Issue a3f9k\n" {
		t.Errorf("the new branch is a Linked Branch: %+v", r)
	}
}

func TestStartBranchNameWithoutSlug(t *testing.T) {
	t.Parallel()
	// covers: START-3, NFR-4
	for name, file := range map[string]string{
		"no slug":               "a3f9k.md",
		"slug that is no valid": "a3f9k-Bad_Slug.md", // the grammar check drops it
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := initRepo(t)
			repo.Write(".issues/"+file, issueFile("a3f9k", "open", ""))
			repo.Commit("add")
			r := runIn(repo.Dir, "start", "a3f9k")
			if r.code != 0 || !strings.HasPrefix(r.stdout, "a3f9k\n") || currentBranch(repo) != "a3f9k" {
				t.Errorf("got %+v on %s", r, currentBranch(repo))
			}
		})
	}
}

func TestStartBranchPrefix(t *testing.T) {
	t.Parallel()
	// covers: START-3, FMT-24
	repo := trackerRepo(t)
	repo.Write(".issues/config.yml", "branch_prefix: issue/\n")
	r := runIn(repo.Dir, "start", "a3f9k")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "issue/a3f9k-x\n") || currentBranch(repo) != "issue/a3f9k-x" {
		t.Errorf("got %+v on %s", r, currentBranch(repo))
	}
}

func TestStartRejectsUnsafeBranchPrefix(t *testing.T) {
	t.Parallel()
	// covers: NFR-4
	for _, prefix := range []string{"-x/", "a b/", "--detach=", "x;y/"} {
		repo := trackerRepo(t)
		repo.Write(".issues/config.yml", "branch_prefix: \""+prefix+"\"\n")
		r := runIn(repo.Dir, "start", "a3f9k")
		if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "branch_prefix") || currentBranch(repo) != "main" {
			t.Errorf("prefix %q: %+v on %s", prefix, r, currentBranch(repo))
		}
	}
}

func TestStartSwitchesToExistingLocalBranch(t *testing.T) {
	t.Parallel()
	// covers: START-2
	repo := trackerRepo(t)
	repo.Branch("a3f9k-old")
	clone := repo.Clone()
	clone.Branch("a3f9k-local")
	// a local branch beats any remote one, even a later name
	r := runIn(clone.Dir, "start", "a3f9k")
	if r.code != 0 || r.stdout != "a3f9k-local\n"+closesHint || currentBranch(clone) != "a3f9k-local" {
		t.Errorf("got %+v on %s", r, currentBranch(clone))
	}
	if n := strings.Count(clone.Git("branch", "--list"), "\n") + 1; n != 2 { // main and a3f9k-local
		t.Errorf("no branch must be created, have %d", n)
	}
}

func TestStartTracksRemoteBranch(t *testing.T) {
	t.Parallel()
	// covers: START-2
	for _, c := range []struct {
		remote []string
		want   string
	}{
		{[]string{"a3f9k-fix"}, "a3f9k-fix"},
		{[]string{"issue/a3f9k-fix"}, "issue/a3f9k-fix"},
		{[]string{"a3f9k-zzz", "a3f9k-aaa"}, "a3f9k-aaa"}, // the first remote branch by name
	} {
		repo := trackerRepo(t)
		for _, b := range c.remote {
			repo.Branch(b)
		}
		clone := repo.Clone()
		r := runIn(clone.Dir, "start", "a3f9k")
		if r.code != 0 || r.stdout != c.want+"\n"+closesHint || currentBranch(clone) != c.want {
			t.Fatalf("%v: got %+v on %s", c.remote, r, currentBranch(clone))
		}
		if up := clone.Git("rev-parse", "--abbrev-ref", "@{upstream}"); up != "origin/"+c.want {
			t.Errorf("%v: upstream %q", c.remote, up)
		}
	}
}

func TestStartRefusesClosedIssue(t *testing.T) {
	t.Parallel()
	// covers: START-1
	stored := trackerRepo(t)
	stored.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "closed", ""))
	byCommit := trackerRepo(t)
	byCommit.Commit("fix\n\nCloses: a3f9k")
	for name, repo := range map[string]*testgit.Repo{"stored": stored, "closing commit": byCommit} {
		r := runIn(repo.Dir, "start", "a3f9")
		if r.code != 1 || r.stdout != "" || r.stderr != "iss: a3f9k is closed; run \"iss reopen a3f9k\" first\n" || currentBranch(repo) != "main" {
			t.Errorf("%s: %+v on %s", name, r, currentBranch(repo))
		}
	}
}

func TestStartPausedStaysPaused(t *testing.T) {
	t.Parallel()
	// covers: START-4, ST-5 rule 4
	repo := trackerRepo(t)
	paused := issueFile("a3f9k", "paused", "")
	repo.Write(".issues/a3f9k-x.md", paused)
	r := runIn(repo.Dir, "start", "a3f9k")
	want := "a3f9k-x\n" + closesHint + "a3f9k is paused and stays paused until its Status is set to open: iss status a3f9k open\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v", r)
	}
	if got := readFile(t, repo.Dir+"/.issues/a3f9k-x.md"); got != paused {
		t.Errorf("start must not edit the Issue file: %q", got)
	}
	if j := showIssue(t, repo.Dir, "a3f9k"); j.EffectiveStatus != "paused" {
		t.Errorf("got %+v", j)
	}
}

func TestStartBlockedSwitchPassesGitError(t *testing.T) {
	t.Parallel()
	// covers: START-5
	repo := trackerRepo(t)
	repo.Write("f.txt", "main\n")
	repo.Commit("f on main")
	repo.Branch("a3f9k-work")
	repo.Switch("a3f9k-work")
	repo.Write("f.txt", "work\n")
	repo.Commit("f on work")
	repo.Switch("main")
	repo.Write("f.txt", "local change\n")
	r := runIn(repo.Dir, "start", "a3f9k")
	if r.code != 1 || r.stdout != "" || !strings.HasPrefix(r.stderr, "iss: ") || !strings.Contains(r.stderr, "would be overwritten") ||
		currentBranch(repo) != "main" {
		t.Errorf("got %+v on %s", r, currentBranch(repo))
	}
}

func TestStartErrors(t *testing.T) {
	t.Parallel()
	// covers: ID-11, CLI-6
	repo := trackerRepo(t)
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"start", "zzzz"}, 1, "iss: no Issue matches \"zzzz\"\n"},
		{[]string{"start"}, 2, "iss: "},
		{[]string{"start", "a3f9k", "b4m2n"}, 2, "iss: "},
	} {
		if r := runIn(repo.Dir, c.args...); r.code != c.code || r.stdout != "" || !strings.HasPrefix(r.stderr, c.msg) {
			t.Errorf("%v: %+v", c.args, r)
		}
	}
}

func TestStartOnlySwitchesBranches(t *testing.T) {
	// covers: ENV-5, ENV-4, GIT-1
	repo := trackerRepo(t)
	calls := countGit(t, func() { runIn(repo.Dir, "start", "a3f9k") })
	var mutating []string
	for _, c := range calls {
		if cmd := strings.Fields(c)[0]; cmd != "rev-parse" && cmd != "for-each-ref" && cmd != "log" {
			mutating = append(mutating, c)
		}
	}
	if len(mutating) != 1 || mutating[0] != "checkout -b a3f9k-x" {
		t.Errorf("git calls %q", calls)
	}
}
