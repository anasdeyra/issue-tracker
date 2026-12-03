// Package issue holds the pure Issue file logic: parsing, validation, edits and
// rendering. It does no I/O beyond byte slices and never runs git.
package issue

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Kind is the YAML shape of a frontmatter value.
type Kind string

const (
	KindScalar   Kind = "scalar"
	KindSequence Kind = "sequence"
	KindOther    Kind = "other" // mapping, alias or anything else
)

// ParseError is a structural problem that stops frontmatter from being read
// (VAL-1, VAL-2). Line is 1-based.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Key is one top-level frontmatter key.
type Key struct {
	Name string
	// Line is the 1-based file line of the "key:" line; End is the last file
	// line that belongs to the key. Trailing blank and column-0 comment lines
	// are not part of the key (FMT-22).
	Line, End int
	Kind      Kind
	Value     string   // scalar text (FMT-7); empty for an empty value
	Items     []string // sequence items, when Kind is KindSequence
	// ItemsScalar is false when a sequence holds something other than scalars.
	ItemsScalar bool
	// Comment is the trailing comment of the key's first line, with the
	// whitespace before it (for example "  # open | closed"), or "".
	Comment string

	start, end int // byte span of lines Line..End in File.Raw, EOL included
}

// Comment is one dated note in the Comments section (FMT-11).
type Comment struct {
	Time, Author, Text string
	Line               int // 1-based line of the heading
}

// File is a parsed Issue file. Raw is kept so edits can patch it.
type File struct {
	Name string // path as given to Parse
	Raw  []byte
	BOM  bool // Raw starts with a byte order mark (FMT-4)
	CRLF bool // the first line ends in CRLF (FMT-5)
	// Err is set when the file has no usable frontmatter (VAL-1, VAL-2). The
	// other fields are then filled as far as they could be read.
	Err error
	// Flow is true when the frontmatter is a flow mapping ({a: 1}); edits
	// refuse it because keys do not own whole lines.
	Flow bool
	Keys []Key
	// Description is the body before "## Comments" and Comment texts are
	// returned with LF endings and without leading or trailing blank lines.
	Description string
	Comments    []Comment

	lines        []span
	closeLine    int // 1-based line of the closing ---, 0 when absent
	commentsLine int // 1-based line of "## Comments", 0 when absent
}

// span is the byte range of one line: text excludes the line ending, end
// includes it.
type span struct{ start, text, end int }

var (
	commentHeading = regexp.MustCompile(`^### (\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z) (.+)$`)
	yamlErrLine    = regexp.MustCompile(`line (\d+)`)
)

// Key returns the first key with the given name, or nil.
func (f *File) Key(name string) *Key {
	for i := range f.Keys {
		if f.Keys[i].Name == name {
			return &f.Keys[i]
		}
	}
	return nil
}

// Get returns the scalar text of a key. ok is false when the key is missing
// or is not a scalar.
func (f *File) Get(name string) (value string, ok bool) {
	if k := f.Key(name); k != nil && k.Kind == KindScalar {
		return k.Value, true
	}
	return "", false
}

// text returns line n (1-based) without its line ending.
func (f *File) text(n int) string {
	s := f.lines[n-1]
	return string(f.Raw[s.start:s.text])
}

