package issue

import (
	"testing"
	"time"
)

func TestEffective(t *testing.T) {
	// covers: ST-5, ST-8
	const hash = "0123456789abcdef0123456789abcdef01234567"
	at := func(s string) *Commit {
		tm, err := time.Parse("2006-01-02T15:04:05Z", s)
		if err != nil {
			t.Fatal(err)
		}
		return &Commit{Hash: hash, Time: tm}
	}
	const closedBy = "closed by 0123456 on main"
	for _, c := range []struct {
		name       string
		stored     string
		reopened   string
		closing    *Commit
		branches   []string
		defaultBr  string
		wantStatus string
		wantReason string
	}{
		{"rule 1: closed stays closed", "closed", "", nil, nil, "main", "closed", ""},
		{"rule 1: closed with a branch", "closed", "", nil, []string{"a3f9k-x"}, "main", "closed", ""},
		{"rule 1 beats rule 2: no reason when already closed", "closed", "", at("2026-12-02T00:00:00Z"), nil, "main", "closed", ""},
		{"rule 2: closing commit, no reopened", "open", "", at("2026-12-02T00:00:00Z"), nil, "main", "closed", closedBy},
		{"rule 2: closing commit closes in-progress", "in-progress", "", at("2026-12-02T00:00:00Z"), nil, "main", "closed", closedBy},
		{"rule 2: closing commit closes paused", "paused", "", at("2026-12-02T00:00:00Z"), nil, "main", "closed", closedBy},
		{"rule 2 beats rule 3", "open", "", at("2026-12-02T00:00:00Z"), []string{"a3f9k-x"}, "main", "closed", closedBy},
		{"rule 2: closing commit newer than reopened", "open", "2026-12-01T00:00:00Z", at("2026-12-02T00:00:00Z"), nil, "main", "closed", closedBy},
		{"rule 2: closing commit one second newer", "open", "2026-12-01T00:00:00Z", at("2026-12-01T00:00:01Z"), nil, "main", "closed", closedBy},
		{"rule 2: closing commit older than reopened is ignored", "open", "2026-12-03T00:00:00Z", at("2026-12-02T00:00:00Z"), nil, "main", "open", ""},
		{"rule 2: closing commit at the reopened second is ignored", "open", "2026-12-02T00:00:00Z", at("2026-12-02T00:00:00Z"), nil, "main", "open", ""},
		{"rule 2: older closing commit, branch still counts", "open", "2026-12-03T00:00:00Z", at("2026-12-02T00:00:00Z"), []string{"a3f9k-x"}, "main", "in-progress", "branch a3f9k-x exists"},
		{"ST-8: no default branch, rule 2 never applies", "open", "", at("2026-12-02T00:00:00Z"), nil, "", "open", ""},
		{"rule 3: open with a branch", "open", "", nil, []string{"a3f9k-x", "origin/a3f9k-x"}, "main", "in-progress", "branch a3f9k-x exists"},
		{"rule 3: first branch is named", "open", "", nil, []string{"issue/a3f9k-x", "origin/a3f9k-y"}, "main", "in-progress", "branch issue/a3f9k-x exists"},
		{"rule 4: paused with a branch stays paused", "paused", "", nil, []string{"a3f9k-x"}, "main", "paused", ""},
		{"rule 4: in-progress with a branch", "in-progress", "", nil, []string{"a3f9k-x"}, "main", "in-progress", ""},
		{"rule 4: open without a branch", "open", "", nil, nil, "main", "open", ""},
		{"rule 4: in-progress without a branch", "in-progress", "", nil, nil, "main", "in-progress", ""},
		{"rule 4: paused without a branch", "paused", "", nil, nil, "main", "paused", ""},
		{"unreadable reopened counts as absent", "open", "yesterday", at("2026-12-02T00:00:00Z"), nil, "main", "closed", closedBy},
		{"reason names the default branch", "open", "", at("2026-12-02T00:00:00Z"), nil, "develop", "closed", "closed by 0123456 on develop"},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, reason := Effective(c.stored, c.reopened, c.closing, c.branches, c.defaultBr)
			if status != c.wantStatus || reason != c.wantReason {
				t.Errorf("got (%q, %q), want (%q, %q)", status, reason, c.wantStatus, c.wantReason)
			}
		})
	}
}

func TestClosingApplies(t *testing.T) {
	// covers: ST-5 rule 2, JSON-1
	tm := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	c := &Commit{Hash: "abc", Time: tm}
	for _, tc := range []struct {
		name     string
		closing  *Commit
		reopened string
		want     bool
	}{
		{"no commit", nil, "", false},
		{"no reopened", c, "", true},
		{"reopened earlier", c, "2026-12-01T00:00:00Z", true},
		{"reopened later", c, "2026-12-03T00:00:00Z", false},
		{"reopened at the same second", c, "2026-12-02T00:00:00Z", false},
	} {
		if got := ClosingApplies(tc.closing, tc.reopened); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
}

func TestNeedsReopenedStamp(t *testing.T) {
	// covers: ST-6
	for _, c := range []struct {
		before, set string
		want        bool
	}{
		{"closed", "open", true},
		{"closed", "in-progress", true},
		{"closed", "paused", true},
		{"closed", "closed", false},
		{"open", "open", false},
		{"open", "paused", false},
		{"in-progress", "open", false},
		{"paused", "closed", false},
	} {
		if got := NeedsReopenedStamp(c.before, c.set); got != c.want {
			t.Errorf("%s -> %s: got %v", c.before, c.set, got)
		}
	}
}
