package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/issue"
	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// initRepo returns a repository with a committed .issues/README.md.
func initRepo(t testing.TB) *testgit.Repo {
	t.Helper()
	repo := testgit.New(t)
	if r := runIn(repo.Dir, "init"); r.code != 0 {
		t.Fatalf("init: %+v", r)
	}
	repo.Commit("init tracker")
	return repo
}

func parseIssue(t *testing.T, path string) *issue.File {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := issue.Parse(filepath.Base(path), data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestNewWritesOneFile(t *testing.T) {
	t.Parallel()
	repo := initRepo(t)
	r := runEnv(Env{Args: []string{"new", "Login", "fails", "--label", "bug", "--assignee", "anas"}, Dir: repo.Dir, Rand: fixedRand("a3f9k")})
	// covers: NEW-2, NEW-3, NEW-4, FMT-16, CLI-5, CLI-7
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("got %+v", r)
	}
	// The generator starts at 4 characters, so the fixed source gives "a3f9".
	if r.stdout != "a3f9 .issues/a3f9-login-fails.md\n" {
		t.Fatalf("stdout %q", r.stdout)
	}
	want := "---\nid: a3f9\ntitle: Login fails\nstatus: open  # open | in-progress | paused | closed\nlabels: [bug]\nassignee: anas\ncreated: 2026-12-03T10:15:00Z\n---\n"
	if got := readFile(t, filepath.Join(repo.Dir, ".issues", "a3f9-login-fails.md")); got != want {
		t.Errorf("file:\n%s\nwant:\n%s", got, want)
	}
	// NEW-4: the only change in the tree is the one new file, untracked.
	if s := repo.Git("status", "--porcelain", "-uall"); s != "?? .issues/a3f9-login-fails.md" {
		t.Errorf("git status: %q", s)
	}
}

func TestNewFlagsAndBody(t *testing.T) {
	t.Parallel()
	repo := initRepo(t)
	bodyFile := filepath.Join(repo.Dir, "body.txt")
	if err := os.WriteFile(bodyFile, []byte("from file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		args  []string
		stdin string
		check func(t *testing.T, f *issue.File)
	}{
		{"labels repeated and comma separated, flags after title", []string{"new", "A", "title", "--label", "bug, auth", "--label=x"}, "", func(t *testing.T, f *issue.File) {
			// covers: NEW-1, CLI-1, CLI-10
			if got := f.Key("labels").Items; strings.Join(got, "|") != "bug|auth|x" {
				t.Errorf("labels %v", got)
			}
		}},
		{"body text", []string{"new", "A", "--body", "some text"}, "", func(t *testing.T, f *issue.File) {
			// covers: NEW-1
			if f.Description != "some text" {
				t.Errorf("description %q", f.Description)
			}
		}},
		{"body from stdin", []string{"new", "A", "--body-file", "-"}, "piped\ntext\n", func(t *testing.T, f *issue.File) {
			// covers: NEW-1
			if f.Description != "piped\ntext" {
				t.Errorf("description %q", f.Description)
			}
		}},
		{"body from file", []string{"new", "A", "--body-file", bodyFile}, "", func(t *testing.T, f *issue.File) {
			// covers: NEW-1
			if f.Description != "from file" {
				t.Errorf("description %q", f.Description)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runEnv(Env{Args: c.args, Dir: repo.Dir, Stdin: strings.NewReader(c.stdin)})
			if r.code != 0 || r.stderr != "" {
				t.Fatalf("got %+v", r)
			}
			path := strings.SplitN(strings.TrimSpace(r.stdout), " ", 2)[1]
			c.check(t, parseIssue(t, filepath.Join(repo.Dir, filepath.FromSlash(path))))
		})
	}
}

func TestNewUsageErrors(t *testing.T) {
	t.Parallel()
	repo := initRepo(t)
	cases := []struct {
		name string
		args []string
	}{
		{"no title", []string{"new"}},
		{"blank title", []string{"new", "  "}},
		{"line break in title", []string{"new", "two\nlines"}},
		{"carriage return in title", []string{"new", "two\rlines"}},
		{"body and body-file", []string{"new", "A", "--body", "x", "--body-file", "y"}},
		{"empty body and body-file", []string{"new", "A", "--body", "", "--body-file", "y"}},
		{"label with space", []string{"new", "A", "--label", "a b"}},
		{"assignee with line break", []string{"new", "A", "--assignee", "a\nb"}},
		{"unknown flag", []string{"new", "A", "--nope"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// covers: NEW-1, NEW-2, CLI-6
			r := runEnv(Env{Args: c.args, Dir: repo.Dir})
			if r.code != 2 || r.stdout != "" || !strings.HasPrefix(r.stderr, "iss: ") {
				t.Errorf("got %+v", r)
			}
		})
	}
	if entries, _ := os.ReadDir(filepath.Join(repo.Dir, ".issues")); len(entries) != 1 {
		t.Errorf("a usage error created a file: %v", entries)
	}
}

func TestNewNeedsTracker(t *testing.T) {
	t.Parallel()
	// covers: CLI-3
	repo := testgit.New(t)
	r := runEnv(Env{Args: []string{"new", "A"}, Dir: repo.Dir})
	if r.code != 1 || r.stderr != "iss: no .issues/ directory; run \"iss init\"\n" {
		t.Errorf("no .issues: %+v", r)
	}
	r = runEnv(Env{Args: []string{"new", "A"}, Dir: t.TempDir()})
	if r.code != 1 || r.stderr != "iss: not a git repository\n" {
		t.Errorf("no repository: %+v", r)
	}
}

func TestNewInRepositoryWithoutCommits(t *testing.T) {
	t.Parallel()
	// covers: ST-8, GIT-3
	repo := testgit.New(t)
	runIn(repo.Dir, "init")
	if r := runEnv(Env{Args: []string{"new", "A"}, Dir: repo.Dir}); r.code != 0 || r.stderr != "" {
		t.Errorf("got %+v", r)
	}
}

// newID runs `iss new` with a source that offers candidates first and returns the ID.
func newID(t *testing.T, repo *testgit.Repo, candidates ...string) string {
	t.Helper()
	r := runEnv(Env{Args: []string{"new", "T"}, Dir: repo.Dir, Rand: fixedRand(candidates...)})
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	return strings.Fields(r.stdout)[0]
}

func TestNewNeverReusesKnownIDs(t *testing.T) {
	t.Parallel()
	t.Run("working tree filename and id value", func(t *testing.T) {
		// covers: ID-2, ID-6
		repo := initRepo(t)
		repo.Write(".issues/bbbb-x.md", "---\nid: cccc\n---\n") // invalid, but both IDs are known
		if got := newID(t, repo, "bbbb", "cccc", "dddd"); got != "dddd" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("prefix of a known ID", func(t *testing.T) {
		// covers: ID-6
		repo := initRepo(t)
		repo.Write(".issues/abcde-x.md", "x")
		if got := newID(t, repo, "abcd", "fghj"); got != "fghj" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("deleted file only in history", func(t *testing.T) {
		// covers: ID-2
		repo := initRepo(t)
		repo.Write(".issues/bbbb-gone.md", "x")
		repo.Commit("add")
		repo.Git("rm", "--quiet", ".issues/bbbb-gone.md")
		repo.Commit("delete")
		if got := newID(t, repo, "bbbb", "dddd"); got != "dddd" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("file only on another branch", func(t *testing.T) {
		// covers: ID-2
		repo := initRepo(t)
		repo.Git("checkout", "--quiet", "-b", "other")
		repo.Write(".issues/bbbb-other.md", "x")
		repo.Commit("add on other")
		repo.Switch("main")
		if got := newID(t, repo, "bbbb", "dddd"); got != "dddd" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("branch named candidate-x", func(t *testing.T) {
		// covers: ID-3
		repo := initRepo(t)
		repo.Branch("issue/bbbb-x")
		if got := newID(t, repo, "bbbb", "dddd"); got != "dddd" {
			t.Errorf("got %q", got)
		}
	})
}

func TestNewExclusiveCreate(t *testing.T) {
	t.Parallel()
	// covers: ID-8
	// A directory with the candidate's file name is invisible to the known
	// IDs, so only the exclusive create can reject the candidate.
	repo := initRepo(t)
	if err := os.Mkdir(filepath.Join(repo.Dir, ".issues", "bbbb-t.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := runEnv(Env{Args: []string{"new", "T"}, Dir: repo.Dir, Rand: blockRand("bbbb", "dddd")})
	if r.code != 0 || !strings.HasPrefix(r.stdout, "dddd ") {
		t.Errorf("got %+v", r)
	}
	if st, err := os.Stat(filepath.Join(repo.Dir, ".issues", "bbbb-t.md")); err != nil || !st.IsDir() {
		t.Errorf("the existing entry was touched: %v", err)
	}
}

func TestNewGitProcessBudget(t *testing.T) {
	// covers: GIT-2
	repo := initRepo(t)
	calls := countGit(t, func() { runEnv(Env{Args: []string{"new", "T"}, Dir: repo.Dir}) })
	if len(calls) == 0 || len(calls) > 4 {
		t.Errorf("%d git processes: %q", len(calls), calls)
	}
}
