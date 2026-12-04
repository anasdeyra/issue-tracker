package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// This file runs the PRD §11 scenarios through cli.Run against real
// repositories. Every scenario goes through a gitGuard, so a command that ran
// a git command outside the SRD §10 list fails the test. The tests use
// t.Setenv, so none of them is parallel.

// gitCall is one git process started by an iss command.
type gitCall struct {
	iss string // the iss command that ran it, for example "start"
	git string // its arguments
}

// gitGuard puts a git wrapper first on PATH and records the git processes
// that iss starts. The test's own helper calls (testgit, repo.Git) are not
// recorded: the wrapper logs only while the marker file exists, and the
// marker exists only while run is inside cli.Run.
type gitGuard struct {
	t      *testing.T
	marker string
	log    string
	calls  []gitCall
}

// newGuard installs the wrapper and checks every recorded call when the test
// ends (ENV-4, ENV-5, GIT-1).
func newGuard(t *testing.T) *gitGuard {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("git wrapper script needs a Unix shell")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	g := &gitGuard{t: t, marker: filepath.Join(dir, "on"), log: filepath.Join(dir, "log")}
	script := "#!/bin/sh\n[ -e '" + g.marker + "' ] && echo \"$*\" >> '" + g.log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() {
		for _, c := range g.calls {
			if why := disallowedGit(c); why != "" {
				t.Errorf("iss %s ran `git %s`: %s", c.iss, c.git, why)
			}
		}
	})
	return g
}

// run is runEnv with recording.
func (g *gitGuard) run(env Env) result {
	g.t.Helper()
	if err := os.WriteFile(g.marker, nil, 0o644); err != nil {
		g.t.Fatal(err)
	}
	r := runEnv(env)
	os.Remove(g.marker)
	b, _ := os.ReadFile(g.log)
	os.Remove(g.log)
	for _, line := range nonEmptyLines(string(b)) {
		g.calls = append(g.calls, gitCall{iss: env.Args[0], git: line})
	}
	return r
}

// must runs an iss command that has to succeed.
func (g *gitGuard) must(dir string, args ...string) result {
	g.t.Helper()
	return g.mustEnv(Env{Args: args, Dir: dir})
}

func (g *gitGuard) mustEnv(env Env) result {
	g.t.Helper()
	r := g.run(env)
	if r.code != 0 {
		g.t.Fatalf("iss %s: %+v", strings.Join(env.Args, " "), r)
	}
	return r
}

// list is `iss list --all --json`.
func (g *gitGuard) list(dir string) map[string]issueJSON {
	g.t.Helper()
	r := g.must(dir, "list", "--all", "--json")
	var all []issueJSON
	if err := json.Unmarshal([]byte(r.stdout), &all); err != nil {
		g.t.Fatalf("%v\n%s", err, r.stdout)
	}
	m := map[string]issueJSON{}
	for _, j := range all {
		m[j.ID] = j
	}
	return m
}

// allowedGit lists the git commands of SRD §10 (the informative table).
var allowedGit = []string{
	"rev-parse --show-toplevel",
	"for-each-ref --format=%(refname)%00%(symref) refs/heads refs/remotes",
	"log --all --no-renames --diff-filter=A --name-only --format= -- .issues/",
	"log -i -E --grep=^[[:space:]]*closes: --format=%H%x00%ct%x00%B%x00 ",
	"config --get user.name",
}

// disallowedGit returns why c is not in the SRD §10 list, or "" when it is.
// Only `iss start` may run `git checkout` (ENV-5); nothing may touch the
// network (ENV-4).
func disallowedGit(c gitCall) string {
	for _, a := range allowedGit {
		if c.git == a || (strings.HasSuffix(a, " ") && strings.HasPrefix(c.git, a)) {
			return ""
		}
	}
	if strings.HasPrefix(c.git, "checkout ") {
		if c.iss == "start" {
			return ""
		}
		return "only iss start may run git checkout (ENV-5)"
	}
	return "not in the SRD §10 list (ENV-4, ENV-5)"
}

