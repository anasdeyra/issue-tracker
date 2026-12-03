package issue

import (
	"reflect"
	"testing"
	"time"
)

func refs(names ...string) []Ref {
	var out []Ref
	for _, n := range names {
		out = append(out, Ref{Name: n})
	}
	return out
}

func TestDefaultBranch(t *testing.T) {
	// covers: ST-1, FMT-24
	originHEAD := func(target string) Ref {
		return Ref{Name: "refs/remotes/origin/HEAD", Symref: "refs/remotes/origin/" + target}
	}
	for _, c := range []struct {
		name       string
		refs       []Ref
		configured string
		want       string
	}{
		{"config override wins", append(refs("refs/heads/main"), originHEAD("trunk")), "develop", "develop"},
		{"config override needs no ref", nil, "develop", "develop"},
		{"config is trimmed", nil, "  develop \n", "develop"},
		{"origin/HEAD target", append(refs("refs/heads/main", "refs/heads/master"), originHEAD("trunk")), "", "trunk"},
		{"origin/HEAD with a slash in the branch", []Ref{originHEAD("release/1")}, "", "release/1"},
		{"origin/HEAD that points elsewhere is ignored", []Ref{{Name: "refs/remotes/origin/HEAD", Symref: "refs/heads/x"}}, "", ""},
		{"main local", refs("refs/heads/main", "refs/heads/master"), "", "main"},
		{"main remote only", refs("refs/remotes/origin/main"), "", "main"},
		{"master fallback local", refs("refs/heads/master"), "", "master"},
		{"master fallback remote only", refs("refs/remotes/origin/master"), "", "master"},
		{"main beats master", refs("refs/heads/master", "refs/remotes/origin/main"), "", "main"},
		{"main on another remote does not count", refs("refs/remotes/upstream/main"), "", ""},
		{"no default branch", refs("refs/heads/feature"), "", ""},
		{"no refs at all", nil, "", ""},
	} {
		if got := DefaultBranch(c.refs, c.configured); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDefaultRefs(t *testing.T) {
	// covers: ST-2, ST-8
	all := refs("refs/heads/main", "refs/remotes/origin/main", "refs/remotes/upstream/main", "refs/heads/x")
	for _, c := range []struct {
		refs []Ref
		d    string
		want []string
	}{
		{all, "main", []string{"refs/heads/main", "refs/remotes/origin/main"}},
		{refs("refs/remotes/origin/main"), "main", []string{"refs/remotes/origin/main"}},
		{refs("refs/heads/main"), "main", []string{"refs/heads/main"}},
		{refs("refs/heads/other"), "main", nil},
		{all, "", nil}, // no Default Branch
	} {
		if got := DefaultRefs(c.refs, c.d); !reflect.DeepEqual(got, c.want) {
			t.Errorf("DefaultRefs(%q) = %v, want %v", c.d, got, c.want)
		}
	}
}

func TestLinkedBranches(t *testing.T) {
	// covers: ST-4
	rs := []Ref{
		{Name: "refs/heads/main"},
		{Name: "refs/heads/a3f9k"},
		{Name: "refs/heads/a3f9k-fix-login"},
		{Name: "refs/heads/issue/a3f9k-other"},
		{Name: "refs/heads/a3f9kx-not-linked"}, // longer ID, not this one
		{Name: "refs/heads/a3f9"},              // shorter ID
		{Name: "refs/heads/b2c3d-fix"},
		{Name: "refs/remotes/origin/HEAD", Symref: "refs/remotes/origin/main"},
		{Name: "refs/remotes/origin/main"},
		{Name: "refs/remotes/origin/a3f9k-fix-login"},
		{Name: "refs/remotes/origin/issue/a3f9k-zzz"},
		{Name: "refs/remotes/upstream/a3f9k"},
		{Name: "refs/remotes/upstream/HEAD", Symref: "refs/remotes/upstream/a3f9k"},
		{Name: "refs/tags/a3f9k-tag"},
	}
	// Local first, then remote, each sorted by name.
	want := []string{
		"a3f9k", "a3f9k-fix-login", "issue/a3f9k-other",
		"origin/a3f9k-fix-login", "origin/issue/a3f9k-zzz", "upstream/a3f9k",
	}
	if got := LinkedBranches("a3f9k", rs, "main"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := LinkedBranches("q9q9q", rs, "main"); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}

	// A default ref is never a Linked Branch, even when it starts with an ID.
	def := refs("refs/heads/a3f9k", "refs/remotes/origin/a3f9k", "refs/heads/a3f9k-x")
	if got := LinkedBranches("a3f9k", def, "a3f9k"); !reflect.DeepEqual(got, []string{"a3f9k-x"}) {
		t.Errorf("default refs: got %v", got)
	}
}

func TestReservedWords(t *testing.T) {
	// covers: ID-3
	rs := []Ref{
		{Name: "refs/heads/a3f9k-fix-login"},
		{Name: "refs/heads/issue/b2c3d-thing"},
		{Name: "refs/heads/b2c3d"}, // duplicate word
		{Name: "refs/remotes/origin/zzzz-1"},
		{Name: "refs/remotes/origin/feature/c4d5e"},
		{Name: "refs/heads/main"},        // "main" has an i: not an ID
		{Name: "refs/heads/ab-cd"},       // too short
		{Name: "refs/heads/fix/Login-1"}, // uppercase
		{Name: "refs/remotes/origin/HEAD", Symref: "refs/remotes/origin/main"},
		{Name: "refs/tags/q9q9q"}, // not a branch
	}
	want := []string{"a3f9k", "b2c3d", "c4d5e", "zzzz"}
	if got := ReservedWords(rs); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := ReservedWords(nil); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestClosingCommits(t *testing.T) {
	// covers: ST-3
	at := func(sec int64) time.Time { return time.Unix(sec, 0).UTC() }
	ids := []string{"a3f9k", "b2c3d", "c4d5e"}
	cands := []Commit{
		{"h1", at(100), "Fix login\n\nCloses: a3f9k, b2c3d\n"},
		{"h2", at(300), "later\n\ncloses: a3f9k"},                     // lowercase, later
		{"h3", at(200), "mid\n\nCLOSES:   c4d5e  zzzzz #12 b2c3dx\n"}, // non-ID tokens ignored
		{"h4", at(400), "Closes: a3f9kx"},                             // longer, not exact
		{"h5", at(500), "text closes: a3f9k"},                         // not at line start
		{"h6", at(600), "Closes:\n a3f9k"},                            // ID on the next line
		{"h7", at(150), "x\r\n\r\n  Closes: c4d5e\r\n"},               // indented, CRLF
		{"h8", at(700), "Closes: A3F9K, a3f9k."},                      // case-sensitive, trailing dot
		{"h9", at(300), "Closes: b2c3d"},                              // ties keep the first
	}
	got := ClosingCommits(cands, ids)
	want := map[string]Commit{
		"a3f9k": cands[1],
		"b2c3d": cands[8], // h9 at 300 beats h1 at 100
		"c4d5e": cands[2],
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}

	// An ID that nobody closes is absent; no candidates give an empty map.
	if got := ClosingCommits(cands, []string{"q9q9q"}); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if got := ClosingCommits(nil, ids); len(got) != 0 {
		t.Errorf("got %v", got)
	}

	// Equal times keep the candidate listed first.
	tie := []Commit{{"first", at(5), "Closes: a3f9k"}, {"second", at(5), "Closes: a3f9k"}}
	if got := ClosingCommits(tie, ids)["a3f9k"]; got.Hash != "first" {
		t.Errorf("tie: got %v", got)
	}
}
