package testgit

import (
	"path/filepath"
	"strings"
	"testing"
)

// The fixture is cheap enough to build in an ordinary test run: git does the
// work in one fast-import process.
func TestNFR1Fixture(t *testing.T) {
	// covers: NFR-1 (reference fixture)
	r := NFR1Fixture(t)

	count := func(args ...string) int {
		out := r.Git(args...)
		if out == "" {
			return 0
		}
		return len(strings.Split(out, "\n"))
	}
	if got := count("rev-list", "main"); got != 10000 {
		t.Errorf("commits on main = %d, want 10000", got)
	}
	if got := count("log", "main", "-i", "-E", "--grep=^[[:space:]]*closes:", "--format=%H"); got != 500 {
		t.Errorf("Closing Commits = %d, want 500", got)
	}
	if got := count("for-each-ref", "refs/heads"); got != 100 {
		t.Errorf("local branches = %d, want 100", got)
	}
	if got := count("for-each-ref", "refs/remotes/origin"); got != 101 { // 100 branches and origin/HEAD
		t.Errorf("remote-tracking refs = %d, want 101", got)
	}
	if got := count("log", "--all", "--no-renames", "--diff-filter=A", "--name-only", "--format=", "--", ".issues/"); got != 2000 {
		t.Errorf("Issue files added over history = %d, want 2000", got)
	}
	files, err := filepath.Glob(filepath.Join(r.Dir, ".issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1000 {
		t.Errorf("Issues in the working tree = %d, want 1000", len(files))
	}
	if out := r.Git("status", "--porcelain"); out != "" {
		t.Errorf("working tree is not clean:\n%s", out)
	}
	linked := 0
	for _, name := range strings.Split(r.Git("for-each-ref", "--format=%(refname:short)", "refs/heads", "refs/remotes/origin"), "\n") {
		if strings.Contains(name, "-work") {
			linked++
		}
	}
	if linked != 50 {
		t.Errorf("Linked Branches = %d, want 50", linked)
	}
}
