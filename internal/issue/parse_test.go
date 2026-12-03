package issue

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// dump renders everything Parse found, for golden comparison.
func dump(f *File) []byte {
	type key struct {
		Key
		Bytes [2]int
	}
	out := struct {
		Name         string
		BOM, CRLF    bool
		Flow         bool
		Err          string
		Keys         []key
		Description  string
		Comments     []Comment
		CloseLine    int
		CommentsLine int
	}{Name: f.Name, BOM: f.BOM, CRLF: f.CRLF, Flow: f.Flow, Description: f.Description,
		Comments: f.Comments, CloseLine: f.closeLine, CommentsLine: f.commentsLine}
	if f.Err != nil {
		out.Err = f.Err.Error()
	}
	for _, k := range f.Keys {
		out.Keys = append(out.Keys, key{k, [2]int{k.start, k.end}})
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return append(b, '\n')
}

func crlf(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n")) }
func bom(b []byte) []byte  { return append([]byte{0xEF, 0xBB, 0xBF}, b...) }

func TestParseGolden(t *testing.T) {
	ident := func(b []byte) []byte { return b }
	cases := []struct {
		golden, input string
		transform     func([]byte) []byte
	}{
		// covers: FMT-6, FMT-8, FMT-10, FMT-11
		{"basic", "basic.md", ident},
		// covers: FMT-5
		{"basic-crlf", "basic.md", crlf},
		// covers: FMT-4
		{"basic-bom", "basic.md", bom},
		// covers: FMT-4, FMT-5
		{"basic-bom-crlf", "basic.md", func(b []byte) []byte { return bom(crlf(b)) }},
		// covers: FMT-9
		{"unknown-keys", "unknown-keys.md", ident},
		// covers: FMT-7
		{"numeric-id", "numeric-id.md", ident},
		// covers: FMT-7
		{"block-title", "block-title.md", ident},
		// covers: FMT-11
		{"comment-headings", "comment-headings.md", ident},
		{"comment-headings-crlf", "comment-headings.md", crlf},
		// covers: FMT-10
		{"no-comments", "no-comments.md", ident},
		{"flow", "flow.md", ident},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			data := c.transform(readTestdata(t, "parse/"+c.input))
			f, err := Parse(".issues/"+c.input, data)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if !bytes.Equal(f.Raw, data) {
				t.Error("Raw changed")
			}
			golden(t, "parse/"+c.golden+".golden", dump(f))
		})
	}
}

func TestParseValues(t *testing.T) {
	// covers: FMT-7
	f, err := Parse("x.md", readTestdata(t, "parse/numeric-id.md"))
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := f.Get("id"); !ok || v != "2345" {
		t.Errorf("id = %q, %v; want text 2345", v, ok)
	}
	if v, _ := f.Get("title"); v != "Quoted: title" {
		t.Errorf("title = %q", v)
	}

	// covers: FMT-7
	f, _ = Parse("x.md", readTestdata(t, "parse/block-title.md"))
	if v, _ := f.Get("title"); v != "A folded title across lines\nwith a break" {
		t.Errorf("block title = %q", v)
	}

	// covers: FMT-8
	f, _ = Parse("x.md", readTestdata(t, "parse/basic.md"))
	if k := f.Key("labels"); k == nil || k.Kind != KindSequence || strings.Join(k.Items, ",") != "bug,auth" {
		t.Errorf("labels = %+v", k)
	}
	if k := f.Key("status"); k.Comment != "  # open | in-progress | paused | closed" {
		t.Errorf("status comment = %q", k.Comment)
	}
}

func TestParseKeySpans(t *testing.T) {
	// covers: FMT-22
	f, err := Parse("x.md", readTestdata(t, "parse/unknown-keys.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Blank lines and column-0 comments between keys are not part of a span.
	want := map[string][2]int{"id": {3, 3}, "priority": {6, 6}, "estimate": {8, 10}, "labels": {11, 13}, "created": {15, 15}}
	for name, w := range want {
		k := f.Key(name)
		if k == nil || k.Line != w[0] || k.End != w[1] {
			t.Errorf("%s span = %+v, want lines %v", name, k, w)
		}
	}
	k := f.Key("estimate")
	if got := string(f.Raw[k.start:k.end]); got != "estimate:\n  hours: 3\n  size: small\n" {
		t.Errorf("estimate bytes = %q", got)
	}
}

func TestParseCommentText(t *testing.T) {
	// covers: FMT-11
	f, _ := Parse("x.md", readTestdata(t, "parse/comment-headings.md"))
	if len(f.Comments) != 2 {
		t.Fatalf("got %d comments: %+v", len(f.Comments), f.Comments)
	}
	want := "Text with a heading-like line:\n### not a comment heading\n#### 2026-12-04T09:00:00Z nobody\n ### 2026-12-04T09:00:00Z nobody"
	if f.Comments[0].Text != want || f.Comments[0].Author != "anas" {
		t.Errorf("comment 0 = %+v", f.Comments[0])
	}
	if f.Comments[1].Text != "Last." {
		t.Errorf("comment 1 = %+v", f.Comments[1])
	}
	if !strings.Contains(f.Description, "### 2026-01-01T00:00:00Z nobody") {
		t.Errorf("description = %q", f.Description)
	}
}

func TestParseErrors(t *testing.T) {
	const ok = "id: a3f9k\ntitle: t\nstatus: open\ncreated: 2026-12-03T10:15:00Z\n"
	cases := []struct {
		name, input string
		line        int
		msg         string
	}{
		// covers: VAL-1
		{"no opening", "id: a3f9k\n---\n", 1, `start with a "---"`},
		{"empty file", "", 1, `start with a "---"`},
		{"no closing", "---\n" + ok, 1, `no closing "---"`},
		// covers: VAL-2
		{"not a mapping", "---\n- a\n- b\n---\n", 2, "not a YAML mapping"},
		{"scalar", "---\njust text\n---\n", 2, "not a YAML mapping"},
		{"duplicate key", "---\nid: a3f9k\ntitle: t\nid: b4m7n\n---\n", 4, `duplicate key "id" (first on line 2)`},
		{"yaml syntax", "---\nid: a3f9k\ntitle: x\n  bad: y\n---\n", 4, "not valid YAML"},
		{"conflict start", "---\nid: a3f9k\n<<<<<<< HEAD\ntitle: a\n=======\ntitle: b\n>>>>>>> branch\n---\n", 3, "unresolved merge conflict"},
		{"conflict end only", "---\nid: a3f9k\ntitle: a\n>>>>>>> branch\n---\n", 4, "unresolved merge conflict"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, err := Parse("x.md", []byte(c.input))
			var pe *ParseError
			if f == nil || f.Err != err || err == nil {
				t.Fatalf("want error stored in File.Err, got err=%v f.Err=%v", err, f)
			}
			pe, _ = err.(*ParseError)
			if pe == nil || pe.Line != c.line || !strings.Contains(pe.Msg, c.msg) {
				t.Errorf("got %v, want line %d containing %q", err, c.line, c.msg)
			}
		})
	}
}

func TestParseEmptyFrontmatter(t *testing.T) {
	f, err := Parse("x.md", []byte("---\n---\nbody\n"))
	if err != nil || len(f.Keys) != 0 || f.Description != "body" {
		t.Errorf("got %+v, %v", f, err)
	}
}
