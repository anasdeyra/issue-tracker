package issue

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"
)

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

// seeded returns a fast deterministic random source.
func seeded(seed byte) io.Reader {
	var s [32]byte
	s[0] = seed
	return rand.NewChaCha8(s)
}

// scripted yields f(i) for each stream position i, then keeps counting.
type scripted struct {
	f func(i int) byte
	i int
}

func (s *scripted) Read(p []byte) (int, error) {
	for k := range p {
		p[k] = s.f(s.i)
		s.i++
	}
	return len(p), nil
}

func TestLength(t *testing.T) {
	// covers: ID-4
	for _, c := range []struct{ n, want int }{
		{0, 4}, {1, 4}, {100, 4}, {810, 4},
		{811, 5}, {10000, 5}, {24300, 5},
		{24301, 6}, {729000, 6}, {729001, 7},
	} {
		if got := Length(c.n); got != c.want {
			t.Errorf("Length(%d) = %d, want %d", c.n, got, c.want)
		}
	}
}

func TestClashes(t *testing.T) {
	// covers: ID-6
	set := SortIDs([]string{"a3f9k", "zzzz", "a3f9kbc", "22222"})
	for c, want := range map[string]bool{
		"a3f9k":   true,  // equal
		"a3f9":    true,  // prefix of a known ID
		"a3f9kb":  true,  // prefix of a longer known ID
		"a3f9kbc": true,  // equal to the longer one
		"a3f9kx":  true,  // a known ID is its prefix
		"zzzzz":   true,  // known ID zzzz is its prefix
		"a3f9m":   false, // shares only a partial prefix
		"a3f8":    false,
		"zzzy":    false,
		"2222":    true, // prefix of 22222
		"3333":    false,
	} {
		if got := clashes(set, c); got != want {
			t.Errorf("clashes(%q) = %v, want %v", c, got, want)
		}
	}
	if clashes(nil, "a3f9k") {
		t.Error("an empty set never clashes")
	}
}

// naiveSets builds independent lookup structures for the property test: the
// set of known IDs, and the set of every prefix of a known ID.
func naiveSets(known []string) (ids, prefixes map[string]bool) {
	ids, prefixes = map[string]bool{}, map[string]bool{}
	for _, x := range known {
		ids[x] = true
		for l := 1; l <= len(x); l++ {
			prefixes[x[:l]] = true
		}
	}
	return
}

func TestGenerateNeverClashes(t *testing.T) {
	// covers: ID-4, ID-5, ID-6, ID-7, PR9
	rnd := rand.New(rand.NewPCG(1, 2))
	pick := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = idAlphabet[rnd.IntN(len(idAlphabet))]
		}
		return string(b)
	}
	known := make([]string, 0, 10000)
	for i := 0; i < 10000; i++ {
		known = append(known, pick(4+i%4)) // lengths 4 to 7, mixed
	}
	reserved := []string{pick(4), pick(5), "feat"}
	ids, prefixes := naiveSets(append(append([]string{}, known...), reserved...))

	knownSorted, reservedSorted := SortIDs(known), SortIDs(reserved)
	r := seeded(1)
	for i := 0; i < 100000; i++ {
		g := Generate(r, knownSorted, reservedSorted)
		if !ValidID(g) {
			t.Fatalf("generated %q is not a valid ID", g)
		}
		if prefixes[g] { // equals a known ID or is a prefix of one
			t.Fatalf("generated %q equals or is a prefix of a known ID", g)
		}
		for l := 4; l <= len(g); l++ {
			if ids[g[:l]] {
				t.Fatalf("generated %q has known ID %q as a prefix", g, g[:l])
			}
		}
	}
}

func TestGenerateLength(t *testing.T) {
	// covers: ID-4, ID-2
	r := seeded(2)
	if g := Generate(r, nil, nil); len(g) != 4 {
		t.Errorf("no known IDs: got %q, want 4 characters", g)
	}
	known := make([]string, 811)
	for i := range known {
		known[i] = fmt.Sprintf("%c%c%c%c", idAlphabet[i/900%30], idAlphabet[i/30%30], idAlphabet[i%30], '2')
	}
	if g := Generate(r, SortIDs(known), nil); len(g) < 5 {
		t.Errorf("811 known IDs: got %q, want at least 5 characters", g)
	}
	// Duplicates and values outside the grammar do not count towards n.
	dup := append([]string{"README", "ab", "A3F9K"}, known[:810]...)
	dup = append(dup, known[:810]...)
	if g := Generate(r, SortIDs(dup), nil); len(g) != 4 {
		t.Errorf("810 distinct known IDs: got %q, want 4 characters", g)
	}
}

