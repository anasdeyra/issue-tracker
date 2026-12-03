package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// dupRepo holds two Issue files with ID g7h8; the one named two is the later.
func dupRepo(t *testing.T, twoName string) *testgit.Repo {
	t.Helper()
	repo := initRepo(t)
	repo.Write(".issues/g7h8-one.md", issueFile("g7h8", "open", ""))
	repo.Write(".issues/"+twoName, strings.Replace(issueFile("g7h8", "open", ""), "2026-12-01", "2026-12-02", 1)+"\nBody.\n")
	repo.Commit("add duplicates")
	return repo
}

func reidIn(dir string, rnd string, args ...string) result {
	return runEnv(Env{Args: append([]string{"reid"}, args...), Dir: dir, Rand: fixedRand(rnd)})
}

func dirNames(t *testing.T, dir string) string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, de := range des {
		names = append(names, de.Name())
	}
	return strings.Join(names, " ")
}

func TestReidFixesDuplicate(t *testing.T) {
	t.Parallel()
	// covers: REID-1, REID-2, REID-3, VAL-6, FMT-15
	repo := dupRepo(t, "g7h8-two.md")
	if r := runIn(repo.Dir, "validate"); r.code != 1 {
		t.Fatalf("setup: %+v", r)
	}
	r := reidIn(repo.Dir, "m4wq", ".issues/g7h8-two.md")
	if r.code != 0 || r.stderr != "" || r.stdout != "g7h8 -> m4wq .issues/m4wq-two.md\n" {
		t.Fatalf("got %+v", r)
	}
	want := strings.Replace(issueFile("g7h8", "open", ""), "id: g7h8", "id: m4wq", 1)
	want = strings.Replace(want, "2026-12-01", "2026-12-02", 1) + "\nBody.\n\n## Comments\n\n" + commentAt + "Test User\nIssue ID changed from g7h8 to m4wq.\n"
	if got := readFile(t, repo.Dir+"/.issues/m4wq-two.md"); got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if names := dirNames(t, repo.Dir+"/.issues"); names != "README.md g7h8-one.md m4wq-two.md" {
		t.Errorf("files: %s", names)
	}
	if r := runIn(repo.Dir, "validate"); r.code != 0 || !strings.Contains(r.stdout, "0 errors") {
		t.Errorf("validate after: %+v", r)
	}
}

func TestReidWithoutSlugAndPaths(t *testing.T) {
	t.Parallel()
	// covers: REID-1, REID-2
	repo := dupRepo(t, "g7h8.md")
	// relative to the current directory, here .issues itself
	r := reidIn(repo.Dir+"/.issues", "m4wq", "g7h8.md")
	if r.code != 0 || r.stdout != "g7h8 -> m4wq .issues/m4wq.md\n" {
		t.Fatalf("relative: %+v", r)
	}
	// absolute, and the other file keeps its name
	r = reidIn(repo.Dir, "n7pz", filepath.Join(repo.Dir, ".issues", "g7h8-one.md"))
	if r.code != 0 || r.stdout != "g7h8 -> n7pz .issues/n7pz-one.md\n" {
		t.Fatalf("absolute: %+v", r)
	}
}

func TestReidKeepsOldIDInKnown(t *testing.T) {
	t.Parallel()
	// covers: REID-2, ID-6
	repo := dupRepo(t, "g7h8-two.md")
	// The first draw is the old ID, which must be rejected; then m4wq.
	r := runEnv(Env{Args: []string{"reid", ".issues/g7h8-two.md"}, Dir: repo.Dir, Rand: fixedRand("g7h8", "m4wq")})
	if r.code != 0 || r.stdout != "g7h8 -> m4wq .issues/m4wq-two.md\n" {
		t.Errorf("got %+v", r)
	}
}

func TestReidRefusesOtherPaths(t *testing.T) {
	t.Parallel()
	// covers: REID-1, NFR-4
	repo := dupRepo(t, "g7h8-two.md")
	repo.Write("g7h8-out.md", issueFile("g7h8", "open", ""))
	repo.Write(".issues/sub/g7h8-sub.md", issueFile("g7h8", "open", ""))
	repo.Write(".issues/ab-x.md", issueFile("ab", "open", ""))
	repo.Write(".issues/m2n3-Bad Slug.md", issueFile("m2n3", "open", ""))
	repo.Write(".issues/m2n3-notes.txt", "x")
	before := dirNames(t, repo.Dir+"/.issues")
	for name, arg := range map[string]string{
		"repo root":      "g7h8-out.md",
		"escape":         ".issues/../g7h8-out.md",
		"subdirectory":   ".issues/sub/g7h8-sub.md",
		"README":         ".issues/README.md",
		"not md":         ".issues/m2n3-notes.txt",
		"missing":        ".issues/zzzz-none.md",
		"invalid id":     ".issues/ab-x.md",
		"invalid slug":   ".issues/m2n3-Bad Slug.md",
		"directory":      ".issues/sub",
		"outside system": filepath.Join(t.TempDir(), "g7h8.md"),
	} {
		if r := reidIn(repo.Dir, "m4wq", arg); r.code != 1 || r.stdout != "" || r.stderr == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if after := dirNames(t, repo.Dir+"/.issues"); after != before {
		t.Errorf("files changed: %s", after)
	}
	if r := runIn(repo.Dir, "reid"); r.code != 2 {
		t.Errorf("no argument: %+v", r)
	}
	if r := runIn(repo.Dir, "reid", "a", "b"); r.code != 2 {
		t.Errorf("two arguments: %+v", r)
	}
}

func TestReidNotesLinkedBranches(t *testing.T) {
	t.Parallel()
	// covers: REID-3
	repo := dupRepo(t, "g7h8-two.md")
	repo.Branch("g7h8-fix")
	r := reidIn(repo.Dir, "m4wq", ".issues/g7h8-two.md")
	want := "g7h8 -> m4wq .issues/m4wq-two.md\nLinked Branches with the old ID were not renamed: g7h8-fix\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("got %+v", r)
	}
}
