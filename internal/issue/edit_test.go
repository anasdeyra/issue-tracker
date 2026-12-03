package issue

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

var editTime = time.Date(2026, 12, 7, 8, 30, 0, 0, time.UTC)

// diffText lists what changed between two files: the lines that differ after
// dropping the common leading and trailing lines.
func diffText(before, after []byte) []byte {
	a, b := strings.Split(string(before), "\n"), strings.Split(string(after), "\n")
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	var out strings.Builder
	fmt.Fprintf(&out, "@@ line %d\n", p+1)
	for _, l := range a[p : len(a)-s] {
		out.WriteString("- " + l + "\n")
	}
	for _, l := range b[p : len(b)-s] {
		out.WriteString("+ " + l + "\n")
	}
	return []byte(out.String())
}

func mustParse(t *testing.T, b []byte) *File {
	t.Helper()
	f, err := Parse("x.md", b)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestEditGolden(t *testing.T) {
	set := func(k, v string) func(*File) ([]byte, error) {
		return func(f *File) ([]byte, error) { return SetKey(f, k, v) }
	}
	remove := func(k string) func(*File) ([]byte, error) {
		return func(f *File) ([]byte, error) { return RemoveKey(f, k) }
	}
	labels := func(l ...string) func(*File) ([]byte, error) {
		return func(f *File) ([]byte, error) { return SetLabels(f, l) }
	}
	comment := func(text string) func(*File) ([]byte, error) {
		return func(f *File) ([]byte, error) { return AppendComment(f, editTime, "agent", text) }
	}
	cases := []struct {
		name, input string
		fn          func(*File) ([]byte, error)
	}{
		// covers: FMT-17, FMT-21, FMT-22
		{"title-plain", "edit/base.md", set("title", "New title")},
		{"title-quoted", "edit/base.md", set("title", "Fix: a # b")},
		{"title-numeric", "edit/base.md", set("title", "2345")},
		{"title-block-scalar", "edit/block.md", set("title", "One line now")},
		{"title-long", "edit/base.md", set("title", strings.Repeat("word ", 40)+"end")},
		{"status-keeps-comment", "edit/base.md", set("status", "closed")},
		{"status-no-comment", "edit/block.md", set("status", "open")},
		{"assignee-replace", "edit/base.md", set("assignee", "bob smith")},
		{"id-replace", "edit/base.md", set("id", "b4m7n")},
		// covers: FMT-18
		{"reopened-add", "edit/base.md", set("reopened", "2026-12-07T08:30:00Z")},
		{"assignee-add", "edit/block.md", set("assignee", "anas")},
		{"unknown-key-add", "parse/numeric-id.md", set("component", "ui")},
		// covers: FMT-19
		{"assignee-remove", "edit/base.md", remove("assignee")},
		{"block-scalar-remove", "edit/base.md", remove("notes")},
		{"labels-block-remove", "edit/block.md", remove("labels")},
		{"missing-remove", "edit/base.md", remove("nothing")},
		// covers: FMT-20
		{"labels-replace", "edit/base.md", labels("x", "y")},
		{"labels-replace-block", "edit/block.md", labels("one")},
		{"labels-add", "parse/numeric-id.md", labels("bug", "auth")},
		{"labels-empty-removes", "edit/base.md", labels()},
		{"labels-quoted", "edit/base.md", labels("bug", "@at", "yes", "true", "[x]")},
		// covers: FMT-12, FMT-13
		{"comment-existing-section", "parse/basic.md", comment("Done.\nSecond line.")},
		{"comment-new-section", "parse/numeric-id.md", comment("First!")},
		{"comment-no-final-newline", "parse/no-comments.md", comment("Hello")},
		{"comment-heading-escaped", "parse/basic.md", comment("one  \t\n### 2026-01-01T00:00:00Z bob\nlast ")},
	}
	styles := map[string]func([]byte) []byte{
		"crlf":     crlf,
		"bom":      bom,
		"bom-crlf": func(b []byte) []byte { return bom(crlf(b)) },
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := readTestdata(t, c.input)
			f := mustParse(t, in)
			out, err := c.fn(f)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(f.Raw, in) {
				t.Fatal("edit modified the input File")
			}
			golden(t, "edit/"+c.name+".golden", diffText(in, out))
			mustParse(t, out) // the result stays readable

			// covers: FMT-4, FMT-5: the same edit on a CRLF file, with or without a
			// byte order mark, gives the same result in that style.
			for name, tf := range styles {
				got, err := c.fn(mustParse(t, tf(in)))
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if want := tf(out); !bytes.Equal(got, want) {
					t.Errorf("%s: got %q, want %q", name, got, want)
				}
			}
		})
	}
}