func TestGitGuardRejectsForbiddenCommands(t *testing.T) {
	t.Parallel()
	// covers: ENV-4, ENV-5, GIT-1
	for _, git := range []string{
		"commit -m x", "commit --amend", "fetch", "fetch --all", "pull", "push origin main", "clone x y",
		"ls-remote origin", "add -A", "reset --hard", "checkout main", "merge x", "rebase main",
		"config user.name x", "config --global --get user.name", "branch x", "tag x", "update-ref x y",
		"remote update", "stash", "log --all", "rev-parse HEAD",
	} {
		if disallowedGit(gitCall{"new", git}) == "" {
			t.Errorf("git %s is allowed", git)
		}
	}
	for _, a := range allowedGit {
		if strings.HasSuffix(a, " ") {
			a += "refs/heads/main --"
		}
		if why := disallowedGit(gitCall{"list", a}); why != "" {
			t.Errorf("%s: %s", a, why)
		}
	}
	if disallowedGit(gitCall{"start", "checkout -b a3f9k-x"}) != "" || disallowedGit(gitCall{"start", "checkout --track origin/a3f9k-x --"}) != "" {
		t.Error("start must be allowed to check out")
	}
	if disallowedGit(gitCall{"comment", "checkout main --"}) == "" {
		t.Error("only start may check out")
	}
}

func TestGitGuardRecordsOnlyIss(t *testing.T) {
	// covers: GIT-1, ENV-4
	g := newGuard(t)
	repo := trackerRepo(t) // testgit and init commit run git without being recorded
	repo.Git("status")
	g.must(repo.Dir, "list")
	want := []string{"rev-parse --show-toplevel", "for-each-ref", "log "}
	if len(g.calls) != 3 {
		t.Fatalf("calls: %+v", g.calls)
	}
	for i, c := range g.calls {
		if c.iss != "list" || !strings.HasPrefix(c.git, want[i]) {
			t.Errorf("call %d: %+v", i, c)
		}
	}
}

// at is a clock that always reads testNow plus d.
func at(d time.Duration) func() time.Time {
	return func() time.Time { return testNow.Add(d) }
}

func TestScenarioTwoBranchesCreateIssues(t *testing.T) {
	// covers: PR1, NEW-4, ID-8, PR9
	g := newGuard(t)
	repo := initRepo(t)
	repo.Branch("side-a")
	repo.Branch("side-b")
	for branch, id := range map[string]string{"side-a": "m4wq", "side-b": "n7pz"} {
		repo.Switch(branch)
		r := g.mustEnv(Env{Args: []string{"new", "Issue from", branch}, Dir: repo.Dir, Rand: fixedRand(id)})
		if !strings.HasPrefix(r.stdout, id+" .issues/"+id+"-issue-from-"+branch) {
			t.Fatalf("new: %+v", r)
		}
		repo.Commit("add " + id)
	}
	repo.Switch("main")
	repo.Merge("side-a", testgit.MergeCommit)
	repo.Merge("side-b", testgit.MergeCommit) // a conflict fails the test
	if r := g.must(repo.Dir, "validate"); !strings.Contains(r.stdout, "2 files, 0 errors") {
		t.Errorf("validate: %+v", r)
	}
	if got := g.list(repo.Dir); len(got) != 2 || got["m4wq"].ID == "" || got["n7pz"].ID == "" {
		t.Errorf("list: %+v", got)
	}
}

func TestScenarioSameIDInTwoClones(t *testing.T) {
	// covers: PR9, ID-9, VAL-6, REID-1, REID-2
	g := newGuard(t)
	base := initRepo(t)
	c1, c2 := base.Clone(), base.Clone()
	// No fetch between the clones, and the same random source: the same ID.
	g.mustEnv(Env{Args: []string{"new", "First"}, Dir: c1.Dir, Rand: fixedRand("m4wq")})
	c1.Commit("add first")
	g.mustEnv(Env{Args: []string{"new", "Second"}, Dir: c2.Dir, Rand: fixedRand("m4wq"), Now: at(time.Hour)})
	c2.Commit("add second")

	c1.Git("fetch", "--quiet", c2.Dir, "main:refs/heads/theirs") // the test fetches, iss never does
	c1.Merge("theirs", testgit.MergeCommit)                      // different file names: no conflict

	r := g.run(Env{Args: []string{"validate"}, Dir: c1.Dir})
	m := regexp.MustCompile(`run "iss reid (\S+)"`).FindStringSubmatch(r.stdout)
	if r.code != 1 || !strings.Contains(r.stdout, `id "m4wq" is also used by`) || m == nil {
		t.Fatalf("validate: %+v", r)
	}
	if m[1] != ".issues/m4wq-second.md" { // the Issue created last
		t.Errorf("recommended file %s", m[1])
	}
	r = g.mustEnv(Env{Args: []string{"reid", m[1]}, Dir: c1.Dir, Rand: fixedRand("p5rv")})
	if r.stdout != "m4wq -> p5rv .issues/p5rv-second.md\n" {
		t.Errorf("reid: %+v", r)
	}
	if r := g.must(c1.Dir, "validate"); !strings.Contains(r.stdout, "0 errors, 0 warnings") {
		t.Errorf("validate after reid: %+v", r)
	}
	if got := g.list(c1.Dir); len(got) != 2 || got["p5rv"].Title != "Second" || got["m4wq"].Title != "First" {
		t.Errorf("list: %+v", got)
	}
}

