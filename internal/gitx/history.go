package gitx

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// AddedIssueFiles returns the name of every `.issues/*.md` file that was ever
// added in a commit reachable from any ref, deleted and renamed files
// included, without duplicates and in no particular order. Names are relative
// to `.issues/`; files in subdirectories are left out. One git process; a
// repository with no commits gives none.
func AddedIssueFiles(root string) ([]string, error) {
	out, err := Run(root, "log", "--all", "--no-renames", "--diff-filter=A", "--name-only", "--format=", "--", ".issues/")
	if err != nil {
		if noCommits(err) {
			return nil, nil
		}
		return nil, err
	}
	seen := map[string]bool{}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		name, ok := strings.CutPrefix(line, ".issues/")
		if !ok || strings.Contains(name, "/") || !strings.HasSuffix(name, ".md") || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names, nil
}

// noCommits reports git's "no commits yet" failure, which older git gives for
// `git log` in an empty repository where newer git succeeds (GIT-3, ST-8).
func noCommits(err error) bool {
	var ge *Error
	if !errors.As(err, &ge) {
		return false
	}
	return strings.Contains(ge.Stderr, "bad default revision") || strings.Contains(ge.Stderr, "does not have any commits yet")
}

// Commit is a commit's hash, committer time and full message.
type Commit struct {
	Hash    string
	Time    time.Time
	Message string
}

// ClosingCandidates returns the commits reachable from refs whose message has
// a line starting with `closes:` (case-insensitive). The match is only a
// prefilter: package issue decides which IDs a message closes. refs are full
// ref names that exist, normally the default refs; none gives no commits and
// runs no git process. One git process otherwise.
func ClosingCandidates(root string, refs []string) ([]Commit, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	args := []string{"log", "-i", "-E", "--grep=^[[:space:]]*closes:", "--format=%H%x00%ct%x00%B%x00"}
	args = append(append(args, refs...), "--")
	out, err := Run(root, args...)
	if err != nil {
		return nil, err
	}
	// Records are hash NUL time NUL message NUL, each followed by a newline.
	fields := strings.Split(string(out), "\x00")
	var commits []Commit
	for i := 0; i+2 < len(fields); i += 3 {
		secs, err := strconv.ParseInt(fields[i+1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("git log: bad committer time %q", fields[i+1])
		}
		commits = append(commits, Commit{
			Hash:    strings.TrimPrefix(fields[i], "\n"),
			Time:    time.Unix(secs, 0).UTC(),
			Message: fields[i+2],
		})
	}
	return commits, nil
}
