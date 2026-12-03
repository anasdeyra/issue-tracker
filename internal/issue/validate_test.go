package issue

import (
	"fmt"
	"strings"
	"testing"
)

// issueFile builds a file named .issues/<name> whose frontmatter is the given
// lines.
func issueFile(t *testing.T, name string, lines ...string) *File {
	t.Helper()
	f, _ := Parse(".issues/"+name, []byte("---\n"+strings.Join(lines, "\n")+"\n---\n"))
	return f
}

const (
	okID      = "id: a3f9k"
	okTitle   = "title: A title"
	okStatus  = "status: open"
	okCreated = "created: 2026-12-03T10:15:00Z"
)

func wantFindings(t *testing.T, got []Finding, want ...string) {
	t.Helper()
	var g []string
	for _, f := range got {
		g = append(g, fmt.Sprintf("%s:%d:%s:%s", f.Path, f.Line, f.Kind, f.Message))
	}
	if len(g) != len(want) {
		t.Fatalf("got %d findings, want %d:\n%s", len(g), len(want), strings.Join(g, "\n"))
	}
	for i := range want {
		if !strings.HasPrefix(g[i], want[i]) {
			t.Errorf("finding %d = %q, want prefix %q", i, g[i], want[i])
		}
	}
}

func TestValidateValidFile(t *testing.T) {
	f, err := Parse(".issues/a3f9k-login.md", readTestdata(t, "parse/basic.md"))
	if err != nil {
		t.Fatal(err)
	}
	// covers: VAL-1, VAL-2, VAL-3, VAL-4, VAL-5
	wantFindings(t, Validate([]*File{f}))
}

func TestValidateParseErrors(t *testing.T) {
	cases := []struct{ name, input, want string }{
		// covers: VAL-1, VAL-9
		{"no opening", "id: a3f9k\n---\n", ".issues/a3f9k.md:1:error:file must start"},
		{"no closing", "---\n" + okID + "\n", ".issues/a3f9k.md:1:error:frontmatter has no closing"},
		// covers: VAL-2, VAL-9
		{"not a mapping", "---\n- a\n---\n", ".issues/a3f9k.md:2:error:frontmatter is not a YAML mapping"},
		{"duplicate key", "---\n" + okID + "\n" + okTitle + "\n" + okID + "\n---\n", ".issues/a3f9k.md:4:error:duplicate key"},
		{"merge conflict", "---\n" + okID + "\n<<<<<<< HEAD\n" + okTitle + "\n=======\ntitle: B\n>>>>>>> x\n---\n", ".issues/a3f9k.md:3:error:file has an unresolved merge conflict"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, _ := Parse(".issues/a3f9k.md", []byte(c.input))
			wantFindings(t, Validate([]*File{f}), c.want)
		})
	}
}

func TestValidateRequiredKeys(t *testing.T) {
	// covers: VAL-3, VAL-9
	f := issueFile(t, "a3f9k.md", okID, okStatus, okCreated)
	wantFindings(t, Validate([]*File{f}), `.issues/a3f9k.md:1:error:required key "title" is missing`)

	f = issueFile(t, "a3f9k.md", okID, "title:", okStatus, okCreated)
	wantFindings(t, Validate([]*File{f}), `.issues/a3f9k.md:3:error:required key "title" is empty`)

	f = issueFile(t, "a3f9k.md", okID, `title: "   "`, okStatus, okCreated)
	wantFindings(t, Validate([]*File{f}), `.issues/a3f9k.md:3:error:required key "title" is empty`)

	f = issueFile(t, "a3f9k.md", "id:", okTitle, okStatus, okCreated)
	wantFindings(t, Validate([]*File{f}), `.issues/a3f9k.md:2:error:required key "id" is empty`)

	f = issueFile(t, "a3f9k.md")
	got := Validate([]*File{f})
	if len(got) != 4 {
		t.Errorf("empty frontmatter: got %v, want 4 missing keys", got)
	}
}