func TestIDResidualRiskBound(t *testing.T) {
	t.Parallel()
	// covers: ID-9, ID-4
	// u unseen IDs clash with chance at most u/30^L, at most 0.1 percent while
	// u <= max(n, 100): u*1000 <= 30^L for every n.
	for _, n := range []int{0, 1, 100, 101, 810, 811, 5000, 24300, 24301, 100000, 1000000} {
		pow := int64(1)
		for i := 0; i < issue.Length(n); i++ {
			pow *= 30
		}
		if u := int64(max(n, 100)); u*1000 > pow {
			t.Errorf("n=%d: u=%d clash chance above 0.1 percent with 30^%d=%d", n, u, issue.Length(n), pow)
		}
	}
}

func TestScenarioStartThenClosingCommitInEveryMergeMode(t *testing.T) {
	// covers: PR2, PR8, PR10, PR12, ST-3, ST-4, ST-5, START-3, START-4
	for name, mode := range map[string]testgit.MergeMode{
		"merge commit": testgit.MergeCommit, "fast-forward": testgit.FastForward,
		"rebase": testgit.Rebase, "squash": testgit.Squash,
	} {
		t.Run(name, func(t *testing.T) {
			g := newGuard(t)
			repo := initRepo(t)
			g.mustEnv(Env{Args: []string{"new", "Ship it"}, Dir: repo.Dir, Rand: fixedRand("m4wq")})
			repo.Commit("add issue")
			if got := g.list(repo.Dir)["m4wq"]; got.EffectiveStatus != "open" {
				t.Fatalf("after new: %+v", got)
			}

			r := g.must(repo.Dir, "start", "m4wq")
			if !strings.HasPrefix(r.stdout, "m4wq-ship-it\n") || !strings.Contains(r.stdout, "\nCloses: m4wq\n") {
				t.Fatalf("start: %+v", r)
			}
			if got := g.list(repo.Dir)["m4wq"]; got.EffectiveStatus != "in-progress" {
				t.Fatalf("after start: %+v", got)
			}

			repo.Write("fix.txt", "fix")
			repo.Commit("fix it\n\nCloses: m4wq")
			// A Closing Commit that is only on the branch closes nothing.
			if got := g.list(repo.Dir)["m4wq"]; got.EffectiveStatus != "in-progress" || got.ClosingCommit != nil {
				t.Fatalf("before merge: %+v", got)
			}

			repo.Switch("main")
			repo.Merge("m4wq-ship-it", mode)
			got := g.list(repo.Dir)["m4wq"]
			if got.EffectiveStatus != "closed" || got.Status != "open" || got.ClosingCommit == nil || !strings.HasSuffix(got.EffectiveReason, " on main") {
				t.Errorf("after merge: %+v", got)
			}
			if r := g.must(repo.Dir, "validate"); r.code != 0 {
				t.Errorf("validate: %+v", r)
			}
		})
	}
}

func TestScenarioPausedStaysPausedAfterStart(t *testing.T) {
	// covers: PR12, ST-5, START-4
	g := newGuard(t)
	repo := initRepo(t)
	g.mustEnv(Env{Args: []string{"new", "Later"}, Dir: repo.Dir, Rand: fixedRand("m4wq")})
	g.must(repo.Dir, "status", "m4wq", "paused")
	repo.Commit("add paused issue")

	r := g.must(repo.Dir, "start", "m4wq")
	if !strings.Contains(r.stdout, "m4wq is paused and stays paused until its Status is set to open") {
		t.Errorf("start: %+v", r)
	}
	got := g.list(repo.Dir)["m4wq"]
	if got.EffectiveStatus != "paused" || got.Status != "paused" || len(got.LinkedBranches) != 1 {
		t.Errorf("after start: %+v", got)
	}
	g.must(repo.Dir, "status", "m4wq", "open")
	if got := g.list(repo.Dir)["m4wq"]; got.EffectiveStatus != "in-progress" {
		t.Errorf("after status open: %+v", got)
	}
}

