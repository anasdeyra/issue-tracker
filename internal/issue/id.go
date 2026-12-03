package issue

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
)

// idAlphabet has 30 characters: no 0, 1, i, l, o or u (ID-1).
const idAlphabet = "23456789abcdefghjkmnpqrstvwxyz"

// maxRejections is how many candidates in a row may be rejected before the
// length grows (ID-7).
const maxRejections = 20

// ValidID reports whether s matches the ID grammar (ID-1): at least four
// characters from the ID alphabet.
func ValidID(s string) bool {
	if len(s) < 4 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isIDChar(s[i]) {
			return false
		}
	}
	return true
}

func isIDChar(c byte) bool {
	for i := 0; i < len(idAlphabet); i++ {
		if idAlphabet[i] == c {
			return true
		}
	}
	return false
}

// Length is the ID length for n known IDs (ID-4): the smallest L of at least 4
// with 30^L >= 1000 * max(n, 100).
func Length(n int) int {
	need := 1000 * int64(max(n, 100))
	l, pow := 4, int64(30*30*30*30)
	for pow < need {
		l++
		pow *= 30
	}
	return l
}

// Generate draws a new ID from r (ID-4 to ID-7). known is the set K and
// reserved the set R, both as returned by SortIDs: sorted, distinct and valid.
// Only K counts towards the length. Preparing them once keeps each call to a
// few binary searches. r must be a secure source in production.
// shortcut: panics when r fails, because the signature has no error and a
// secure source does not fail in practice; return an error if r can be a file or pipe.
func Generate(r io.Reader, known, reserved []string) string {
	d := &drawer{r: r}
	for l := Length(len(known)); ; l++ {
		for i := 0; i < maxRejections; i++ {
			if c := d.id(l); !clashes(known, c) && !clashes(reserved, c) {
				return c
			}
		}
	}
}

// SortIDs returns the distinct values of s that match ID-1, sorted. It is the
// form Generate wants. s is not changed.
func SortIDs(s []string) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		if ValidID(x) {
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// clashes reports whether c equals, is a prefix of, or has as a prefix any ID
// in the sorted set (ID-6). Each check is a binary search.
func clashes(sorted []string, c string) bool {
	// Strings that start with c are contiguous from the first one >= c.
	if i := sort.SearchStrings(sorted, c); i < len(sorted) && strings.HasPrefix(sorted[i], c) {
		return true
	}
	// Equality is covered above, so only proper prefixes remain.
	for l := 4; l < len(c); l++ {
		p := c[:l]
		if i := sort.SearchStrings(sorted, p); i < len(sorted) && sorted[i] == p {
			return true
		}
	}
	return false
}

// drawer reads random bytes in batches and turns them into ID characters.
type drawer struct {
	r   io.Reader
	buf []byte
}

// maxUnbiased is the largest multiple of 30 that fits in a byte. Bytes at or
// above it are dropped so every character is equally likely (ID-5).
const maxUnbiased = 256 / len(idAlphabet) * len(idAlphabet)

func (d *drawer) char() byte {
	for {
		if len(d.buf) == 0 {
			d.buf = make([]byte, 64)
			if _, err := io.ReadFull(d.r, d.buf); err != nil {
				panic(fmt.Sprintf("issue: random source failed: %v", err))
			}
		}
		b := d.buf[0]
		d.buf = d.buf[1:]
		if int(b) < maxUnbiased {
			return idAlphabet[int(b)%len(idAlphabet)]
		}
	}
}

func (d *drawer) id(l int) string {
	b := make([]byte, l)
	for i := range b {
		b[i] = d.char()
	}
	return string(b)
}

// AmbiguousError means a prefix matched several IDs (ID-11). Matches holds all
// of them, sorted; the message lists at most ten.
type AmbiguousError struct {
	Arg     string
	Matches []string
}

func (e *AmbiguousError) Error() string {
	m := e.Matches[:min(len(e.Matches), 10)]
	return fmt.Sprintf("%q is ambiguous: %s", e.Arg, strings.Join(m, ", "))
}

// Resolve maps a command-line ID argument to one of ids (ID-10): lowercase it,
// then an exact match wins, otherwise exactly one ID must start with it. No
// match gives `no Issue matches "<arg>"`; several give an *AmbiguousError.
// The CLI adds titles to the ambiguous list, since Resolve only sees IDs.
func Resolve(arg string, ids []string) (string, error) {
	a := strings.ToLower(arg)
	var matches []string
	for _, id := range ids {
		if id == a && a != "" {
			return id, nil
		}
		if a != "" && strings.HasPrefix(id, a) {
			matches = append(matches, id)
		}
	}
	sort.Strings(matches)
	matches = slices.Compact(matches)
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("no Issue matches %q", arg)
	case 1:
		return matches[0], nil
	}
	return "", &AmbiguousError{Arg: arg, Matches: matches}
}
