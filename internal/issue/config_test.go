package issue

import "testing"

func TestParseConfig(t *testing.T) {
	// covers: FMT-24
	for _, c := range []struct {
		name string
		data string
		want Config
	}{
		{"empty file", "", Config{}},
		{"both keys", "default_branch: develop\nbranch_prefix: issue/\n", Config{"develop", "issue/"}},
		{"quoted", "branch_prefix: \"issue/\"\n", Config{BranchPrefix: "issue/"}},
		{"numeric looks like text", "default_branch: 2345\n", Config{DefaultBranch: "2345"}},
		{"unknown keys ignored", "colour: blue\ndefault_branch: trunk\n", Config{DefaultBranch: "trunk"}},
		{"non-scalar value ignored", "default_branch: [a, b]\nbranch_prefix: x/\n", Config{BranchPrefix: "x/"}},
		{"comment only", "# nothing\n", Config{}},
		{"not a mapping", "- a\n- b\n", Config{}},
		{"invalid yaml", "a: [\n", Config{}},
	} {
		if got := ParseConfig([]byte(c.data)); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
