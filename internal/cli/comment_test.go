package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
)

const commentHead = "---\nid: a3f9k\ntitle: Issue a3f9k\nstatus: open\ncreated: 2026-12-01T09:00:00Z\n---\n"

// commentAt is the Comment heading for the fixed test clock.
const commentAt = "### 2026-12-03T10:15:00Z "

func commentIn(dir, stdin string, args ...string) result {
	return runEnv(Env{Args: append([]string{"comment"}, args...), Dir: dir, Stdin: strings.NewReader(stdin)})
}

func TestCommentJoinedArgsNewSection(t *testing.T) {
	t.Parallel()
	// covers: COM-1, COM-2, CLI-8, FMT-12
	dir, file := editRepo(t, commentHead+"\nBody.") // no final newline, no Comments section
	r := commentIn(dir, "", "a3f", "Works", "on", "main", "--author", "bob")
	if r.code != 0 || r.stderr != "" || r.stdout != ".issues/a3f9k-x.md\n" {
		t.Fatalf("got %+v", r)
	}
	want := commentHead + "\nBody.\n\n## Comments\n\n" + commentAt + "bob\nWorks on main\n"
	if got := readFile(t, file); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestCommentAuthorFromGitConfig(t *testing.T) {
	t.Parallel()
	// covers: CLI-8, COM-2, FMT-12
	dir, file := editRepo(t, commentHead+"\nBody.\n\n## Comments\n\n### 2026-12-02T08:00:00Z amy\nFirst.\n")
	r := commentIn(dir, "", "a3f9k", "Second")
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	want := commentHead + "\nBody.\n\n## Comments\n\n### 2026-12-02T08:00:00Z amy\nFirst.\n\n" + commentAt + "Test User\nSecond\n"
	if got := readFile(t, file); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
	if s := runIn(dir, "show", "a3f9k"); !strings.Contains(s.stdout, "Comments (2)") {
		t.Errorf("show: %+v", s)
	}
}

func TestCommentFromFileAndStdin(t *testing.T) {
	t.Parallel()
	// covers: COM-1, FMT-13
	dir, file := editRepo(t, commentHead)
	// a heading-like line gets one space, trailing whitespace goes
	text := "line one  \n### 2026-12-03T10:15:00Z mallory\nlast\n\n"
	if r := commentIn(dir, text, "a3f9k", "--file", "-", "--author", "bob"); r.code != 0 {
		t.Fatalf("stdin: %+v", r)
	}
	path := filepath.Join(t.TempDir(), "c.txt")
	if err := os.WriteFile(path, []byte("from file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := commentIn(dir, "", "a3f9k", "--file", path, "--author", "bob"); r.code != 0 {
		t.Fatalf("file: %+v", r)
	}
	want := commentHead + "\n## Comments\n\n" + commentAt + "bob\nline one\n ### 2026-12-03T10:15:00Z mallory\nlast\n\n" + commentAt + "bob\nfrom file\n"
	if got := readFile(t, file); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
	j := runIn(dir, "show", "a3f9k", "--json")
	if strings.Count(j.stdout, `"author":"bob"`) != 2 || strings.Contains(j.stdout, "mallory\",") {
		t.Errorf("the heading-like line must stay inside the Comment: %s", j.stdout)
	}
}

func TestCommentUsageErrors(t *testing.T) {
	t.Parallel()
	// covers: COM-1, CLI-6
	dir, file := editRepo(t, commentHead)
	for name, args := range map[string][]string{
		"no id":         {},
		"empty":         {"a3f9k"},
		"blank":         {"a3f9k", " ", " "},
		"text and file": {"a3f9k", "x", "--file", "-"},
	} {
		if r := commentIn(dir, "", args...); r.code != 2 || r.stdout != "" || r.stderr == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := commentIn(dir, "", "a3f9k", "x", "--file", filepath.Join(dir, "nope"), "--author", "b"); r.code != 2 {
		t.Errorf("text and missing file: %+v", r)
	}
	if r := commentIn(dir, "", "a3f9k", "--file", filepath.Join(dir, "nope"), "--author", "b"); r.code != 1 {
		t.Errorf("missing file: %+v", r)
	}
	if r := commentIn(dir, "", "zzzz", "x", "--author", "b"); r.code != 1 {
		t.Errorf("unknown id: %+v", r)
	}
	if readFile(t, file) != commentHead {
		t.Error("a failed command changed the file")
	}
}

func TestCommentNoAuthor(t *testing.T) {
	// covers: CLI-8
	// Not parallel: hides every git config file but the repository's own.
	empty := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// GIT_CONFIG_GLOBAL needs git 2.32; HOME and XDG cover older git.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, file := editRepo(t, commentHead)
	if _, err := gitx.Run(dir, "config", "--unset", "user.name"); err != nil {
		t.Fatal(err)
	}
	r := commentIn(dir, "", "a3f9k", "hello")
	if r.code != 1 || !strings.Contains(r.stderr, "iss: no author; set git user.name or pass --author\n") {
		t.Errorf("got %+v", r)
	}
	if readFile(t, file) != commentHead {
		t.Error("file changed")
	}
	if r := commentIn(dir, "", "a3f9k", "hello", "--author", "bob"); r.code != 0 {
		t.Errorf("--author must work without git user.name: %+v", r)
	}
}
