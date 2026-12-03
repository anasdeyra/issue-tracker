package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShow(t *testing.T) {
	t.Parallel()
	repo := fixtureRepo(t)
	cases := []struct {
		name string
		args []string
	}{
		{"full", []string{"show", "a3f9k"}},
		{"json-full", []string{"show", "a3f9k", "--json"}},
		{"minimal", []string{"show", "b4m2n"}},
		{"reopened-by-prefix", []string{"show", "C5P"}},
		{"json-minimal", []string{"show", "b4m2n", "--json"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// covers: SHOW-1, SHOW-2, JSON-1, JSON-2, ID-10
			r := runIn(repo.Dir, c.args...)
			if r.code != 0 || r.stderr != "" {
				t.Fatalf("got %+v", r)
			}
			golden(t, "show-"+c.name+".golden", r.stdout)
		})
	}
}

func TestShowJSONIsValid(t *testing.T) {
	t.Parallel()
	// covers: SHOW-2, JSON-1, JSON-2, JSON-4
	repo := fixtureRepo(t)
	r := runIn(repo.Dir, "show", "a3f9k", "--json")
	var got struct {
		ID, Status, Path, Description string
		EffectiveStatus               string `json:"effective_status"`
		EffectiveReason               string `json:"effective_reason"`
		Labels                        []string
		Assignee                      *string
		Reopened                      *string
		LinkedBranches                []string `json:"linked_branches"`
		ClosingCommit                 *string  `json:"closing_commit"`
		Comments                      []struct{ Time, Author, Text string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("%v\n%s", err, r.stdout)
	}
	if got.ID != "a3f9k" || got.EffectiveStatus != "open" || got.Assignee == nil || *got.Assignee != "anas" ||
		got.Reopened != nil || got.ClosingCommit != nil || got.LinkedBranches == nil || len(got.LinkedBranches) != 0 ||
		len(got.Labels) != 2 || len(got.Comments) != 2 || got.Comments[0].Text != "First note.\n\nStill the first note." ||
		got.Description != "Steps to reproduce.\n\nSecond paragraph." {
		t.Errorf("got %+v", got)
	}
}

func TestShowErrors(t *testing.T) {
	t.Parallel()
	repo := fixtureRepo(t)
	repo.Write(".issues/e7t8v-bad.md", "no frontmatter\n")
	cases := []struct {
		name       string
		args       []string
		code       int
		stderrWant string
	}{
		{"unknown", []string{"show", "zzzz"}, 1, "iss: no Issue matches \"zzzz\"\n"},
		{"ambiguous", []string{"show", "a3f9"}, 1, "iss: \"a3f9\" is ambiguous:\n  a3f9k  Login fails with plus\n  a3f9m  Other thing\n"},
		{"invalid file", []string{"show", "e7t8v"}, 1, "iss: cannot use an invalid Issue file: .issues/e7t8v-bad.md:1:"},
		{"no argument", []string{"show"}, 2, "iss: "},
		{"two arguments", []string{"show", "a3f9k", "b4m2n"}, 2, "iss: "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// covers: ID-10, ID-11, CLI-6, CLI-11, JSON-4
			r := runIn(repo.Dir, c.args...)
			if r.code != c.code || r.stdout != "" || !strings.HasPrefix(r.stderr, c.stderrWant) {
				t.Errorf("got %+v", r)
			}
		})
	}
}

func TestShowAmbiguousListsTenAtMost(t *testing.T) {
	t.Parallel()
	// covers: ID-11
	repo := initRepo(t)
	for _, c := range "23456789abc" { // eleven IDs sharing a prefix
		id := "zzz" + string(c)
		repo.Write(".issues/"+id+"-x.md", "---\nid: "+id+"\ntitle: T "+id+"\nstatus: open\ncreated: 2026-12-01T09:00:00Z\n---\n")
	}
	r := runIn(repo.Dir, "show", "zzz")
	if r.code != 1 || strings.Count(r.stderr, "\n  zzz") != 10 || !strings.Contains(r.stderr, "T zzz2") || strings.Contains(r.stderr, "zzzc") {
		t.Errorf("got %+v", r)
	}
}

func TestListAndShowGitProcessBudget(t *testing.T) {
	// covers: GIT-2
	repo := fixtureRepo(t)
	for _, args := range [][]string{{"list"}, {"show", "a3f9k"}} {
		calls := countGit(t, func() { runIn(repo.Dir, args...) })
		if len(calls) == 0 || len(calls) > 5 {
			t.Errorf("%v: %d git processes: %q", args, len(calls), calls)
		}
	}
}
