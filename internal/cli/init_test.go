package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/issue"
	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// runIn runs `iss args...` in dir through the real command table.
func runIn(dir string, args ...string) result {
	var out, errb bytes.Buffer
	code := Run(Env{Args: args, Dir: dir, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb, Version: "dev"})
	return result{code, out.String(), errb.String()}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInitFresh(t *testing.T) {
	t.Parallel()
	repo := testgit.New(t)
	r := runIn(repo.Dir, "init")
	// covers: INIT-1, INIT-2, FMT-1
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("got %+v", r)
	}
	if got := readFile(t, filepath.Join(repo.Dir, ".issues", "README.md")); got != agentReadme {
		t.Error("README is not the embedded Agent README")
	}
	if _, err := os.Stat(filepath.Join(repo.Dir, ".issues", "config.yml")); err == nil {
		t.Error("init must not create config.yml")
	}
	for _, want := range []string{"created .issues/\n", "created .issues/README.md\n", "AGENTS.md", "CLAUDE.md", ".issues/README.md"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "already initialised") {
		t.Error("a fresh run is not already initialised")
	}
	// Only the working tree changes: nothing staged, nothing committed (ENV-5).
	if s := repo.Git("diff", "--cached", "--name-only"); s != "" {
		t.Errorf("index changed: %q", s)
	}
}

func TestInitSecondRun(t *testing.T) {
	t.Parallel()
	repo := testgit.New(t)
	runIn(repo.Dir, "init")
	readme := filepath.Join(repo.Dir, ".issues", "README.md")
	const custom = "my own notes\n"
	if err := os.WriteFile(readme, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}

	r := runIn(repo.Dir, "init")
	// covers: INIT-1, INIT-2
	if r.code != 0 || r.stderr != "" || !strings.Contains(r.stdout, "already initialised") || strings.Contains(r.stdout, "created") {
		t.Errorf("got %+v", r)
	}
	if !strings.Contains(r.stdout, "AGENTS.md") {
		t.Errorf("the snippet is printed on every run:\n%s", r.stdout)
	}
	if got := readFile(t, readme); got != custom {
		t.Errorf("README was overwritten: %q", got)
	}
}

func TestInitKeepsExistingReadmeInNewDirectory(t *testing.T) {
	t.Parallel()
	// An existing .issues/ without a README gets the README only.
	repo := testgit.New(t)
	repo.Write(".issues/a3f9k-x.md", "x")
	r := runIn(repo.Dir, "init")
	// covers: INIT-1, INIT-2
	if r.code != 0 || !strings.Contains(r.stdout, "created .issues/README.md\n") || strings.Contains(r.stdout, "created .issues/\n") || strings.Contains(r.stdout, "already") {
		t.Errorf("got %+v", r)
	}
	if got := readFile(t, filepath.Join(repo.Dir, ".issues", "a3f9k-x.md")); got != "x" {
		t.Errorf("existing Issue file changed: %q", got)
	}
}

func TestInitFromSubdirectory(t *testing.T) {
	t.Parallel()
	repo := testgit.New(t)
	repo.Write("pkg/deep/f.txt", "x")
	sub := filepath.Join(repo.Dir, "pkg", "deep")
	r := runIn(sub, "init")
	// covers: CLI-3, INIT-1, CLI-5
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	if _, err := os.Stat(filepath.Join(repo.Dir, ".issues", "README.md")); err != nil {
		t.Error("README not created at the repository root")
	}
	if _, err := os.Stat(filepath.Join(sub, ".issues")); err == nil {
		t.Error(".issues created in the subdirectory")
	}
	if !strings.Contains(r.stdout, "created .issues/README.md\n") {
		t.Errorf("paths are relative to the repository root:\n%s", r.stdout)
	}
}

func TestInitOutsideRepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	r := runIn(dir, "init")
	// covers: CLI-3, CLI-4, CLI-6
	if r.code != 1 || r.stdout != "" || r.stderr != "iss: not a git repository\n" {
		t.Errorf("got %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, ".issues")); err == nil {
		t.Error(".issues created outside a repository")
	}
}

func TestInitRejectsArguments(t *testing.T) {
	t.Parallel()
	repo := testgit.New(t)
	r := runIn(repo.Dir, "init", "extra")
	// covers: CLI-6
	if r.code != 2 || !strings.Contains(r.stderr, "unexpected argument") {
		t.Errorf("got %+v", r)
	}
	if _, err := os.Stat(filepath.Join(repo.Dir, ".issues")); err == nil {
		t.Error("nothing may be created after a usage error")
	}
}

func TestInitHelp(t *testing.T) {
	t.Parallel()
	r := runIn(t.TempDir(), "help", "init")
	// covers: CLI-2
	if r.code != 0 || !strings.Contains(r.stdout, "Example:\n  iss init") {
		t.Errorf("got %+v", r)
	}
}

func TestAgentReadme(t *testing.T) {
	t.Parallel()
	lines := strings.Count(agentReadme, "\n")
	// covers: AGT-1
	if lines >= 150 {
		t.Errorf("README has %d lines, want under 150", lines)
	}
	// One check per point of AGT-1, in order.
	for i, want := range []string{
		"every `.md` file",               // 1 what an Issue is
		"in-progress",                    // 2 statuses
		"iss list --json",                // 3 finding work
		"23456789abcdefghjkmnpqrstvwxyz", // 4 ID alphabet
		"### 2026-12-03T10:15:00Z",       // 5 Comment heading
		"Closes: ",                       // 6 closing
		"reopened:",                      // 7 reopening
		"merge conflict",                 // 8 conflicts
		"iss validate",                   // 9 validate
	} {
		if !strings.Contains(agentReadme, want) {
			t.Errorf("AGT-1 point %d: README lacks %q", i+1, want)
		}
	}
	for _, want := range []string{"Closes:", "reopened", "stored", "6 characters"} {
		if !strings.Contains(agentReadme, want) {
			t.Errorf("README lacks %q", want)
		}
	}
	if strings.Contains(agentReadme, "\r") {
		t.Error("README must use LF")
	}
}

func TestAgentReadmeExampleIsValid(t *testing.T) {
	t.Parallel()
	// The complete example must be a valid Issue in the format of FMT-16.
	// covers: AGT-1, FMT-16
	_, rest, ok := strings.Cut(agentReadme, "```markdown\n---\n")
	if !ok {
		t.Fatal("README has no complete example")
	}
	example, _, _ := strings.Cut(rest, "```")
	f, err := issue.Parse("a3f9k-login-fails.md", []byte("---\n"+example))
	if err != nil {
		t.Fatal(err)
	}
	if got := issue.Validate([]*issue.File{f}); len(got) != 0 {
		t.Errorf("example has findings: %v", got)
	}
	if len(f.Comments) == 0 {
		t.Error("example should show a Comment")
	}
}