func TestScenarioReopenedStaysOpen(t *testing.T) {
	// covers: ST-5 rule 2, ST-6, STAT-3, PR8
	g := newGuard(t)
	repo := initRepo(t)
	g.mustEnv(Env{Args: []string{"new", "Flaky"}, Dir: repo.Dir, Rand: fixedRand("m4wq")})
	repo.Commit("add issue")
	repo.Write("fix.txt", "fix")
	repo.Commit("fix it\n\nCloses: m4wq")
	if got := g.list(repo.Dir)["m4wq"]; got.EffectiveStatus != "closed" || got.ClosingCommit == nil {
		t.Fatalf("setup: %+v", got)
	}

	// A real clock: the reopen time must not be before the commit just made.
	g.mustEnv(Env{Args: []string{"reopen", "m4wq"}, Dir: repo.Dir, Now: time.Now})
	repo.Commit("reopen m4wq")
	got := g.list(repo.Dir)["m4wq"]
	if got.EffectiveStatus != "open" || got.Status != "open" || got.Reopened == nil || got.ClosingCommit != nil {
		t.Errorf("after reopen: %+v", got)
	}
	if r := g.must(repo.Dir, "sync"); r.stdout != "nothing to sync\n" {
		t.Errorf("sync: %+v", r)
	}
}

func TestScenarioCommentsOnTwoBranchesConflict(t *testing.T) {
	// covers: PR3, FMT-12, FMT-22, VAL-2, SHOW-1
	g := newGuard(t)
	repo := initRepo(t)
	g.mustEnv(Env{Args: []string{"new", "Discuss"}, Dir: repo.Dir, Rand: fixedRand("m4wq")})
	g.must(repo.Dir, "comment", "m4wq", "First note", "--author", "amy") // a Comments section exists on both sides
	repo.Commit("add issue")
	repo.Branch("side-a")
	repo.Branch("side-b")
	for i, branch := range []string{"side-a", "side-b"} {
		repo.Switch(branch)
		text := "Note from " + branch
		g.mustEnv(Env{Args: []string{"comment", "m4wq", text, "--author", branch}, Dir: repo.Dir, Now: at(time.Duration(i+1) * time.Minute)})
		repo.Commit(text)
	}
	repo.Switch("main")
	repo.Merge("side-a", testgit.FastForward)
	if _, err := gitx.Run(repo.Dir, "merge", "--no-ff", "-m", "Merge side-b", "side-b"); err == nil {
		t.Fatal("merge of two Comments on one Issue did not conflict")
	}

	file := filepath.Join(repo.Dir, ".issues", "m4wq-discuss.md")
	// Markers inside the Comments section are not a VAL-2 case (VAL-2 reads the
	// frontmatter), so validate has nothing to report until they are fixed by hand.

	// The README's rule: remove the markers, keep both sides' Comments.
	var kept []string
	for _, l := range strings.Split(readFile(t, file), "\n") {
		if !strings.HasPrefix(l, "<<<<<<<") && !strings.HasPrefix(l, "=======") && !strings.HasPrefix(l, ">>>>>>>") {
			kept = append(kept, l)
		}
	}
	repo.Write(".issues/m4wq-discuss.md", strings.Join(kept, "\n"))
	repo.Commit("Merge side-b")
	if r := g.must(repo.Dir, "validate"); !strings.Contains(r.stdout, "0 errors") {
		t.Errorf("validate after resolving: %+v", r)
	}
	r := g.must(repo.Dir, "show", "m4wq")
	for _, want := range []string{"Comments (3)", "amy", "Note from side-a", "Note from side-b"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("show lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestScenarioIssNeverCommitsOrTouchesIndexOrConfig(t *testing.T) {
	// covers: ENV-5, ENV-4, NFR-3
	g := newGuard(t)
	repo := trackerRepo(t)
	repo.Write("fix.txt", "fix")
	repo.Commit("fix\n\nCloses: a3f9k")

	snapshot := func() string {
		return repo.Git("rev-parse", "main") + "\n" + repo.Git("ls-files", "-s") + "\n" + repo.Git("config", "--local", "--list")
	}
	before := snapshot()
	now := func(args ...string) { g.mustEnv(Env{Args: args, Dir: repo.Dir, Now: time.Now}) }
	now("new", "Another", "--label", "x")
	now("list")
	now("show", "a3f9k")
	now("comment", "a3f9k", "hi")
	now("edit", "a3f9k", "--title", "Renamed")
	now("status", "a3f9k", "paused")
	now("close", "a3f9k")
	now("sync")
	now("reopen", "a3f9k")
	now("validate")
	repo.Write(".issues/a3f9k-dup.md", strings.Replace(issueFile("a3f9k", "open", ""), "2026-12-01", "2026-12-02", 1))
	now("reid", ".issues/a3f9k-dup.md")
	now("start", "a3f9k") // the one command that changes git state: a branch switch
	if after := snapshot(); after != before {
		t.Errorf("repository state changed:\n--- before\n%s\n--- after\n%s", before, after)
	}
	if repo.Git("rev-parse", "--abbrev-ref", "HEAD") == "main" {
		t.Error("start did not switch branches")
	}
}
