package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// fixtureRepo holds five valid Issues. a3f9k and d6r8s share a created time,
// and a3f9k and a3f9m share a prefix.
func fixtureRepo(t testing.TB) *testgit.Repo {
	t.Helper()
	repo := initRepo(t)
	repo.Write(".issues/a3f9k-login-fails.md", `---
id: a3f9k
title: Login fails with plus
status: open  # open | in-progress | paused | closed
labels: [bug, auth]
assignee: anas
created: 2026-12-01T09:00:00Z
---

Steps to reproduce.

Second paragraph.

## Comments

### 2026-12-02T10:00:00Z anas
First note.

Still the first note.

### 2026-12-02T11:30:00Z bo
Second note.
`)
	repo.Write(".issues/b4m2n-add-docs.md", "---\nid: b4m2n\ntitle: Add docs\nstatus: in-progress\ncreated: 2026-12-02T09:00:00Z\n---\n")
	repo.Write(".issues/c5p7q-old-bug.md", "---\nid: c5p7q\ntitle: Old bug\nstatus: closed\nlabels: [bug]\ncreated: 2026-11-01T09:00:00Z\nreopened: 2026-11-05T09:00:00Z\n---\n")
	repo.Write(".issues/d6r8s-paused-thing.md", "---\nid: d6r8s\ntitle: Paused thing\nstatus: paused\nlabels: [v1]\nassignee: bo\ncreated: 2026-12-01T09:00:00Z\n---\n")
	repo.Write(".issues/a3f9m-other.md", "---\nid: a3f9m\ntitle: Other thing\nstatus: open\ncreated: 2026-12-02T08:00:00Z\n---\n")
	return repo
}

func TestListEmptyTracker(t *testing.T) {
	t.Parallel()
	repo := initRepo(t)
	// covers: LIST-4, LIST-5, JSON-4
	if r := runIn(repo.Dir, "list"); r.code != 0 || r.stdout != "" || r.stderr != "" {
		t.Errorf("text: %+v", r)
	}
	if r := runIn(repo.Dir, "list", "--json"); r.code != 0 || r.stdout != "[]\n" || r.stderr != "" {
		t.Errorf("json: %+v", r)
	}
}

func TestListOutput(t *testing.T) {
	t.Parallel()
	repo := fixtureRepo(t)
	cases := []struct {
		name string
		args []string
	}{
		{"default", []string{"list"}},
		{"all", []string{"list", "--all"}},
		{"status-closed", []string{"list", "--status", "closed"}},
		{"status-several", []string{"list", "--status", "open", "--status=paused,closed"}},
		{"status-and-all", []string{"list", "--status", "paused", "--all"}},
		{"label", []string{"list", "--label", "bug"}},
		{"labels-all-required", []string{"list", "--all", "--label", "bug,auth"}},
		{"assignee", []string{"list", "--assignee", "bo"}},
		{"combined", []string{"list", "--all", "--label", "bug", "--assignee", "anas", "--status", "open"}},
		{"none", []string{"list", "--assignee", "nobody"}},
		{"json-all", []string{"list", "--all", "--json"}},
		{"json-none", []string{"list", "--assignee", "nobody", "--json"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// covers: LIST-1, LIST-2, LIST-3, LIST-4, LIST-5, JSON-1, JSON-4
			r := runIn(repo.Dir, c.args...)
			if r.code != 0 || r.stderr != "" {
				t.Fatalf("got %+v", r)
			}
			golden(t, "list-"+c.name+".golden", r.stdout)
		})
	}
}

func TestListUsageErrors(t *testing.T) {
	t.Parallel()
	repo := initRepo(t)
	for _, args := range [][]string{
		{"list", "--status", "done"},
		{"list", "--status", "open,nope"},
		{"list", "extra"},
		{"list", "--nope"},
	} {
		// covers: LIST-1, CLI-6
		if r := runIn(repo.Dir, args...); r.code != 2 || r.stdout != "" || !strings.HasPrefix(r.stderr, "iss: ") {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestListSkipsInvalidFiles(t *testing.T) {
	t.Parallel()
	repo := fixtureRepo(t)
	repo.Write(".issues/e7t8v-bad.md", "no frontmatter\n")
	repo.Write(".issues/g2h3j-dup.md", "---\nid: b4m2n\ntitle: Dup\nstatus: open\ncreated: 2026-12-03T00:00:00Z\n---\n") // VAL-5 and VAL-6
	r := runIn(repo.Dir, "list", "--all", "--json")
	// covers: CLI-11, PR7
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	if strings.Contains(r.stdout, "e7t8v") || strings.Contains(r.stdout, "Dup") {
		t.Errorf("invalid file listed:\n%s", r.stdout)
	}
	for _, want := range []string{
		"iss: warning: skipping .issues/e7t8v-bad.md:1: file must start with a \"---\" line; run \"iss validate\"\n",
		"iss: warning: skipping .issues/g2h3j-dup.md:",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	// b4m2n is also named by the duplicate, so both files are skipped.
	if strings.Contains(r.stdout, `"id":"b4m2n"`) || strings.Count(r.stderr, "warning") != 3 {
		t.Errorf("stdout:\n%s\nstderr:\n%s", r.stdout, r.stderr)
	}
}

func TestListIgnoresNonIssueFiles(t *testing.T) {
	t.Parallel()
	// covers: FMT-2
	repo := fixtureRepo(t)
	repo.Write(".issues/notes.txt", "x")
	repo.Write(".issues/sub/h3j4k-x.md", "x")
	repo.Write(".issues/config.yml", "default_branch: main\n")
	r := runIn(repo.Dir, "list", "--all")
	if r.code != 0 || r.stderr != "" || strings.Count(r.stdout, "\n") != 5 {
		t.Errorf("got %+v", r)
	}
}

func TestListFromSubdirectory(t *testing.T) {
	t.Parallel()
	// covers: CLI-3
	repo := fixtureRepo(t)
	repo.Write("src/x.txt", "x")
	r := runIn(filepath.Join(repo.Dir, "src"), "list", "--json")
	if r.code != 0 || !strings.Contains(r.stdout, `"path":".issues/a3f9k-login-fails.md"`) {
		t.Errorf("got %+v", r)
	}
}
