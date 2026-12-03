package cli

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/anasdeyra/issue-tracker/internal/testgit"
)

// perfCommands are the NFR-1 commands, run against the reference fixture. show
// names an Issue that has a Linked Branch.
func perfCommands() map[string][]string {
	return map[string][]string{
		"list":     {"list"},
		"show":     {"show", testgit.FixtureIssueID(510)},
		"validate": {"validate"},
		"new":      {"new", "Perf", "check", "--label", "perf"},
	}
}

// perfBudgets are the NFR-1 medians.
var perfBudgets = map[string]time.Duration{
	"list":     200 * time.Millisecond,
	"show":     200 * time.Millisecond,
	"validate": 500 * time.Millisecond,
	"new":      time.Second,
}

// runPerf runs one command in process in dir and returns its exit code and stdout.
func runPerf(dir string, args []string) (int, string) {
	var out bytes.Buffer
	code := Run(Env{
		Args: args, Getenv: os.Getenv, Dir: dir, Stdin: strings.NewReader(""),
		Stdout: &out, Stderr: io.Discard, Now: time.Now, Rand: rand.Reader, Version: "dev",
	})
	return code, out.String()
}

// removeNew deletes the file `iss new` printed, so the fixture stays the same size.
func removeNew(tb testing.TB, dir, out string) {
	f := strings.Fields(out)
	if len(f) != 2 {
		tb.Fatalf("unexpected `iss new` output %q", out)
	}
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(f[1]))); err != nil {
		tb.Fatal(err)
	}
}

func BenchmarkNFR1(b *testing.B) {
	// covers: NFR-1
	r := testgit.NFR1Fixture(b)
	for _, name := range []string{"list", "show", "validate", "new"} {
		args := perfCommands()[name]
		b.Run(name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				code, out := runPerf(r.Dir, args)
				if code != 0 {
					b.Fatalf("iss %s exited %d", name, code)
				}
				if name == "new" {
					b.StopTimer()
					removeNew(b, r.Dir, out)
					b.StartTimer()
				}
			}
		})
	}
}

// TestPerfBudgets fails when the median wall time of a real `iss` process on
// the NFR-1 reference fixture is over its budget. It is slow and sensitive to
// the machine, so it only runs with ISS_PERF=1 (CI sets it on ubuntu-latest).
func TestPerfBudgets(t *testing.T) {
	// covers: NFR-1
	if os.Getenv("ISS_PERF") == "" {
		t.Skip("set ISS_PERF=1 to run the performance budgets")
	}
	r := testgit.NFR1Fixture(t)
	bin := filepath.Join(t.TempDir(), "iss")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "github.com/anasdeyra/issue-tracker/cmd/iss").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	const runs = 11
	for _, name := range []string{"list", "show", "validate", "new"} {
		args := perfCommands()[name]
		var times []time.Duration
		for i := 0; i <= runs; i++ { // the first run warms the file cache and is dropped
			cmd := exec.Command(bin, args...)
			cmd.Dir = r.Dir
			var out, errb bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &errb
			start := time.Now()
			err := cmd.Run()
			d := time.Since(start)
			if err != nil {
				t.Fatalf("iss %s: %v\n%s", name, err, errb.String())
			}
			if name == "new" {
				removeNew(t, r.Dir, out.String())
			}
			if i > 0 {
				times = append(times, d)
			}
		}
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		median := times[len(times)/2]
		t.Logf("iss %-8s median %v (min %v, max %v, budget %v)", name, median, times[0], times[len(times)-1], perfBudgets[name])
		if median > perfBudgets[name] {
			t.Errorf("iss %s median %v is over the budget %v", name, median, perfBudgets[name])
		}
	}
}

// The number of git processes must not grow with the size of the repository
// (GIT-2), so it is checked at fixture scale too.
func TestPerfGitProcesses(t *testing.T) {
	// covers: GIT-2
	if os.Getenv("ISS_PERF") == "" {
		t.Skip("set ISS_PERF=1 to run on the NFR-1 fixture")
	}
	r := testgit.NFR1Fixture(t)
	for name, limit := range map[string]int{"list": 5, "show": 5, "new": 4} {
		var code int
		var out string
		lines := countGit(t, func() { code, out = runPerf(r.Dir, perfCommands()[name]) })
		if code != 0 {
			t.Fatalf("iss %s exited %d", name, code)
		}
		if name == "new" {
			removeNew(t, r.Dir, out)
		}
		if len(lines) > limit {
			t.Errorf("iss %s ran %d git processes, want at most %d:\n%s", name, len(lines), limit, strings.Join(lines, "\n"))
		}
	}
}
