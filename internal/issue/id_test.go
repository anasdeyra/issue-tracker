package issue

import "testing"

func TestValidID(t *testing.T) {
	// covers: ID-1
	for s, want := range map[string]bool{
		"a3f9k": true, "2345": true, "zzzz": true, "a3f9kb": true,
		"": false, "a3f": false, "a3f0k": false, "a3f1k": false, "a3fik": false,
		"a3flk": false, "a3fok": false, "a3fuk": false, "A3F9K": false, "a3f9-": false, "a3f9é": false,
	} {
		if got := ValidID(s); got != want {
			t.Errorf("ValidID(%q) = %v, want %v", s, got, want)
		}
	}
}
