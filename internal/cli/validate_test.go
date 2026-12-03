package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validateRepo is an initialised repository holding the given files, keyed by
// path relative to the repository root.
func validateRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	repo := initRepo(t)
	for name, content := range files {
		repo.Write(name, content)
	}
	return repo.Dir
}

func validateOut(t *testing.T, dir string) string {
	t.Helper()
	r := runIn(dir, "validate")
	return r.stdout + "--- stderr\n" + r.stderr + "--- exit " + string(rune('0'+r.code)) + "\n"
}

func TestValidateClean(t *testing.T) {
	t.Parallel()
	// covers: VALC-2, VALC-3
	dir := validateRepo(t, map[string]string{
		".issues/a3f9k-x.md":    issueFile("a3f9k", "open", ""),
		".issues/b2c3d-y.md":    issueFile("b2c3d", "closed", "labels: [bug]\n"),
		".issues/config.yml":    "default_branch: main\n",
		".issues/notes/skip.md": "not an issue",
	})
	golden(t, "validate-clean.golden", validateOut(t, dir))
}

func TestValidateEveryRule(t *testing.T) {
	t.Parallel()
	// covers: VALC-2, VALC-3, VAL-1, VAL-2, VAL-3, VAL-4, VAL-5, VAL-6, VAL-8, VAL-9
	dir := validateRepo(t, map[string]string{
		".issues/b2c3-no-close.md":  "---\nid: b2c3\ntitle: x\n",
		".issues/c3d4-dupkey.md":    issueFile("c3d4", "open", "title: again\n"),
		".issues/d4e5-missing.md":   "---\nid: d4e5\nstatus: open\ncreated: 2026-12-01T09:00:00Z\n---\n",
		".issues/e5f6-badstatus.md": issueFile("e5f6", "done", ""),
		".issues/f6g7-mismatch.md":  issueFile("f6g8", "open", ""),
		".issues/g7h8-one.md":       issueFile("g7h8", "open", ""),
		".issues/g7h8-two.md":       strings.Replace(issueFile("g7h8", "open", ""), "2026-12-01", "2026-12-02", 1),
		".issues/m2n3-short.md":     issueFile("m2n3", "open", ""),
		".issues/m2n3x-long.md":     issueFile("m2n3x", "open", ""),
	})
	golden(t, "validate-rules.golden", validateOut(t, dir))
}

func TestValidateConflictMarkers(t *testing.T) {
	t.Parallel()
	// covers: VAL-2, VAL-9, VALC-3
	dir := validateRepo(t, map[string]string{
		".issues/a3f9k-x.md": "---\nid: a3f9k\n<<<<<<< HEAD\ntitle: ours\n=======\ntitle: theirs\n>>>>>>> other\nstatus: open\ncreated: 2026-12-01T09:00:00Z\n---\n",
	})
	golden(t, "validate-conflict.golden", validateOut(t, dir))
}

func TestValidateConfig(t *testing.T) {
	t.Parallel()
	// covers: VAL-7, VALC-1, VALC-3
	dir := validateRepo(t, map[string]string{
		".issues/a3f9k-x.md": issueFile("a3f9k", "open", ""),
		".issues/config.yml": "- not\n- a mapping\n",
	})
	golden(t, "validate-config.golden", validateOut(t, dir))
}

func TestValidateWarningsExitZero(t *testing.T) {
	t.Parallel()
	// covers: VALC-3, VAL-8
	dir := validateRepo(t, map[string]string{
		".issues/m2n3-a.md":  issueFile("m2n3", "open", ""),
		".issues/m2n3x-b.md": issueFile("m2n3x", "open", ""),
	})
	if r := runIn(dir, "validate"); r.code != 0 || !strings.HasSuffix(r.stdout, "2 files, 0 errors, 2 warnings\n") {
		t.Errorf("got %+v", r)
	}
}

func TestValidateNoTrackerAndExtraArgs(t *testing.T) {
	t.Parallel()
	// covers: CLI-3, CLI-6
	if r := runIn(t.TempDir(), "validate"); r.code != 1 || r.stderr != "iss: not a git repository\n" {
		t.Errorf("outside repo: %+v", r)
	}
	if r := runIn(validateRepo(t, nil), "validate", "x"); r.code != 2 {
		t.Errorf("extra argument: %+v", r)
	}
}

func TestValidateRunsNoGitBeyondRoot(t *testing.T) {
	// covers: VALC-1
	// Not parallel: countGit changes PATH.
	dir := validateRepo(t, map[string]string{
		".issues/a3f9k-x.md": issueFile("a3f9k", "open", ""),
		".issues/config.yml": "default_branch: main\n",
	})
	var r result
	calls := countGit(t, func() { r = runIn(dir, "validate") })
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	if len(calls) != 1 || calls[0] != "rev-parse --show-toplevel" {
		t.Errorf("git calls: %q", calls)
	}
}

func TestValidateFromSubdirectory(t *testing.T) {
	t.Parallel()
	// covers: CLI-3, CLI-5
	dir := validateRepo(t, map[string]string{".issues/a3f9k-x.md": issueFile("a3f9k", "nope", "")})
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runIn(sub, "validate"); r.code != 1 || !strings.HasPrefix(r.stdout, ".issues/a3f9k-x.md:4: error: ") {
		t.Errorf("got %+v", r)
	}
}
