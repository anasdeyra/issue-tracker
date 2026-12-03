// Package testgit builds temporary git repositories for tests (VER-3).
package testgit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
)

// MergeMode is a way a host can integrate a branch.
type MergeMode int

const (
	MergeCommit MergeMode = iota // merge commit, even when a fast-forward is possible
	FastForward                  // fast-forward only
	Rebase                       // replay the branch's commits on top, then fast-forward
	Squash                       // one new commit with the branch's messages
)

// Repo is a temporary repository. Its helpers fail the test on any git error.
type Repo struct {
	t   testing.TB
	Dir string
}

// New creates a repository in t.TempDir() on branch main. Settings are local
// so the user's global git configuration cannot change a test: an identity,
// no CRLF conversion, no signing.
func New(t testing.TB) *Repo {
	t.Helper()
	r := &Repo{t: t, Dir: t.TempDir()}
	r.Git("init", "--quiet")
	r.Git("symbolic-ref", "HEAD", "refs/heads/main") // not -b: older git lacks it
	r.configure()
	return r
}

func (r *Repo) configure() {
	r.t.Helper()
	for _, kv := range [][2]string{
		{"user.name", "Test User"},
		{"user.email", "test@example.com"},
		{"core.autocrlf", "false"},
		{"init.defaultBranch", "main"},
		{"commit.gpgsign", "false"},
	} {
		r.Git("config", "--local", kv[0], kv[1])
	}
}

// Git runs git in the repository and returns stdout without its final newline.
func (r *Repo) Git(args ...string) string {
	r.t.Helper()
	out, err := gitx.Run(r.Dir, args...)
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.TrimSuffix(string(out), "\n")
}

// Write creates or replaces a file; path is relative and uses "/".
func (r *Repo) Write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.Dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// Commit stages everything, commits it (empty commits allowed) and returns the hash.
func (r *Repo) Commit(msg string) string {
	r.t.Helper()
	r.Git("add", "-A")
	r.Git("commit", "--quiet", "--allow-empty", "-m", msg)
	return r.Git("rev-parse", "HEAD")
}

// Branch creates a branch at HEAD without switching to it.
func (r *Repo) Branch(name string) {
	r.t.Helper()
	r.Git("branch", name)
}

// Switch checks out an existing branch.
func (r *Repo) Switch(name string) {
	r.t.Helper()
	r.Git("switch", "--quiet", name)
}

// Clone makes a new repository from this one, configured like New's.
func (r *Repo) Clone() *Repo {
	r.t.Helper()
	dst := filepath.Join(r.t.TempDir(), "clone")
	r.Git("-c", "core.autocrlf=false", "clone", "--quiet", r.Dir, dst)
	c := &Repo{t: r.t, Dir: dst}
	c.configure()
	return c
}

// Merge integrates branch into the current branch the way a host would. The
// branch itself is left untouched in every mode.
func (r *Repo) Merge(branch string, mode MergeMode) {
	r.t.Helper()
	switch mode {
	case MergeCommit:
		r.Git("merge", "--quiet", "--no-ff", "-m", "Merge "+branch, branch)
	case FastForward:
		r.Git("merge", "--quiet", "--ff-only", branch)
	case Rebase:
		current := r.Git("rev-parse", "--abbrev-ref", "HEAD")
		r.Git("switch", "--quiet", "--detach", branch)
		r.Git("rebase", "--quiet", "--force-rebase", current)
		tip := r.Git("rev-parse", "HEAD")
		r.Switch(current)
		r.Git("merge", "--quiet", "--ff-only", tip)
	case Squash:
		r.Git("merge", "--quiet", "--squash", branch)
		r.Git("commit", "--quiet", "--allow-empty", "--no-edit") // uses the squashed messages
	default:
		r.t.Fatalf("testgit: unknown merge mode %d", mode)
	}
}
