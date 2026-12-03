package testgit

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Sizes of the NFR-1 reference fixture. Issues 0 to 999 stay in the working
// tree; 1000 to 1999 are added early and deleted later, so history holds 2,000
// Issue files.
const (
	fixtureCommits    = 10000
	fixtureIssues     = 1000
	fixtureAdded      = 2000
	fixtureClosing    = 500 // Closing Commits, for Issues 0 to 499
	fixtureLinked     = 25  // Linked Branches per kind (local, remote), for Issues 500 to 549
	fixtureBranches   = 100 // per kind, main and origin/main included
	fixtureFirstClose = 3001
	fixtureCloseEvery = 14
)

const idAlphabet = "23456789abcdefghjkmnpqrstvwxyz"

// FixtureIssueID is the ID of the i-th Issue of the NFR-1 fixture. The map is a
// bijection on [0, 30^4), so IDs spread over the alphabet like random ones.
func FixtureIssueID(i int) string {
	n := (i*40507 + 12345) % (30 * 30 * 30 * 30)
	id := make([]byte, 4)
	for k := 3; k >= 0; k-- {
		id[k] = idAlphabet[n%30]
		n /= 30
	}
	return string(id)
}

func fixtureIssuePath(i int) string {
	return fmt.Sprintf(".issues/%s-fixture-issue-%d.md", FixtureIssueID(i), i)
}

func fixtureIssueFile(i int) string {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Minute)
	return fmt.Sprintf("---\nid: %s\ntitle: Fixture issue %d\nstatus: open  # open | in-progress | paused | closed\nlabels: [bug]\ncreated: %s\n---\n\nDescription of fixture issue %d.\n",
		FixtureIssueID(i), i, created.Format("2006-01-02T15:04:05Z"), i)
}

// NFR1Fixture builds the reference fixture of NFR-1 in a new repository with
// one git fast-import process: 1,000 Issues in the working tree; 10,000
// commits on main, 500 of them Closing Commits; 100 local and 100
// remote-tracking branches, 50 of them Linked Branches; 2,000 Issue files
// added over history. origin/main and origin/HEAD exist, as after a clone.
func NFR1Fixture(t testing.TB) *Repo {
	t.Helper()
	r := New(t)

	var s bytes.Buffer
	data := func(v string) { fmt.Fprintf(&s, "data %d\n%s\n", len(v), v) }
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	for c := 1; c <= fixtureCommits; c++ {
		ts := base + int64(c)*60
		fmt.Fprintf(&s, "commit refs/heads/main\nmark :%d\ncommitter Fixture <fixture@example.com> %d +0000\n", c, ts)
		msg := fmt.Sprintf("work %d", c)
		if k := c - fixtureFirstClose; k >= 0 && k%fixtureCloseEvery == 0 && k/fixtureCloseEvery < fixtureClosing {
			msg = fmt.Sprintf("Fix %d\n\nCloses: %s", c, FixtureIssueID(k/fixtureCloseEvery))
		}
		data(msg)
		if c <= fixtureAdded { // one Issue file added per commit
			fmt.Fprintf(&s, "M 100644 inline %s\n", fixtureIssuePath(c-1))
			data(fixtureIssueFile(c - 1))
		}
		if d := c - fixtureAdded - 1; d >= 0 && d < fixtureAdded-fixtureIssues { // then Issues 1000 to 1999 are deleted
			fmt.Fprintf(&s, "D %s\n", fixtureIssuePath(fixtureIssues+d))
		}
		s.WriteString("\n")
	}
	ref := func(name string, c int) { fmt.Fprintf(&s, "reset %s\nfrom :%d\n\n", name, c) }
	// Branches sit on spread-out commits of main. Linked ones are named after an
	// Issue that no Closing Commit closes.
	for k := 0; k < fixtureBranches-1; k++ {
		local, remote := fmt.Sprintf("topic-%d", k), fmt.Sprintf("topic-%d", k)
		if k < fixtureLinked {
			local = FixtureIssueID(500+k) + "-work"
			remote = FixtureIssueID(500+fixtureLinked+k) + "-work"
		}
		ref("refs/heads/"+local, 1+k*97%fixtureCommits)
		ref("refs/remotes/origin/"+remote, 1+k*89%fixtureCommits)
	}
	ref("refs/remotes/origin/main", fixtureCommits)

	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir, cmd.Stdin = r.Dir, &s
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
	r.Git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	r.Git("reset", "--quiet", "--hard", "main") // fills the working tree and the index
	if strings.TrimSpace(r.Git("rev-parse", "--abbrev-ref", "HEAD")) != "main" {
		t.Fatal("fixture HEAD is not main")
	}
	return r
}
