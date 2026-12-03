package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// jsonKinds names the JSON type of each v1 field (JSON-1, JSON-2). A nullable
// field lists both of its types.
var jsonKinds = map[string][]string{
	"id": {"string"}, "title": {"string"}, "status": {"string"}, "effective_status": {"string"},
	"effective_reason": {"string"}, "labels": {"array"}, "assignee": {"string", "null"},
	"created": {"string"}, "reopened": {"string", "null"}, "path": {"string"},
	"linked_branches": {"array"}, "closing_commit": {"string", "null"},
}

func jsonKind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "other"
}

func checkKinds(t *testing.T, where string, obj map[string]any, want map[string][]string) {
	t.Helper()
	for field, kinds := range want {
		v, ok := obj[field]
		if !ok {
			t.Errorf("%s: field %q was removed or renamed", where, field)
			continue
		}
		if k := jsonKind(v); !contains(kinds, k) {
			t.Errorf("%s: field %q changed type to %s, want %v", where, field, k, kinds)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Fields may be added in v1 but never renamed, removed or retyped, so this
// test pins every v1 field and type, and tolerates extra fields.
func TestJSONFieldsOnlyGrow(t *testing.T) {
	t.Parallel()
	// covers: JSON-3
	repo := initRepo(t)
	repo.Write(".issues/a3f9k-x.md", issueFile("a3f9k", "open", "labels: [bug]\nassignee: amy\nreopened: 2020-01-01T00:00:00Z\n")+"\nBody\n\n## Comments\n\n### 2026-12-02T08:00:00Z amy\nHi\n")
	repo.Write(".issues/b5m2-y.md", issueFile("b5m2", "open", ""))
	repo.Commit("add issues")
	repo.Write("fix.txt", "fix")
	repo.Commit("fix\n\nCloses: a3f9k")
	repo.Branch("a3f9k-wip")

	r := runIn(repo.Dir, "list", "--all", "--json")
	var list []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &list); err != nil || len(list) != 2 {
		t.Fatalf("list --json: %v\n%+v", err, r)
	}
	for _, obj := range list {
		checkKinds(t, "list "+obj["id"].(string), obj, jsonKinds)
	}
	if list[0]["closing_commit"] == nil && list[1]["closing_commit"] == nil || list[0]["assignee"] == nil && list[1]["assignee"] == nil {
		t.Error("the fixture must exercise both the set and the null form of the nullable fields")
	}

	r = runIn(repo.Dir, "show", "a3f9k", "--json")
	var obj map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &obj); err != nil {
		t.Fatalf("show --json: %v\n%+v", err, r)
	}
	checkKinds(t, "show", obj, jsonKinds)
	checkKinds(t, "show", obj, map[string][]string{"description": {"string"}, "comments": {"array"}})
	comments, _ := obj["comments"].([]any)
	if len(comments) != 1 {
		t.Fatalf("comments = %v", obj["comments"])
	}
	checkKinds(t, "show comment", comments[0].(map[string]any), map[string][]string{"time": {"string"}, "author": {"string"}, "text": {"string"}})
}

// Effective Status is computed on every call and only `iss sync` writes it into
// a file (ST-7).
func TestEffectiveStatusIsNeverWrittenExceptBySync(t *testing.T) {
	t.Parallel()
	// covers: ST-7
	repo := trackerRepo(t) // a3f9k, stored open
	repo.Write(".issues/b5m2-y.md", issueFile("b5m2", "open", ""))
	repo.Commit("add b5m2")
	repo.Write("fix.txt", "fix")
	repo.Commit("fix\n\nCloses: a3f9k") // a3f9k is closed by a Closing Commit
	repo.Branch("b5m2-wip")             // b5m2 is in-progress through a branch

	for _, args := range [][]string{
		{"list"}, {"list", "--all", "--json"}, {"show", "a3f9k"}, {"show", "b5m2", "--json"}, {"validate"},
		{"edit", "a3f9k", "--title", "New title"}, {"edit", "b5m2", "--add-label", "x"},
		{"comment", "a3f9k", "--author", "amy", "hello"}, {"comment", "b5m2", "--author", "amy", "hello"},
	} {
		if r := statusIn(repo.Dir, args...); r.code != 0 {
			t.Fatalf("iss %v: %+v", args, r)
		}
		for _, f := range []string{"a3f9k-x", "b5m2-y"} {
			if got := readFile(t, filepath.Join(repo.Dir, ".issues", f+".md")); !strings.Contains(got, "\nstatus: open\n") {
				t.Errorf("after iss %v, %s no longer says status: open:\n%s", args, f, got)
			}
		}
	}

	if r := statusIn(repo.Dir, "sync"); r.code != 0 || !strings.Contains(r.stdout, "a3f9k-x.md") {
		t.Fatalf("sync: %+v", r)
	}
	if got := readFile(t, filepath.Join(repo.Dir, ".issues", "a3f9k-x.md")); !strings.Contains(got, "\nstatus: closed\n") {
		t.Errorf("sync did not write closed:\n%s", got)
	}
	if got := readFile(t, filepath.Join(repo.Dir, ".issues", "b5m2-y.md")); !strings.Contains(got, "\nstatus: open\n") {
		t.Errorf("sync must never write in-progress:\n%s", got)
	}
}

// Everything a command touches arrives through Env, so concurrent runs with
// different clocks, random sources and directories do not disturb each other.
func TestRunUsesOnlyInjectedEnvironment(t *testing.T) {
	t.Parallel()
	// covers: VER-2
	for name, now := range map[string]time.Time{
		"first":  time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		"second": time.Date(2027, 6, 7, 8, 9, 10, 0, time.UTC),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := initRepo(t)
			r := runEnv(Env{
				Args:  []string{"new", "Injected", "--body-file", "-"},
				Dir:   repo.Dir,
				Stdin: strings.NewReader("from the injected stdin\n"),
				Now:   func() time.Time { return now },
				Rand:  fixedRand("k4m7"),
			})
			if r.code != 0 || r.stderr != "" || r.stdout != "k4m7 .issues/k4m7-injected.md\n" {
				t.Fatalf("got %+v", r)
			}
			got, err := os.ReadFile(filepath.Join(repo.Dir, ".issues", "k4m7-injected.md"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), "created: "+now.Format(timeLayout)+"\n") || !strings.Contains(string(got), "from the injected stdin") {
				t.Errorf("the file does not use the injected clock and stdin:\n%s", got)
			}
		})
	}
}
