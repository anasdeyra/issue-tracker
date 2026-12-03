package gitx_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

func TestRunReturnsStdout(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	// covers: GIT-1
	out, err := gitx.Run(r.Dir, "rev-parse", "--is-inside-work-tree")
	if err != nil || string(out) != "true\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestRunDoesNotUseAShell(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	const value = "a b; $(echo hi) `x` 'q' \"d\" *"
	// covers: GIT-1
	if _, err := gitx.Run(r.Dir, "config", "--local", "test.key", value); err != nil {
		t.Fatal(err)
	}
	out, err := gitx.Run(r.Dir, "config", "--get", "test.key")
	if err != nil || strings.TrimSuffix(string(out), "\n") != value {
		t.Fatalf("got %q, %v; want the value back unchanged", out, err)
	}
}

func TestRunUsesDir(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	r.Write("sub/f.txt", "x")
	// covers: GIT-1
	out, err := gitx.Run(filepath.Join(r.Dir, "sub"), "rev-parse", "--show-prefix")
	if err != nil || strings.TrimSpace(string(out)) != "sub/" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestRunErrorCarriesStderrAndExitCode(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	// covers: GIT-3
	_, err := gitx.Run(r.Dir, "rev-parse", "--verify", "no-such-ref")
	var ge *gitx.Error
	if !errors.As(err, &ge) {
		t.Fatalf("want *gitx.Error, got %T: %v", err, err)
	}
	if ge.ExitCode == 0 || ge.Stderr == "" {
		t.Errorf("exit code and stderr must be reported: %+v", ge)
	}
	if !strings.Contains(err.Error(), strings.TrimSpace(ge.Stderr)) || !strings.Contains(err.Error(), "rev-parse") {
		t.Errorf("message %q lacks the command or git's stderr", err)
	}
}

func TestRunMissingDir(t *testing.T) {
	t.Parallel()
	// covers: GIT-3 (a git that cannot start is an error too)
	if _, err := gitx.Run(filepath.Join(t.TempDir(), "gone"), "status"); err == nil {
		t.Fatal("want an error")
	}
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRootFromSubdirectory(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	r.Write("a/b/f.txt", "x")
	// covers: CLI-3
	for _, dir := range []string{r.Dir, filepath.Join(r.Dir, "a", "b")} {
		got, err := gitx.Root(dir)
		if err != nil || realPath(t, got) != realPath(t, r.Dir) {
			t.Errorf("Root(%q) = %q, %v; want %q", dir, got, err, r.Dir)
		}
	}
}

func TestRootOutsideRepository(t *testing.T) {
	t.Parallel()
	// covers: CLI-3
	_, err := gitx.Root(t.TempDir())
	if !errors.Is(err, gitx.ErrNotRepository) || err.Error() != "not a git repository" {
		t.Fatalf("got %v, want gitx.ErrNotRepository", err)
	}
}

// assertAncestor checks whether commit is reachable from HEAD.
func assertAncestor(t *testing.T, r *testgit.Repo, commit string, want bool) {
	t.Helper()
	_, err := gitx.Run(r.Dir, "merge-base", "--is-ancestor", commit, "HEAD")
	if got := err == nil; got != want {
		t.Errorf("feature tip reachable from HEAD = %v, want %v", got, want)
	}
}

func TestMergeModes(t *testing.T) {
	t.Parallel()
	const subject = "feature work"
	const closes = "Closes: a3f9k"

	tests := []struct {
		name         string
		mode         testgit.MergeMode
		mainDiverges bool // fast-forward needs main to stay behind
		check        func(t *testing.T, r *testgit.Repo, featureTip string)
	}{
		{"merge commit", testgit.MergeCommit, true, func(t *testing.T, r *testgit.Repo, featureTip string) {
			if n := len(strings.Fields(r.Git("rev-list", "--parents", "-n1", "HEAD"))); n != 3 {
				t.Errorf("HEAD has %d fields in rev-list --parents, want a commit and 2 parents", n)
			}
			assertAncestor(t, r, featureTip, true)
		}},
		{"fast-forward", testgit.FastForward, false, func(t *testing.T, r *testgit.Repo, featureTip string) {
			if head := r.Git("rev-parse", "HEAD"); head != featureTip {
				t.Errorf("HEAD %s, want the feature tip %s", head, featureTip)
			}
		}},
		{"rebase", testgit.Rebase, true, func(t *testing.T, r *testgit.Repo, featureTip string) {
			if r.Git("log", "-1", "--format=%s") != subject || len(strings.Fields(r.Git("rev-list", "--parents", "-n1", "HEAD"))) != 2 {
				t.Errorf("want one replayed commit titled %q on top of main", subject)
			}
			assertAncestor(t, r, featureTip, false)
		}},
		{"squash", testgit.Squash, true, func(t *testing.T, r *testgit.Repo, featureTip string) {
			if len(strings.Fields(r.Git("rev-list", "--parents", "-n1", "HEAD"))) != 2 {
				t.Errorf("want a single-parent squash commit")
			}
			if msg := r.Git("log", "-1", "--format=%B"); !strings.Contains(msg, closes) {
				t.Errorf("squash message %q lost the %q line", msg, closes)
			}
			assertAncestor(t, r, featureTip, false)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// covers: VER-3
			r := testgit.New(t)
			r.Write("base.txt", "base\n")
			r.Commit("base")
			r.Branch("feature")
			r.Switch("feature")
			r.Write("feature.txt", "feature\n")
			featureTip := r.Commit(subject + "\n\n" + closes)
			r.Switch("main")
			if tt.mainDiverges {
				r.Write("main.txt", "main\n")
				r.Commit("main work")
			}

			r.Merge("feature", tt.mode)

			if got := r.Git("rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
				t.Errorf("on branch %q, want main", got)
			}
			if got, err := os.ReadFile(filepath.Join(r.Dir, "feature.txt")); err != nil || string(got) != "feature\n" {
				t.Errorf("feature.txt = %q, %v", got, err)
			}
			if tt.mainDiverges {
				if _, err := os.Stat(filepath.Join(r.Dir, "main.txt")); err != nil {
					t.Errorf("main.txt lost: %v", err)
				}
			}
			if st := r.Git("status", "--porcelain"); st != "" {
				t.Errorf("working tree not clean: %q", st)
			}
			if got := r.Git("rev-parse", "feature"); got != featureTip {
				t.Errorf("feature branch moved to %s, want %s", got, featureTip)
			}
			tt.check(t, r, featureTip)
		})
	}
}

func TestClone(t *testing.T) {
	t.Parallel()
	r := testgit.New(t)
	r.Write("f.txt", "x\n")
	r.Commit("first")

	c := r.Clone()
	if c.Dir == r.Dir {
		t.Fatal("clone shares the directory")
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "f.txt")); err != nil {
		t.Fatal(err)
	}
	// The clone is configured like New's repository, so it can commit at once.
	c.Write("g.txt", "y\n")
	c.Commit("second")
	if got := c.Git("log", "-1", "--format=%s"); got != "second" {
		t.Errorf("clone head %q", got)
	}
	if got := r.Git("log", "-1", "--format=%s"); got != "first" {
		t.Errorf("original changed: %q", got)
	}
	if got := c.Git("config", "--get", "remote.origin.url"); got == "" {
		t.Error("clone has no origin")
	}
}
