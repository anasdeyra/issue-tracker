package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const editBase = "---\n# keep me\nid: a3f9k\ntitle: Old title  # why\nstatus: open\nlabels: [bug, auth]\nassignee: anas\nwho: me\ncreated: 2026-12-01T09:00:00Z\n---\n\nBody.\n"

func editRepo(t *testing.T, content string) (dir, file string) {
	t.Helper()
	repo := initRepo(t)
	repo.Write(".issues/a3f9k-x.md", content)
	repo.Commit("add a3f9k")
	return repo.Dir, filepath.Join(repo.Dir, ".issues", "a3f9k-x.md")
}

func TestEditFlagsByteStable(t *testing.T) {
	t.Parallel()
	// covers: EDIT-1, EDIT-3, FMT-15, FMT-17, FMT-22, FMT-23
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"title":         {[]string{"--title", "New title"}, strings.Replace(editBase, "title: Old title", "title: New title", 1)},
		"title joined":  {[]string{"--title=Fix: it"}, strings.Replace(editBase, "title: Old title", "title: 'Fix: it'", 1)},
		"assignee":      {[]string{"--assignee", "bob"}, strings.Replace(editBase, "assignee: anas", "assignee: bob", 1)},
		"assignee none": {[]string{"--assignee", ""}, strings.Replace(editBase, "assignee: anas\n", "", 1)},
		"add label":     {[]string{"--add-label", "ui,bug", "--add-label", "x"}, strings.Replace(editBase, "[bug, auth]", "[bug, auth, ui, x]", 1)},
		"remove label":  {[]string{"--remove-label", "bug"}, strings.Replace(editBase, "[bug, auth]", "[auth]", 1)},
		"remove all":    {[]string{"--remove-label", "bug,auth"}, strings.Replace(editBase, "labels: [bug, auth]\n", "", 1)},
		"no change":     {[]string{"--add-label", "bug"}, editBase},
		"all": {[]string{"--title", "T", "--assignee", "z", "--add-label", "n", "--remove-label", "auth"},
			strings.NewReplacer("title: Old title", "title: T", "assignee: anas", "assignee: z", "[bug, auth]", "[bug, n]").Replace(editBase)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, file := editRepo(t, editBase)
			r := runIn(dir, append([]string{"edit", "a3f"}, tc.args...)...)
			if r.code != 0 || r.stderr != "" || r.stdout != ".issues/a3f9k-x.md\n" {
				t.Fatalf("got %+v", r)
			}
			if got := readFile(t, file); got != tc.want {
				t.Errorf("file:\n%s\nwant:\n%s", got, tc.want)
			}
			if es, _ := filepath.Glob(filepath.Join(dir, ".issues", "*.tmp")); len(es) > 0 {
				t.Errorf("temporary files left: %v", es)
			}
		})
	}
}

func TestEditAddsMissingKeys(t *testing.T) {
	t.Parallel()
	// covers: EDIT-1, FMT-18
	dir, file := editRepo(t, issueFile("a3f9k", "open", ""))
	r := runIn(dir, "edit", "a3f9k", "--assignee", "bob", "--add-label", "ui")
	if r.code != 0 {
		t.Fatalf("got %+v", r)
	}
	want := issueFile("a3f9k", "open", "assignee: bob\nlabels: [ui]\n")
	// assignee is added before labels, each directly before the closing ---
	if got := readFile(t, file); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestEditUsageAndErrors(t *testing.T) {
	t.Parallel()
	// covers: EDIT-1, CLI-6, CLI-11
	dir, file := editRepo(t, editBase)
	for name, tc := range map[string]struct {
		args []string
		code int
	}{
		"no id":             {[]string{"edit"}, 2},
		"two ids":           {[]string{"edit", "a3f9k", "b"}, 2},
		"empty title":       {[]string{"edit", "a3f9k", "--title", " "}, 2},
		"multi-line title":  {[]string{"edit", "a3f9k", "--title", "a\nb"}, 2},
		"multi-line assign": {[]string{"edit", "a3f9k", "--assignee", "a\nb"}, 2},
		"label whitespace":  {[]string{"edit", "a3f9k", "--add-label", "a b"}, 2},
		"unknown":           {[]string{"edit", "zzzz", "--title", "x"}, 1},
	} {
		if r := runIn(dir, tc.args...); r.code != tc.code || r.stderr == "" || r.stdout != "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if readFile(t, file) != editBase {
		t.Error("a failed edit changed the file")
	}
}

func TestEditInvalidTargetFails(t *testing.T) {
	t.Parallel()
	// covers: CLI-11
	dir, file := editRepo(t, "---\nid: a3f9k\ntitle: x\n---\n") // no status, created
	r := runIn(dir, "edit", "a3f9k", "--title", "y")
	if r.code != 1 || !strings.Contains(r.stderr, "invalid Issue file") {
		t.Errorf("got %+v", r)
	}
	if readFile(t, file) != "---\nid: a3f9k\ntitle: x\n---\n" {
		t.Error("file changed")
	}
}

// editorScript writes a shell script that replaces the file given as $1.
func editorScript(t *testing.T, newContent string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("editor script needs a Unix shell")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "new.md"), []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}
	script := "cat '" + filepath.Join(dir, "new.md") + "' > \"$1\"\n"
	path := filepath.Join(dir, "ed.sh")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	return "sh '" + path + "'"
}