func TestValidateKeyValues(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{"id grammar", []string{"id: a3f0k", okTitle, okStatus, okCreated}, `.issues/a3f0k.md:2:error:id "a3f0k" is not a valid Issue ID`},
		{"id too short", []string{"id: a3f", okTitle, okStatus, okCreated}, `.issues/a3f.md:2:error:id "a3f" is not a valid`},
		{"id list", []string{"id: [a3f9k]", okTitle, okStatus, okCreated}, `.issues/a3f9k.md:2:error:"id" must be a single value`},
		{"title two lines", []string{okID, "title: |", "  one", "  two", okStatus, okCreated}, `.issues/a3f9k.md:3:error:"title" must be a single line`},
		{"status value", []string{okID, okTitle, "status: done", okCreated}, `.issues/a3f9k.md:4:error:status "done" must be one of`},
		{"status case", []string{okID, okTitle, "status: Open", okCreated}, `.issues/a3f9k.md:4:error:status "Open"`},
		{"created format", []string{okID, okTitle, okStatus, "created: 2026-12-03"}, `.issues/a3f9k.md:5:error:created "2026-12-03" must be a UTC time`},
		{"created offset", []string{okID, okTitle, okStatus, "created: 2026-12-03T10:15:00+01:00"}, `.issues/a3f9k.md:5:error:created`},
		{"created range", []string{okID, okTitle, okStatus, "created: 2026-13-03T10:15:00Z"}, `.issues/a3f9k.md:5:error:created`},
		{"reopened format", []string{okID, okTitle, okStatus, okCreated, "reopened: yesterday"}, `.issues/a3f9k.md:6:error:reopened "yesterday"`},
		{"labels scalar", []string{okID, okTitle, okStatus, okCreated, "labels: bug"}, `.issues/a3f9k.md:6:error:"labels" must be a list`},
		{"label whitespace", []string{okID, okTitle, okStatus, okCreated, `labels: ["a b"]`}, `.issues/a3f9k.md:6:error:label "a b"`},
		{"label comma", []string{okID, okTitle, okStatus, okCreated, `labels: ["a,b"]`}, `.issues/a3f9k.md:6:error:label "a,b"`},
		{"label empty", []string{okID, okTitle, okStatus, okCreated, `labels: [""]`}, `.issues/a3f9k.md:6:error:label ""`},
		{"label nested", []string{okID, okTitle, okStatus, okCreated, "labels: [[a]]"}, `.issues/a3f9k.md:6:error:each label must be plain text`},
		{"assignee two lines", []string{okID, okTitle, okStatus, okCreated, "assignee: |", "  a", "  b"}, `.issues/a3f9k.md:6:error:"assignee" must be a single line`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// covers: VAL-4, VAL-9
			name := "a3f9k.md"
			if strings.HasPrefix(c.name, "id ") && c.name != "id list" {
				name = strings.TrimPrefix(strings.SplitN(c.want, ":", 2)[0], ".issues/")
			}
			wantFindings(t, Validate([]*File{issueFile(t, name, c.lines...)}), c.want)
		})
	}

	// covers: VAL-4
	ok := issueFile(t, "a3f9k.md", okID, okTitle, okStatus, okCreated, "labels: [bug, auth]", "assignee: anas", "reopened: 2026-12-04T00:00:00Z", "extra: [anything]")
	wantFindings(t, Validate([]*File{ok}))
	for _, empty := range []string{"labels:", "labels: []"} {
		wantFindings(t, Validate([]*File{issueFile(t, "a3f9k.md", okID, okTitle, okStatus, okCreated, empty)}))
	}
}

func TestValidateFilenameID(t *testing.T) {
	// covers: FMT-3, VAL-5, VAL-9
	f := issueFile(t, "b4m7n-other.md", okID, okTitle, okStatus, okCreated)
	wantFindings(t, Validate([]*File{f}), `.issues/b4m7n-other.md:2:error:filename ID "b4m7n" does not match id "a3f9k"`)

	for name, want := range map[string]string{"a3f9k.md": "a3f9k", "a3f9k-x-y.md": "a3f9k", ".issues/a3f9k-x.md": "a3f9k"} {
		if got := FilenameID(name); got != want {
			t.Errorf("FilenameID(%q) = %q, want %q", name, got, want)
		}
	}
	wantFindings(t, Validate([]*File{issueFile(t, "a3f9k.md", okID, okTitle, okStatus, okCreated), issueFile(t, "m4m4m-x-y.md", "id: m4m4m", okTitle, okStatus, okCreated)}))
}

