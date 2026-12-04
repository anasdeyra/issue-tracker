package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
)

func statusIn(dir string, args ...string) result {
	return runEnv(Env{Args: args, Dir: dir, Now: time.Now})
}

// closedByCommit is trackerRepo plus a Closing Commit for a3f9k on main.
func closedByCommit(t *testing.T) (dir, file string) {
	t.Helper()
	repo := trackerRepo(t)
	repo.Write("fix.txt", "fix")
	repo.Commit("fix it\n\nCloses: a3f9k")
	return repo.Dir, repo.Dir + "/.issues/a3f9k-x.md"
}

func TestStatusSetsEachValue(t *testing.T) {
	t.Parallel()
	// covers: STAT-1, STAT-5
	for _, s := range []string{"in-progress", "paused", "closed", "open"} {
		dir, file := editRepo(t, issueFile("a3f9k", "open", ""))
		want := issueFile("a3f9k", s, "")
		if s == "open" {
			want = readFile(t, file)
		}
		r := statusIn(dir, "status", "a3f", s)
		if s == "open" {
			if r.code != 0 || r.stdout != "a3f9k is already open\n" {
				t.Errorf("%s: %+v", s, r)
			}
		} else if r.code != 0 || r.stderr != "" || r.stdout != "a3f9k is now "+s+"\n" {
			t.Errorf("%s: %+v", s, r)
		}
		if got := readFile(t, file); got != want {
			t.Errorf("%s: file %q want %q", s, got, want)
		}
	}
}

