package issue

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Ref is a git ref with its symref target, as read from git by the CLI.
type Ref struct {
	Name   string // full name, for example "refs/heads/main"
	Symref string // target of a symbolic ref, otherwise empty
}

// Commit is a commit as read from git by the CLI.
type Commit struct {
	Hash    string
	Time    time.Time // committer time
	Message string
}

const (
	headsPrefix   = "refs/heads/"
	remotesPrefix = "refs/remotes/"
)

// DefaultBranch returns the Default Branch name D (ST-1), or "" when there is
// none. configured is `default_branch` from config.yml, or "".
func DefaultBranch(refs []Ref, configured string) string {
	if c := strings.TrimSpace(configured); c != "" {
		return c
	}
	has := map[string]bool{}
	for _, r := range refs {
		has[r.Name] = true
		if r.Name == remotesPrefix+"origin/HEAD" && strings.HasPrefix(r.Symref, remotesPrefix+"origin/") {
			return strings.TrimPrefix(r.Symref, remotesPrefix+"origin/")
		}
	}
	for _, d := range []string{"main", "master"} {
		if has[headsPrefix+d] || has[remotesPrefix+"origin/"+d] {
			return d
		}
	}
	return ""
}

// DefaultRefs returns the default refs of Default Branch d that exist (ST-2).
func DefaultRefs(refs []Ref, d string) []string {
	if d == "" {
		return nil
	}
	var out []string
	for _, r := range refs {
		if r.Name == headsPrefix+d || r.Name == remotesPrefix+"origin/"+d {
			out = append(out, r.Name)
		}
	}
	sort.Strings(out)
	return out
}

// branchName splits a branch ref into its display name (a local branch as is,
// a remote one as "<remote>/<name>") and whether it is local. ok is false for
// anything that is not a branch.
func branchName(ref string) (name string, local, ok bool) {
	switch {
	case strings.HasPrefix(ref, headsPrefix):
		return strings.TrimPrefix(ref, headsPrefix), true, true
	case strings.HasPrefix(ref, remotesPrefix):
		return strings.TrimPrefix(ref, remotesPrefix), false, true
	}
	return "", false, false
}

// lastSegment is the text after the last "/".
func lastSegment(s string) string {
	return s[strings.LastIndexByte(s, '/')+1:]
}

// LinkedBranches returns the Linked Branches of id (ST-4): local ones first,
// then remote ones, each sorted by name. Default refs and HEAD refs are left
// out.
func LinkedBranches(id string, refs []Ref, defaultBranch string) []string {
	skip := map[string]bool{}
	for _, d := range DefaultRefs(refs, defaultBranch) {
		skip[d] = true
	}
	var local, remote []string
	for _, r := range refs {
		name, isLocal, ok := branchName(r.Name)
		last := lastSegment(name)
		if !ok || skip[r.Name] || last == "HEAD" || (last != id && !strings.HasPrefix(last, id+"-")) {
			continue
		}
		if isLocal {
			local = append(local, name)
		} else {
			remote = append(remote, name)
		}
	}
	sort.Strings(local)
	sort.Strings(remote)
	return append(local, remote...)
}

// ReservedWords returns the reserved words R (ID-3), sorted and distinct: the
// first "-"-separated segment of the last path segment of every branch, when
// it matches ID-1.
func ReservedWords(refs []Ref) []string {
	var words []string
	for _, r := range refs {
		name, _, ok := branchName(r.Name)
		if !ok {
			continue
		}
		word, _, _ := strings.Cut(lastSegment(name), "-")
		words = append(words, word)
	}
	return SortIDs(words) // keeps only valid IDs, sorted and distinct
}

var closesLine = regexp.MustCompile(`(?i)^\s*closes:\s*(.*)$`)

// ClosingCommits finds, for each of ids, the Closing Commit with the latest
// committer time among candidates (ST-3). Candidates are commits on the
// default refs; on equal times the one listed first wins. IDs that no
// candidate closes are absent from the result.
func ClosingCommits(candidates []Commit, ids []string) map[string]Commit {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := map[string]Commit{}
	for _, c := range candidates {
		for _, line := range strings.Split(c.Message, "\n") {
			m := closesLine.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
			if m == nil {
				continue
			}
			for _, tok := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
				if prev, seen := out[tok]; want[tok] && (!seen || c.Time.After(prev.Time)) {
					out[tok] = c
				}
			}
		}
	}
	return out
}