func TestValidateDuplicateIDs(t *testing.T) {
	// covers: VAL-6, VAL-9
	a := issueFile(t, "a3f9k-first.md", okID, okTitle, okStatus, okCreated)
	b := issueFile(t, "a3f9k-second.md", "title: B", okID, okStatus, "created: 2026-12-05T10:15:00Z")
	c := issueFile(t, "z9z9z.md", "id: z9z9z", okTitle, okStatus, okCreated)
	got := Validate([]*File{b, c, a})
	wantFindings(t, got,
		`.issues/a3f9k-first.md:2:error:id "a3f9k" is also used by .issues/a3f9k-second.md; run "iss reid .issues/a3f9k-second.md" on the Issue created last`,
		`.issues/a3f9k-second.md:3:error:id "a3f9k" is also used by .issues/a3f9k-first.md; run "iss reid .issues/a3f9k-second.md"`,
	)

	// equal created times: the later path is recommended
	d := issueFile(t, "a3f9k-aaa.md", okID, okTitle, okStatus, okCreated)
	e := issueFile(t, "a3f9k-bbb.md", okID, okTitle, okStatus, okCreated)
	got = Validate([]*File{d, e})
	if !strings.Contains(got[0].Message, `iss reid .issues/a3f9k-bbb.md`) {
		t.Errorf("tie: %v", got[0])
	}
	// three files name both others
	f := issueFile(t, "a3f9k-ccc.md", okID, okTitle, okStatus, okCreated)
	got = Validate([]*File{d, e, f})
	if len(got) != 3 || !strings.Contains(got[0].Message, "a3f9k-bbb.md, .issues/a3f9k-ccc.md") {
		t.Errorf("three: %v", got)
	}
}

func TestValidatePrefixWarning(t *testing.T) {
	// covers: VAL-8, VAL-9
	short := issueFile(t, "a3f9.md", "id: a3f9", okTitle, okStatus, okCreated)
	long := issueFile(t, "a3f9k.md", okID, okTitle, okStatus, okCreated)
	other := issueFile(t, "b4m7n.md", "id: b4m7n", okTitle, okStatus, okCreated)
	wantFindings(t, Validate([]*File{long, other, short}),
		`.issues/a3f9.md:2:warning:id "a3f9" is a prefix of id "a3f9k"`,
		`.issues/a3f9k.md:2:warning:id "a3f9k" starts with id "a3f9"`,
	)
}

func TestValidateSorted(t *testing.T) {
	// covers: VAL-9
	b := issueFile(t, "b4m7n.md", "id: b4m7n", okTitle, "status: bad", "created: bad")
	a := issueFile(t, "a3f9k.md", okID, okTitle, okStatus)
	wantFindings(t, Validate([]*File{b, a}),
		`.issues/a3f9k.md:1:error:required key "created"`,
		`.issues/b4m7n.md:4:error:status "bad"`,
		`.issues/b4m7n.md:5:error:created "bad"`,
	)
}

func TestValidateConfig(t *testing.T) {
	const p = ".issues/config.yml"
	for name, c := range map[string]struct {
		data string
		want []string
	}{
		"mapping":  {"default_branch: main\nbranch_prefix: issue/\nunknown: 1\n", nil},
		"empty":    {"", nil},
		"comments": {"# nothing yet\n", nil},
		"scalar":   {"main\n", []string{p + ":1:error:config must be a YAML mapping"}},
		"sequence": {"# c\n- a\n- b\n", []string{p + ":2:error:config must be a YAML mapping"}},
		"syntax":   {"a: b\n  c: d\n", []string{p + ":2:error:config is not valid YAML"}},
	} {
		t.Run(name, func(t *testing.T) {
			// covers: VAL-7, VAL-9
			wantFindings(t, ValidateConfig(p, []byte(c.data)), c.want...)
		})
	}
}
