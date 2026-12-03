package cli

import (
	"encoding/json"
	"io"
	"sort"
)

// issueJSON is the Issue object of JSON-1. Fields may be added but never
// renamed, removed or retyped (JSON-3).
type issueJSON struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Status          string   `json:"status"`
	EffectiveStatus string   `json:"effective_status"`
	EffectiveReason string   `json:"effective_reason"`
	Labels          []string `json:"labels"`
	Assignee        *string  `json:"assignee"`
	Created         string   `json:"created"`
	Reopened        *string  `json:"reopened"`
	Path            string   `json:"path"`
	LinkedBranches  []string `json:"linked_branches"`
	ClosingCommit   *string  `json:"closing_commit"`
}

// commentJSON is one Comment in `show --json` (JSON-2).
type commentJSON struct {
	Time   string `json:"time"`
	Author string `json:"author"`
	Text   string `json:"text"`
}

// showJSON is the Issue object of `show --json` (JSON-2).
type showJSON struct {
	issueJSON
	Description string        `json:"description"`
	Comments    []commentJSON `json:"comments"`
}

func toJSON(e *entry) issueJSON {
	j := issueJSON{
		ID: e.ID, Title: e.Title, Status: e.Status,
		EffectiveStatus: e.Effective, EffectiveReason: e.Reason,
		Labels: []string{}, Created: e.Created, Path: e.Path,
		LinkedBranches: []string{},
	}
	j.Labels = append(j.Labels, e.Labels...)
	j.LinkedBranches = append(j.LinkedBranches, e.Branches...)
	sort.Strings(j.LinkedBranches)
	if e.Closing != nil {
		j.ClosingCommit = &e.Closing.Hash
	}
	if e.Assignee != "" {
		j.Assignee = &e.Assignee
	}
	if e.Reopened != "" {
		j.Reopened = &e.Reopened
	}
	return j
}

// writeJSON prints v as one line of JSON (JSON-4: stdout holds only JSON).
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