func TestStatusUsageErrors(t *testing.T) {
	t.Parallel()
	// covers: STAT-1, CLI-6
	dir, file := editRepo(t, issueFile("a3f9k", "open", ""))
	before := readFile(t, file)
	for name, args := range map[string][]string{
		"bad value":   {"status", "a3f9k", "done"},
		"no value":    {"status", "a3f9k"},
		"no args":     {"status"},
		"extra":       {"status", "a3f9k", "open", "x"},
		"close extra": {"close", "a3f9k", "x"},
		"close none":  {"close"},
		"reopen none": {"reopen"},
	} {
		if r := statusIn(dir, args...); r.code != 2 || r.stdout != "" || r.stderr == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := statusIn(dir, "status", "zzzz", "open"); r.code != 1 {
		t.Errorf("unknown id: %+v", r)
	}
	if readFile(t, file) != before {
		t.Error("file changed")
	}
}

func TestStatusKeepsKeyComment(t *testing.T) {
	t.Parallel()
	// covers: STAT-1, FMT-17
	dir, file := editRepo(t, strings.Replace(issueFile("a3f9k", "open", ""), "status: open", "status: open  # note", 1))
	if r := statusIn(dir, "close", "a3f9k"); r.code != 0 {
		t.Fatal(r)
	}
	if got := readFile(t, file); !strings.Contains(got, "status: closed  # note\n") || strings.Contains(got, "reopened") {
		t.Errorf("got %q", got)
	}
}

func TestCloseReason(t *testing.T) {
	t.Parallel()
	// covers: STAT-2, CLI-8
	dir, file := editRepo(t, issueFile("a3f9k", "open", ""))
	r := runEnv(Env{Args: []string{"close", "a3f9k", "--reason", "Fixed in v2", "--author", "bob"}, Dir: dir})
	if r.code != 0 || r.stdout != "a3f9k is now closed\n" {
		t.Fatalf("got %+v", r)
	}
	want := issueFile("a3f9k", "closed", "") + "\n## Comments\n\n" + commentAt + "bob\nClosed: Fixed in v2\n"
	if got := readFile(t, file); got != want {
		t.Errorf("got %q want %q", got, want)
	}
	// author from git config
	dir, file = editRepo(t, issueFile("a3f9k", "open", ""))
	if r := runEnv(Env{Args: []string{"close", "a3f9k", "--reason", "done"}, Dir: dir}); r.code != 0 {
		t.Fatal(r)
	}
	if got := readFile(t, file); !strings.HasSuffix(got, commentAt+"Test User\nClosed: done\n") {
		t.Errorf("got %q", got)
	}
}

func TestCloseReasonNoAuthor(t *testing.T) {
	// covers: STAT-2, CLI-8
	// Not parallel: hides every git config file but the repository's own.
	t.Setenv("GIT_CONFIG_GLOBAL", t.TempDir()+"/none")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// GIT_CONFIG_GLOBAL needs git 2.32; HOME and XDG cover older git.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, file := editRepo(t, issueFile("a3f9k", "open", ""))
	mustGit(t, dir, "config", "--unset", "user.name")
	r := statusIn(dir, "close", "a3f9k", "--reason", "x")
	if r.code != 1 || !strings.Contains(r.stderr, "iss: no author; set git user.name or pass --author\n") {
		t.Errorf("got %+v", r)
	}
	if got := readFile(t, file); got != issueFile("a3f9k", "open", "") {
		t.Errorf("neither status nor Comment may change: %q", got)
	}
	if r := statusIn(dir, "close", "a3f9k"); r.code != 0 {
		t.Errorf("close without --reason needs no author: %+v", r)
	}
}

func TestAlreadyDoesNotWrite(t *testing.T) {
	t.Parallel()
	// covers: STAT-5, STAT-2
	dir, file := editRepo(t, issueFile("a3f9k", "closed", ""))
	before := readFile(t, file)
	for _, args := range [][]string{{"close", "a3f9k"}, {"status", "a3f9k", "closed"}, {"close", "a3f9k", "--reason", "x", "--author", "b"}} {
		if r := statusIn(dir, args...); r.code != 0 || r.stdout != "a3f9k is already closed\n" || r.stderr != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if readFile(t, file) != before {
		t.Error("file changed")
	}
}

func TestReopenStampsReopened(t *testing.T) {
	t.Parallel()
	// covers: ST-6, STAT-3, STAT-4
	dir, file := editRepo(t, issueFile("a3f9k", "closed", ""))
	r := runEnv(Env{Args: []string{"reopen", "a3f9k"}, Dir: dir})
	if r.code != 0 || r.stdout != "a3f9k is now open\n" {
		t.Fatalf("got %+v", r)
	}
	want := issueFile("a3f9k", "open", "reopened: 2026-12-03T10:15:00Z\n")
	if got := readFile(t, file); got != want {
		t.Errorf("got %q want %q", got, want)
	}
	// a second reopen changes nothing
	if r := statusIn(dir, "reopen", "a3f9k"); r.stdout != "a3f9k is already open\n" {
		t.Errorf("got %+v", r)
	}
}

func TestStatusFromClosedStampsForEveryStatus(t *testing.T) {
	t.Parallel()
	// covers: ST-6, STAT-4
	for _, s := range []string{"in-progress", "paused", "open"} {
		dir, file := editRepo(t, issueFile("a3f9k", "closed", ""))
		if r := runEnv(Env{Args: []string{"status", "a3f9k", s}, Dir: dir}); r.code != 0 {
			t.Fatalf("%s: %+v", s, r)
		}
		if got := readFile(t, file); got != issueFile("a3f9k", s, "reopened: 2026-12-03T10:15:00Z\n") {
			t.Errorf("%s: got %q", s, got)
		}
	}
}

func TestReopenAfterClosingCommit(t *testing.T) {
	t.Parallel()
	// covers: ST-6, STAT-3, STAT-4, STAT-5, ST-5 rule 2
	dir, file := closedByCommit(t)
	if j := showIssue(t, dir, "a3f9k"); j.EffectiveStatus != "closed" || j.Status != "open" {
		t.Fatalf("setup: %+v", j)
	}
	// stored Status is already open, but reopened would change: it writes
	r := statusIn(dir, "reopen", "a3f9k")
	if r.code != 0 || r.stdout != "a3f9k is now open\n" {
		t.Fatalf("got %+v", r)
	}
	if got := readFile(t, file); !strings.Contains(got, "status: open") || !strings.Contains(got, "\nreopened: ") {
		t.Errorf("got %q", got)
	}
	if j := showIssue(t, dir, "a3f9k"); j.EffectiveStatus != "open" || j.ClosingCommit != nil || j.Reopened == nil {
		t.Errorf("after reopen: %+v", j)
	}
	if r := statusIn(dir, "reopen", "a3f9k"); r.stdout != "a3f9k is already open\n" {
		t.Errorf("second reopen: %+v", r)
	}
}

func TestStatusPausedAfterClosingCommitStamps(t *testing.T) {
	t.Parallel()
	// covers: ST-6
	dir, file := closedByCommit(t)
	if r := statusIn(dir, "status", "a3f9k", "paused"); r.code != 0 {
		t.Fatal(r)
	}
	if got := readFile(t, file); !strings.Contains(got, "status: paused") || !strings.Contains(got, "\nreopened: ") {
		t.Errorf("got %q", got)
	}
	if j := showIssue(t, dir, "a3f9k"); j.EffectiveStatus != "paused" {
		t.Errorf("%+v", j)
	}
}

func TestCloseAfterClosingCommitWritesStatus(t *testing.T) {
	t.Parallel()
	// covers: STAT-2, STAT-5
	dir, file := closedByCommit(t)
	r := statusIn(dir, "close", "a3f9k")
	if r.code != 0 || r.stdout != "a3f9k is now closed\n" {
		t.Fatalf("got %+v", r)
	}
	if got := readFile(t, file); !strings.Contains(got, "status: closed") || strings.Contains(got, "reopened") {
		t.Errorf("got %q", got)
	}
}

func TestStatusInvalidTargetFails(t *testing.T) {
	t.Parallel()
	// covers: CLI-11
	dir, _ := editRepo(t, "---\nid: a3f9k\ntitle: x\n---\n")
	if r := statusIn(dir, "close", "a3f9k"); r.code != 1 || !strings.Contains(r.stderr, "invalid Issue file") {
		t.Errorf("got %+v", r)
	}
}

func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := gitx.Run(dir, args...); err != nil {
		t.Fatal(err)
	}
}
