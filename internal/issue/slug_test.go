package issue

import (
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	cases := []struct{ title, want string }{
		{"Login fails when password contains a plus sign", "login-fails-when-password-contains-a-plus-sign"},
		{"Hello, World!", "hello-world"},
		{"  Fix: login (v2)  ", "fix-login-v2"},
		{"a---b___c   d", "a-b-c-d"},
		{"UPPER 123", "upper-123"},
		{"Ünïcode Tïtle", "n-code-t-tle"},
		{"日本語のタイトル", ""},
		{"---", ""},
		{"", ""},
		{strings.Repeat("a", 60), strings.Repeat("a", 50)},
		{strings.Repeat("a", 50), strings.Repeat("a", 50)},
		{strings.Repeat("a", 49) + " bcd", strings.Repeat("a", 49)},        // cut leaves a trailing dash
		{strings.Repeat("a", 48) + " bcd", strings.Repeat("a", 48) + "-b"}, // cut inside the next word
	}
	for _, c := range cases {
		// covers: FMT-14
		if got := Slug(c.title); got != c.want {
			t.Errorf("Slug(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}
