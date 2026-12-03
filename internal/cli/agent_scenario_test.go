package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestAgentFileOnlyLifecycle plays an Agent that has only .issues/README.md
// (as `iss init` wrote it) and follows its steps with file reads and writes
// and git commits. `iss validate` runs after every step; `iss list --all
// --json` and `iss show --json` are the test's check that the CLI agrees with
// the files, not something the Agent uses. The Agent's code below does not
// use package issue: it only does what the README says.
func TestAgentFileOnlyLifecycle(t *testing.T) {
	t.Parallel()
	// covers: AGT-1, PR5, PR6, PR7, FMT-11, FMT-16, ST-5, ST-6, VER-3
	repo := initRepo(t)
	readme := readFile(t, filepath.Join(repo.Dir, ".issues", "README.md"))
	for _, step := range []string{"## Creating an Issue without the CLI", "## Adding a Comment", "## Closing", "## Reopening"} {
		if !strings.Contains(readme, step) {
			t.Fatalf("README lacks %q", step)
		}
	}
	stamp := func() string { return time.Now().UTC().Format("2006-01-02T15:04:05Z") }
	validate := func(step string) {
		t.Helper()
		if r := runIn(repo.Dir, "validate"); r.code != 0 || r.stderr != "" || !strings.Contains(r.stdout, " 0 errors, 0 warnings\n") {
			t.Fatalf("validate after %s: %+v", step, r)
		}
	}
	validate("init")

	// Creating an Issue without the CLI: 6 characters from the alphabet, no
	// file name starting with them, the slug rule, the example's shape.
	const id, title = "k7m2xq", "Search ignores accents"
	const alphabet = "23456789abcdefghjkmnpqrstvwxyz"
	if len(id) != 6 || strings.Trim(id, alphabet) != "" {
		t.Fatal("test ID breaks the README alphabet")
	}
	if names, _ := filepath.Glob(filepath.Join(repo.Dir, ".issues", id+"*")); len(names) > 0 {
		t.Fatalf("ID taken: %v", names)
	}
	slug := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(title), "-"), "-")
	path := ".issues/" + id + "-" + slug + ".md"
	file := filepath.Join(repo.Dir, path)
	created := stamp()
	repo.Write(path, "---\nid: "+id+"\ntitle: "+title+"\nstatus: open  # open | in-progress | paused | closed\nlabels: [bug]\ncreated: "+created+"\n---\n\nSearching for \"cafe\" does not find \"café\".\n")
	repo.Commit("add issue " + id)
	validate("creating")
	checkAgainstFile(t, repo.Dir, file, 0)
	if j := showIssue(t, repo.Dir, id); j.EffectiveStatus != "open" || j.Path != path || len(j.Labels) != 1 || j.Labels[0] != "bug" {
		t.Errorf("after creating: %+v", j)
	}

	// Adding a Comment: a `## Comments` line, then the exact heading and text.
	commentTime := stamp()
	repo.Write(path, readFile(t, file)+"\n## Comments\n\n### "+commentTime+" claude\nReproduced. The query is not normalised.\n")
	repo.Commit("comment on " + id)
	validate("commenting")
	checkAgainstFile(t, repo.Dir, file, 1)
	if r := runIn(repo.Dir, "show", id, "--json"); !strings.Contains(r.stdout, `"time":"`+commentTime+`","author":"claude","text":"Reproduced. The query is not normalised."`) {
		t.Errorf("show: %+v", r)
	}

	// Closing: status: closed in the commit of the fix, with `Closes: <id>`.
	repo.Write("search.go", "package search\n")
	repo.Write(path, strings.Replace(readFile(t, file), "status: open ", "status: closed ", 1))
	repo.Commit("Normalise the search query\n\nCloses: " + id)
	validate("closing")
	checkAgainstFile(t, repo.Dir, file, 1)
	if j := showIssue(t, repo.Dir, id); j.EffectiveStatus != "closed" || j.Status != "closed" {
		t.Errorf("after closing: %+v", j)
	}

	// Reopening: status: open alone leaves the old Closing Commit in force, as
	// the README warns; adding `reopened` is what reopens.
	repo.Write(path, strings.Replace(readFile(t, file), "status: closed ", "status: open ", 1))
	repo.Commit("reopen " + id + ", first half")
	validate("setting status open")
	if j := showIssue(t, repo.Dir, id); j.EffectiveStatus != "closed" || j.Status != "open" {
		t.Errorf("status open without reopened: %+v", j)
	}
	repo.Write(path, strings.Replace(readFile(t, file), "\n---\n\nSearching", "\nreopened: "+stamp()+"\n---\n\nSearching", 1))
	repo.Commit("reopen " + id)
	validate("reopening")
	checkAgainstFile(t, repo.Dir, file, 1)
	if j := showIssue(t, repo.Dir, id); j.EffectiveStatus != "open" || j.Status != "open" || j.ClosingCommit != nil {
		t.Errorf("after reopening: %+v", j)
	}
}

// checkAgainstFile compares `iss list --all --json` with the frontmatter that
// the file itself states (a plain line scan, not iss's parser) and the number of
// Comments `iss show --json` lists with the file's.
func checkAgainstFile(t *testing.T, dir, file string, comments int) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	facts := map[string]string{}
	front, _, _ := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
	for _, line := range strings.Split(front, "\n") {
		k, v, _ := strings.Cut(line, ":")
		v, _, _ = strings.Cut(v, " #")
		facts[k] = strings.TrimSpace(v)
	}
	r := runIn(dir, "list", "--all", "--json")
	var all []issueJSON
	if err := json.Unmarshal([]byte(r.stdout), &all); err != nil || len(all) != 1 {
		t.Fatalf("list: %v %+v", err, r)
	}
	j := all[0]
	got := map[string]string{"id": j.ID, "title": j.Title, "status": j.Status, "created": j.Created}
	if j.Reopened != nil {
		got["reopened"] = *j.Reopened
	}
	for k, v := range got {
		if facts[k] != v {
			t.Errorf("%s: file says %q, list says %q", k, facts[k], v)
		}
	}
	if _, ok := facts["reopened"]; ok != (j.Reopened != nil) {
		t.Errorf("reopened: file %v, list %v", ok, j.Reopened)
	}
	if n := strings.Count(string(data), "\n### "); n != comments {
		t.Fatalf("file holds %d Comments, want %d", n, comments)
	}
	var shown showJSON
	if err := json.Unmarshal([]byte(runIn(dir, "show", j.ID, "--json").stdout), &shown); err != nil || len(shown.Comments) != comments {
		t.Errorf("show lists %d Comments (%v), file holds %d", len(shown.Comments), err, comments)
	}
}