func TestGenerateReservedDoNotCountTowardsN(t *testing.T) {
	// covers: ID-3, ID-4
	reserved := make([]string, 2000)
	for i := range reserved {
		reserved[i] = fmt.Sprintf("%c%c%c%c%c", idAlphabet[i/900%30], idAlphabet[i/30%30], idAlphabet[i%30], '2', '2')
	}
	if g := Generate(seeded(3), nil, SortIDs(reserved)); len(g) != 4 {
		t.Errorf("got %q, want 4 characters", g)
	}
}

func TestGenerateRejectsReserved(t *testing.T) {
	// covers: ID-3, ID-6
	// The source draws '2' for 400 bytes, then '3'. A reserved word that is
	// equal to, a prefix of, or prefixed by the early candidates must reject them.
	for _, reserved := range []string{"2222", "22222"} {
		src := &scripted{f: func(i int) byte {
			if i < 400 {
				return 0
			}
			return 1
		}}
		if g := Generate(src, nil, SortIDs([]string{reserved})); strings.HasPrefix(g, "2222") {
			t.Errorf("reserved %q: got %q", reserved, g)
		}
	}
}

func TestGenerateGrowsAfter20Rejections(t *testing.T) {
	// covers: ID-7
	// 80 zero bytes are 20 candidates "2222", all equal to the known ID. Then
	// the stream counts up, so the next candidate shows where drawing resumed.
	src := &scripted{f: func(i int) byte {
		if i < 80 {
			return 0
		}
		return byte(i - 79) // 1, 2, 3, ... draw '3', '4', '5', ...
	}}
	got := Generate(src, []string{"2222"}, nil)
	// 21st candidate has 5 characters, from stream bytes 80 to 84.
	if want := "34567"; got != want {
		t.Errorf("got %q, want %q (length must grow after exactly 20 rejections)", got, want)
	}
}

func TestGenerateNoModuloBias(t *testing.T) {
	// covers: ID-5
	const ids = 75000 // 300,000 characters
	var count [30]int
	r := seeded(4)
	for i := 0; i < ids; i++ {
		for _, c := range Generate(r, nil, nil) {
			count[strings.IndexRune(idAlphabet, c)]++
		}
	}
	want := float64(ids*4) / 30
	chi2 := 0.0
	for _, n := range count {
		d := float64(n) - want
		chi2 += d * d / want
	}
	// 29 degrees of freedom: 58.3 is the 0.001 critical value. The source is
	// seeded, so this never flakes.
	if chi2 > 58.3 {
		t.Errorf("chi-squared %.1f over 300,000 draws; counts %v", chi2, count)
	}
}

func TestResolve(t *testing.T) {
	// covers: ID-10, ID-11
	ids := []string{"a3f9k", "a3f9m", "b2c3d", "b2c3dx", "zzzz"}

	for arg, want := range map[string]string{
		"a3f9k":  "a3f9k",  // exact
		"A3F9K":  "a3f9k",  // uppercase input
		"b2c3d":  "b2c3d",  // exact wins over the longer ID it prefixes
		"B2C3DX": "b2c3dx", // exact, uppercase
		"zz":     "zzzz",   // unique prefix
		"a3f9m":  "a3f9m",
		"b2c3dx": "b2c3dx",
	} {
		got, err := Resolve(arg, ids)
		if err != nil || got != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", arg, got, err, want)
		}
	}

	_, err := Resolve("Q9", ids)
	if err == nil || err.Error() != `no Issue matches "Q9"` {
		t.Errorf("no match: got %v", err)
	}
	if _, err := Resolve("", ids); err == nil {
		t.Error("empty argument must not resolve")
	}

	_, err = Resolve("A3", ids)
	var amb *AmbiguousError
	if !errors.As(err, &amb) || len(amb.Matches) != 2 || amb.Matches[0] != "a3f9k" || amb.Matches[1] != "a3f9m" {
		t.Fatalf("ambiguous: got %#v", err)
	}
	if want := `"A3" is ambiguous: a3f9k, a3f9m`; err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
}

func TestResolveAmbiguousListsAtMostTen(t *testing.T) {
	// covers: ID-11
	var ids []string
	for i := 0; i < 15; i++ {
		ids = append(ids, "a3f9"+string(idAlphabet[i]))
	}
	sort.Strings(ids)
	_, err := Resolve("a3", ids)
	var amb *AmbiguousError
	if !errors.As(err, &amb) || len(amb.Matches) != 15 {
		t.Fatalf("got %#v, want 15 matches", err)
	}
	if got := strings.Count(err.Error(), ","); got != 9 {
		t.Errorf("message lists %d IDs, want 10: %q", got+1, err.Error())
	}
}
