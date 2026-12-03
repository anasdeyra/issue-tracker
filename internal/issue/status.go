package issue

import "time"

// ClosingApplies reports whether closing, the latest Closing Commit of an
// Issue, still counts: it exists and its committer time is later than
// reopened, or reopened is absent (ST-5 rule 2). A reopened value that is not
// a timestamp counts as absent; VAL-4 already flags such a file.
func ClosingApplies(closing *Commit, reopened string) bool {
	if closing == nil {
		return false
	}
	t, err := time.Parse(timeLayout, reopened)
	return err != nil || closing.Time.After(t)
}

// Effective applies the rules of ST-5. closing is the Issue's latest Closing
// Commit or nil; branches are its Linked Branches in LinkedBranches order
// (local first); defaultBranch is D, "" when there is none (ST-8). reason is
// "" when status equals stored.
func Effective(stored, reopened string, closing *Commit, branches []string, defaultBranch string) (status, reason string) {
	switch {
	case stored == "closed":
		return "closed", ""
	case defaultBranch != "" && ClosingApplies(closing, reopened):
		return "closed", "closed by " + shortHash(closing.Hash) + " on " + defaultBranch
	case stored == "open" && len(branches) > 0:
		return "in-progress", "branch " + branches[0] + " exists"
	}
	return stored, ""
}

func shortHash(h string) string {
	return h[:min(len(h), 7)]
}

// NeedsReopenedStamp reports whether a command that sets stored Status
// newStored on an Issue whose Effective Status is effectiveBefore must also
// set `reopened` (ST-6).
func NeedsReopenedStamp(effectiveBefore, newStored string) bool {
	return effectiveBefore == "closed" && newStored != "closed"
}