func TestEditEditorValid(t *testing.T) {
	t.Parallel()
	// covers: EDIT-2, CLI-9
	dir, file := editRepo(t, editBase)
	want := strings.Replace(editBase, "Body.", "Edited body.", 1)
	r := runEnv(Env{Args: []string{"edit", "a3f9k"}, Dir: dir, Getenv: func(k string) string {
		if k == "VISUAL" {
			return editorScript(t, want)
		}
		return ""
	}})
	if r.code != 0 || r.stderr != "" || r.stdout != ".issues/a3f9k-x.md\n" {
		t.Fatalf("got %+v", r)
	}
	if readFile(t, file) != want {
		t.Error("file is not what the editor wrote")
	}
}

func TestEditEditorInvalidKeepsFile(t *testing.T) {
	t.Parallel()
	// covers: EDIT-2, CLI-9
	dir, file := editRepo(t, editBase)
	bad := strings.Replace(editBase, "status: open\n", "status: nope\n", 1)
	r := runEnv(Env{Args: []string{"edit", "a3f9k"}, Dir: dir, Getenv: func(k string) string {
		if k == "EDITOR" {
			return editorScript(t, bad)
		}
		return ""
	}})
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, ".issues/a3f9k-x.md:5: error:") {
		t.Fatalf("got %+v", r)
	}
	if readFile(t, file) != bad {
		t.Error("file must stay as the editor left it")
	}
}

func TestEditEditorFails(t *testing.T) {
	t.Parallel()
	// covers: EDIT-2, CLI-9
	if runtime.GOOS == "windows" {
		t.Skip("needs a Unix shell")
	}
	dir, file := editRepo(t, editBase)
	r := runEnv(Env{Args: []string{"edit", "a3f9k"}, Dir: dir, Getenv: func(k string) string {
		if k == "VISUAL" {
			return "exit 3 #"
		}
		return ""
	}})
	if r.code != 1 || !strings.Contains(r.stderr, "editor") || readFile(t, file) != editBase {
		t.Errorf("got %+v", r)
	}
}

func TestEditorChoice(t *testing.T) {
	t.Parallel()
	// covers: CLI-9
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	def := "vi"
	if runtime.GOOS == "windows" {
		def = "notepad"
	}
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"visual first": {map[string]string{"VISUAL": "v", "EDITOR": "e"}, "v"},
		"editor":       {map[string]string{"EDITOR": "e"}, "e"},
		"default":      {nil, def},
	} {
		if got := editorString(get(tc.env)); got != tc.want {
			t.Errorf("%s: got %q", name, got)
		}
	}
	if got := editorString(nil); got != def {
		t.Errorf("nil Getenv: got %q", got)
	}
}

func TestSplitEditorWindows(t *testing.T) {
	t.Parallel()
	// covers: CLI-9
	for in, want := range map[string][]string{
		"notepad":          {"notepad"},
		"code --wait":      {"code", "--wait"},
		"  code   --wait ": {"code", "--wait"},
		`"C:\Program Files\Notepad++\notepad++.exe" -multiInst -nosession`: {`C:\Program Files\Notepad++\notepad++.exe`, "-multiInst", "-nosession"},
		`edit "a b"c d`: {"edit", "a bc", "d"},
		`""`:            {""},
		"":              nil,
	} {
		if got := splitEditor(in); strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
