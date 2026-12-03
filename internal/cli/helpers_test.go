package cli

import (
	"bytes"
	"crypto/rand"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

// golden compares got with testdata/<name>, or rewrites it with -update.
func golden(t *testing.T, name string, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -update to create it)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from golden file (run go test -update and review the diff)\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

// testNow is the clock every test command sees.
var testNow = time.Date(2026, 12, 3, 10, 15, 0, 0, time.UTC)

// runEnv runs one command in process. Missing Env fields get test defaults:
// empty stdin, the fixed clock, the real random source.
func runEnv(env Env) result {
	var out, errb bytes.Buffer
	env.Stdout, env.Stderr = &out, &errb
	if env.Stdin == nil {
		env.Stdin = strings.NewReader("")
	}
	if env.Now == nil {
		env.Now = func() time.Time { return testNow }
	}
	if env.Rand == nil {
		env.Rand = rand.Reader
	}
	env.Version = "dev"
	code := Run(env)
	return result{code, out.String(), errb.String()}
}

// fixedRand returns a random source whose first draws spell out ids, four or
// more characters each, one after the other; after that it yields '2'.
func fixedRand(ids ...string) io.Reader {
	const alphabet = "23456789abcdefghjkmnpqrstvwxyz"
	var b []byte
	for _, id := range ids {
		for i := 0; i < len(id); i++ {
			b = append(b, byte(strings.IndexByte(alphabet, id[i])))
		}
	}
	return io.MultiReader(bytes.NewReader(b), zeros{})
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// countGit runs fn with a git wrapper first on PATH and returns the argument
// line of every git process fn started (GIT-2). Not for parallel tests.
func countGit(t *testing.T, fn func()) []string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("git wrapper script needs a Unix shell")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	fn()
	b, _ := os.ReadFile(log)
	return nonEmptyLines(string(b))
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// blockRand is like fixedRand, but each id starts a new 64-byte block, which is
// what a new Generate call reads. Use it when the same id must be drawn by
// separate calls.
func blockRand(ids ...string) io.Reader {
	var rs []io.Reader
	for _, id := range ids {
		b := make([]byte, 64)
		io.ReadFull(fixedRand(id), b)
		rs = append(rs, bytes.NewReader(b))
	}
	return io.MultiReader(append(rs, zeros{})...)
}