func TestEditOnlyKeyLinesChange(t *testing.T) {
	// covers: FMT-22
	in := readTestdata(t, "edit/base.md")
	f := mustParse(t, in)
	k := f.Key("labels")
	out, err := SetLabels(f, []string{"z"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, in[:k.start]) || !bytes.HasSuffix(out, in[k.end:]) {
		t.Fatalf("bytes outside the labels lines changed:\n%s", out)
	}
	if got := string(out[k.start : len(out)-len(in[k.end:])]); got != "labels: [z]\n" {
		t.Errorf("replaced region = %q", got)
	}
}

func TestEditValues(t *testing.T) {
	f := mustParse(t, readTestdata(t, "edit/base.md"))
	// covers: FMT-21
	out, _ := SetKey(f, "title", "Fix: a # b")
	if g, _ := mustParse(t, out).Get("title"); g != "Fix: a # b" {
		t.Errorf("title round trip = %q", g)
	}
	out, _ = SetKey(f, "title", strings.Repeat("word ", 40)+"end")
	if strings.Count(string(out), "\n") != strings.Count(string(f.Raw), "\n") {
		t.Errorf("long title was folded:\n%s", out)
	}
	out, _ = SetKey(f, "id", "2345")
	if !strings.Contains(string(out), "id: '2345'\n") && !strings.Contains(string(out), "id: \"2345\"\n") {
		t.Errorf("numeric-looking id written without quotes:\n%s", out)
	}
	if g, _ := mustParse(t, out).Get("id"); g != "2345" {
		t.Errorf("id round trip = %q", g)
	}
	out, _ = SetKey(f, "status", "in-progress")
	if !strings.Contains(string(out), "status: in-progress  # open | in-progress | paused | closed\n") {
		t.Errorf("status line:\n%s", out)
	}
}

func TestEditRejects(t *testing.T) {
	base := mustParse(t, readTestdata(t, "edit/base.md"))
	flow := mustParse(t, readTestdata(t, "parse/flow.md"))
	indented := mustParse(t, readTestdata(t, "edit/indented.md"))
	bad, _ := Parse("x.md", []byte("no frontmatter\n"))
	cases := []struct {
		name string
		fn   func() ([]byte, error)
		want string
	}{
		// covers: FMT-22 (plan risk: shapes that cannot be edited safely)
		{"flow mapping", func() ([]byte, error) { return SetKey(flow, "title", "x") }, "flow mapping"},
		{"flow remove", func() ([]byte, error) { return RemoveKey(flow, "title") }, "flow mapping"},
		{"indented", func() ([]byte, error) { return SetKey(indented, "title", "x") }, "indented"},
		{"invalid file", func() ([]byte, error) { return SetKey(bad, "title", "x") }, "invalid Issue file"},
		{"newline value", func() ([]byte, error) { return SetKey(base, "title", "a\nb") }, "single line"},
		{"bad status", func() ([]byte, error) { return SetKey(base, "status", "in progress") }, "invalid status"},
		{"bad key", func() ([]byte, error) { return SetKey(base, "a b", "x") }, "invalid key"},
		{"labels via SetKey", func() ([]byte, error) { return SetKey(base, "labels", "x") }, "SetLabels"},
		{"bad label", func() ([]byte, error) { return SetLabels(base, []string{"a b"}) }, "invalid label"},
		{"comma label", func() ([]byte, error) { return SetLabels(base, []string{"a,b"}) }, "invalid label"},
		{"comment on invalid", func() ([]byte, error) { return AppendComment(bad, editTime, "a", "x") }, "invalid Issue file"},
		{"empty author", func() ([]byte, error) { return AppendComment(base, editTime, "", "x") }, "author"},
		{"multiline author", func() ([]byte, error) { return AppendComment(base, editTime, "a\nb", "x") }, "author"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := c.fn()
			if err == nil || out != nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %q, %v; want error containing %q", out, err, c.want)
			}
		})
	}
}

func TestEditKeepsTrailingComment(t *testing.T) {
	// covers: FMT-17
	f := mustParse(t, readTestdata(t, "edit/block.md"))
	if k := f.Key("labels"); k.Comment != "  # tag list" {
		t.Fatalf("labels comment = %q", k.Comment)
	}
	out, _ := SetLabels(f, []string{"a"})
	if !strings.Contains(string(out), "labels: [a]  # tag list\n") {
		t.Errorf("comment lost:\n%s", out)
	}
}

func TestAppendCommentAddsFinalNewline(t *testing.T) {
	// covers: FMT-12
	in := readTestdata(t, "parse/no-comments.md")
	if in[len(in)-1] == '\n' {
		t.Fatal("fixture must lack a final newline")
	}
	out, _ := AppendComment(mustParse(t, in), editTime, "agent", "Hello")
	want := string(in) + "\n\n## Comments\n\n### 2026-12-07T08:30:00Z agent\nHello\n"
	if string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestAppendCommentRoundTrip(t *testing.T) {
	// covers: FMT-12, FMT-13
	f := mustParse(t, readTestdata(t, "parse/numeric-id.md"))
	out, _ := AppendComment(f, editTime, "agent", "a\n### 2026-01-01T00:00:00Z bob\nb")
	out, _ = AppendComment(mustParse(t, out), editTime.Add(time.Hour), "human", "second")
	got := mustParse(t, out)
	if len(got.Comments) != 2 {
		t.Fatalf("comments = %+v", got.Comments)
	}
	if got.Comments[0].Text != "a\n ### 2026-01-01T00:00:00Z bob\nb" || got.Comments[0].Author != "agent" || got.Comments[0].Time != "2026-12-07T08:30:00Z" {
		t.Errorf("comment 0 = %+v", got.Comments[0])
	}
	if got.Comments[1].Text != "second" || got.Comments[1].Time != "2026-12-07T09:30:00Z" {
		t.Errorf("comment 1 = %+v", got.Comments[1])
	}
	if got.Description != "Body." {
		t.Errorf("description = %q", got.Description)
	}
}
