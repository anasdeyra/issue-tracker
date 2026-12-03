package issue

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRenderNewExact(t *testing.T) {
	// covers: FMT-16
	got, err := RenderNew(New{
		ID: "a3f9k", Title: "Login fails when password contains a plus sign",
		Labels: []string{"bug", "auth"}, Assignee: "anas",
		Body:    "Body text, ending with a newline.\n",
		Created: time.Date(2026, 12, 3, 10, 15, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `---
id: a3f9k
title: Login fails when password contains a plus sign
status: open  # open | in-progress | paused | closed
labels: [bug, auth]
assignee: anas
created: 2026-12-03T10:15:00Z
---

Body text, ending with a newline.
`
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderNewVariants(t *testing.T) {
	created := time.Date(2026, 12, 3, 10, 15, 0, 0, time.UTC)
	cases := []struct {
		name string
		n    New
		file string
	}{
		{"minimal", New{ID: "a3f9k", Title: "T", Created: created}, "render/minimal"},
		{"quoted-title", New{ID: "a3f9k", Title: "Fix: a # b", Assignee: "ann: b", Created: created}, "render/quoted"},
		{"body-no-newline-crlf", New{ID: "a3f9k", Title: "T", Body: "one\r\ntwo", Created: created.In(time.FixedZone("x", 3600))}, "render/body"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// covers: FMT-16, FMT-21
			got, err := RenderNew(c.n)
			if err != nil {
				t.Fatal(err)
			}
			golden(t, c.file+".golden", got)
			if strings.Contains(string(got), "\r") {
				t.Error("new file has CR; new files use LF (FMT-5)")
			}
			f, err := Parse(".issues/a3f9k.md", got)
			if err != nil {
				t.Fatal(err)
			}
			if fs := Validate([]*File{f}); len(fs) != 0 {
				t.Errorf("findings: %v", fs)
			}
			if v, _ := f.Get("title"); v != c.n.Title {
				t.Errorf("title = %q", v)
			}
			if v, _ := f.Get("created"); v != "2026-12-03T10:15:00Z" {
				t.Errorf("created = %q", v)
			}
		})
	}
}

func TestRenderNewRejects(t *testing.T) {
	created := time.Now()
	for name, n := range map[string]New{
		"bad id":         {ID: "a3f0k", Title: "T", Created: created},
		"empty title":    {ID: "a3f9k", Title: "  ", Created: created},
		"title newline":  {ID: "a3f9k", Title: "a\nb", Created: created},
		"bad label":      {ID: "a3f9k", Title: "T", Labels: []string{"a b"}, Created: created},
		"assignee lines": {ID: "a3f9k", Title: "T", Assignee: "a\nb", Created: created},
	} {
		if out, err := RenderNew(n); err == nil {
			t.Errorf("%s: want error, got %q", name, out)
		}
	}
}

func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "a3f9k-x.md")
	names := func() []string {
		es, _ := os.ReadDir(dir)
		var n []string
		for _, e := range es {
			n = append(n, e.Name())
		}
		return n
	}

	// covers: FMT-23
	if err := WriteAtomic(target, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(target, []byte("two")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "two" {
		t.Errorf("content = %q", b)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(target); st.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, want kept 0600", st.Mode().Perm())
		}
	}
	if n := names(); len(n) != 1 {
		t.Errorf("leftover files: %v", n)
	}

	// covers: NFR-3: a failed write leaves no temporary file.
	if err := os.Mkdir(filepath.Join(dir, "adir.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(filepath.Join(dir, "adir.md"), []byte("x")); err == nil {
		t.Error("renaming over a directory should fail")
	}
	if n := names(); len(n) != 2 {
		t.Errorf("temporary file left behind: %v", n)
	}
	if err := WriteAtomic(filepath.Join(dir, "missing", "x.md"), []byte("x")); err == nil {
		t.Error("missing directory should fail")
	}
}
