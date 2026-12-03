package issue

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Severity is the kind of a Finding.
type Severity string

const (
	SevError   Severity = "error"
	SevWarning Severity = "warning"
)

// Finding is one validity problem (VAL-9). Line is 1-based.
type Finding struct {
	Path    string
	Line    int
	Kind    Severity
	Message string
}

const timeLayout = "2006-01-02T15:04:05Z"

// FilenameID returns the ID part of an Issue filename or path (FMT-3): the
// text before the first "-", or before ".md" when there is no "-".
func FilenameID(name string) string {
	base := strings.TrimSuffix(path.Base(name), ".md")
	id, _, _ := strings.Cut(base, "-")
	return id
}

// Validate checks every file against the validity rules (VAL-1 to VAL-6, VAL-8)
// and returns the findings sorted by path and line. Duplicate and prefix checks
// look across the whole set.
func Validate(files []*File) []Finding {
	var out []Finding
	add := func(f *File, line int, kind Severity, format string, args ...any) {
		out = append(out, Finding{f.Name, line, kind, fmt.Sprintf(format, args...)})
	}

	byID := map[string][]*File{}
	for _, f := range files {
		if pe, ok := f.Err.(*ParseError); ok {
			add(f, pe.Line, SevError, "%s", pe.Msg)
			continue
		}
		checkFile(f, add)
		if id, ok := f.Get("id"); ok && id != "" {
			byID[id] = append(byID[id], f)
		}
	}

	ids := make([]string, 0, len(byID))
	for id, fs := range byID {
		if ValidID(id) {
			ids = append(ids, id)
		}
		if len(fs) < 2 {
			continue
		}
		// VAL-6: recommend reid on the file created last, ties broken by path.
		last := fs[0]
		for _, f := range fs[1:] {
			if lc, c := createdOf(last), createdOf(f); c > lc || (c == lc && f.Name > last.Name) {
				last = f
			}
		}
		for _, f := range fs {
			var others []string
			for _, o := range fs {
				if o != f {
					others = append(others, o.Name)
				}
			}
			sort.Strings(others)
			add(f, f.Key("id").Line, SevError, "id %q is also used by %s; run \"iss reid %s\" on the Issue created last", id, strings.Join(others, ", "), last.Name)
		}
	}

	// VAL-8: in sorted order every ID that extends x directly follows x.
	sort.Strings(ids)
	for i, x := range ids {
		for j := i + 1; j < len(ids) && strings.HasPrefix(ids[j], x); j++ {
			y := ids[j]
			for _, f := range byID[x] {
				add(f, f.Key("id").Line, SevWarning, "id %q is a prefix of id %q; prefix lookup needs the full ID", x, y)
			}
			for _, f := range byID[y] {
				add(f, f.Key("id").Line, SevWarning, "id %q starts with id %q; prefix lookup needs the full ID", y, x)
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	return out
}

func createdOf(f *File) string {
	v, _ := f.Get("created")
	return v
}

// checkFile applies the per-file rules VAL-3 to VAL-5.
func checkFile(f *File, add func(*File, int, Severity, string, ...any)) {
	for _, name := range []string{"id", "title", "status", "created"} {
		k := f.Key(name)
		switch {
		case k == nil:
			add(f, 1, SevError, "required key %q is missing", name) // VAL-3
		case k.Kind == KindScalar && strings.TrimSpace(k.Value) == "":
			add(f, k.Line, SevError, "required key %q is empty", name) // VAL-3
		}
	}

	scalar := func(name string, check func(v string) string) {
		k := f.Key(name)
		if k == nil {
			return
		}
		if k.Kind != KindScalar {
			add(f, k.Line, SevError, "%q must be a single value, not a list or mapping", name)
			return
		}
		if k.Value == "" {
			return // empty required keys were reported above
		}
		if msg := check(k.Value); msg != "" {
			add(f, k.Line, SevError, "%s", msg)
		}
	}
	oneLine := func(name string) func(string) string {
		return func(v string) string {
			if strings.ContainsAny(v, "\r\n") {
				return fmt.Sprintf("%q must be a single line", name)
			}
			return ""
		}
	}
	scalar("id", func(v string) string {
		if !ValidID(v) {
			return fmt.Sprintf("id %q is not a valid Issue ID; use 4 or more of the characters 23456789abcdefghjkmnpqrstvwxyz", v)
		}
		return ""
	})
	scalar("title", oneLine("title"))
	scalar("status", func(v string) string {
		switch v {
		case "open", "in-progress", "paused", "closed":
			return ""
		}
		return fmt.Sprintf("status %q must be one of open, in-progress, paused, closed", v)
	})
	timestamp := func(name string) func(string) string {
		return func(v string) string {
			if _, err := time.Parse(timeLayout, v); err != nil {
				return fmt.Sprintf("%s %q must be a UTC time like 2026-12-03T10:15:00Z", name, v)
			}
			return ""
		}
	}
	scalar("created", timestamp("created"))
	scalar("reopened", timestamp("reopened"))
	scalar("assignee", oneLine("assignee"))

	if k := f.Key("labels"); k != nil {
		switch {
		case k.Kind == KindScalar && k.Value == "": // "labels:" means no labels
		case k.Kind != KindSequence:
			add(f, k.Line, SevError, `"labels" must be a list such as [bug, auth]`)
		case !k.ItemsScalar:
			add(f, k.Line, SevError, `each label must be plain text`)
		default:
			for _, l := range k.Items {
				if l == "" || strings.ContainsAny(l, " \t\r\n,") {
					add(f, k.Line, SevError, "label %q must not be empty or contain whitespace or a comma", l)
				}
			}
		}
	}

	// VAL-5
	if id, ok := f.Get("id"); ok && id != "" {
		if fid := FilenameID(f.Name); fid != id {
			add(f, f.Key("id").Line, SevError, "filename ID %q does not match id %q; rename the file or fix the id", fid, id)
		}
	}
}

// ValidateConfig checks .issues/config.yml (VAL-7). name is its
// repository-relative path. An empty file counts as no configuration.
func ValidateConfig(name string, data []byte) []Finding {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		line := 1
		if m := yamlErrLine.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		return []Finding{{name, line, SevError, "config is not valid YAML: " + strings.TrimPrefix(err.Error(), "yaml: ")}}
	}
	if len(doc.Content) > 0 && doc.Content[0].Kind != yaml.MappingNode {
		return []Finding{{name, doc.Content[0].Line, SevError, "config must be a YAML mapping"}}
	}
	return nil
}