// Parse reads an Issue file. name is the repository-relative path with "/"
// separators. The returned File is never nil; when the frontmatter cannot be
// read, the error is also stored in File.Err.
func Parse(name string, data []byte) (*File, error) {
	f := &File{Name: name, Raw: data}
	f.lines = splitLines(data)
	if len(data) >= 3 && bytes.Equal(data[:3], []byte{0xEF, 0xBB, 0xBF}) {
		f.BOM = true
		f.lines[0].start = 3
	}
	if len(f.lines) > 0 {
		f.CRLF = f.lines[0].end-f.lines[0].text == 2
	}

	fail := func(line int, format string, args ...any) (*File, error) {
		f.Err = &ParseError{Line: line, Msg: fmt.Sprintf(format, args...)}
		return f, f.Err
	}

	if len(f.lines) == 0 || f.text(1) != "---" {
		return fail(1, `file must start with a "---" line`)
	}
	for n := 2; n <= len(f.lines); n++ {
		if f.text(n) == "---" {
			f.closeLine = n
			break
		}
	}
	end := f.closeLine
	if end == 0 {
		end = len(f.lines) + 1
	}
	if f.closeLine > 0 {
		f.parseBody(f.closeLine)
	}

	for n := 2; n < end; n++ {
		if t := f.text(n); strings.HasPrefix(t, "<<<<<<<") || strings.HasPrefix(t, "=======") || strings.HasPrefix(t, ">>>>>>>") {
			return fail(n, "file has an unresolved merge conflict; resolve it, keeping both sides' Comments")
		}
	}
	if f.closeLine == 0 {
		return fail(1, `frontmatter has no closing "---" line`)
	}

	var doc yaml.Node
	fm := f.Raw[f.lines[1].start:f.lines[f.closeLine-1].start]
	if err := yaml.Unmarshal(fm, &doc); err != nil {
		line := 1
		if m := yamlErrLine.FindStringSubmatch(err.Error()); m != nil {
			if n, _ := strconv.Atoi(m[1]); n > 0 {
				line = n + 1
			}
		}
		return fail(line, "frontmatter is not valid YAML: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if len(doc.Content) == 0 {
		return f, nil // empty frontmatter: an empty mapping, VAL-3 reports what is missing
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fail(root.Line+1, "frontmatter is not a YAML mapping")
	}
	f.Flow = root.Style&yaml.FlowStyle != 0

	seen := map[string]int{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		kn, vn := root.Content[i], root.Content[i+1]
		line := kn.Line + 1
		if kn.Kind != yaml.ScalarNode {
			return fail(line, "frontmatter key is not plain text")
		}
		if first, dup := seen[kn.Value]; dup {
			return fail(line, "duplicate key %q (first on line %d)", kn.Value, first)
		}
		seen[kn.Value] = line
		k := Key{Name: kn.Value, Line: line, End: line, ItemsScalar: true}
		switch vn.Kind {
		case yaml.ScalarNode:
			k.Kind, k.Value = KindScalar, vn.Value
		case yaml.SequenceNode:
			k.Kind = KindSequence
			k.Items = []string{}
			for _, it := range vn.Content {
				if it.Kind != yaml.ScalarNode {
					k.ItemsScalar = false
					continue
				}
				k.Items = append(k.Items, it.Value)
			}
		default:
			k.Kind = KindOther
		}
		lc := vn.LineComment
		if lc == "" {
			lc = kn.LineComment // "key: # note" with the value on the next lines
		}
		k.Comment = trailingComment(f.text(line), lc)
		f.Keys = append(f.Keys, k)
	}
	for i := range f.Keys {
		k := &f.Keys[i]
		bound := f.closeLine
		if i+1 < len(f.Keys) {
			bound = f.Keys[i+1].Line
		}
		k.End = max(bound-1, k.Line) // keys sharing a line only occur in flow style
		for k.End > k.Line && isBlankOrComment(f.text(k.End)) {
			k.End--
		}
		k.start, k.end = f.lines[k.Line-1].start, f.lines[k.End-1].end
	}
	return f, nil
}

// parseBody reads description and Comments after the closing line.
func (f *File) parseBody(closeLine int) {
	var desc []string
	var cur *Comment
	var curText []string
	flush := func() {
		if cur != nil {
			cur.Text = trimBlankLines(curText)
			f.Comments = append(f.Comments, *cur)
			cur, curText = nil, nil
		}
	}
	for n := closeLine + 1; n <= len(f.lines); n++ {
		t := f.text(n)
		switch {
		case f.commentsLine == 0 && t == "## Comments":
			f.commentsLine = n
		case f.commentsLine == 0:
			desc = append(desc, t)
		default:
			if m := commentHeading.FindStringSubmatch(t); m != nil {
				flush()
				cur = &Comment{Time: m[1], Author: m[2], Line: n}
			} else if cur != nil {
				curText = append(curText, t)
			}
		}
	}
	flush()
	f.Description = trimBlankLines(desc)
}

func splitLines(data []byte) []span {
	var out []span
	for start := 0; start < len(data); {
		end := len(data)
		textEnd := end
		if i := bytes.IndexByte(data[start:], '\n'); i >= 0 {
			end = start + i + 1
			textEnd = end - 1
			if textEnd > start && data[textEnd-1] == '\r' {
				textEnd--
			}
		}
		out = append(out, span{start, textEnd, end})
		start = end
	}
	return out
}

func trimBlankLines(lines []string) string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func isBlankOrComment(t string) bool {
	return strings.TrimSpace(t) == "" || strings.HasPrefix(t, "#")
}

// trailingComment returns the comment at the end of line, with the whitespace
// before it, when it equals the YAML node's line comment.
// shortcut: only the key's first line is checked, a comment on a later line of
// a multi-line value is lost when the value is replaced; upgrade if it matters.
func trailingComment(line, comment string) string {
	line = strings.TrimRight(line, " \t")
	if comment == "" || !strings.HasSuffix(line, comment) {
		return ""
	}
	head := strings.TrimRight(line[:len(line)-len(comment)], " \t")
	return line[len(head):]
}
