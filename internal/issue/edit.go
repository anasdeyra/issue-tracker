package issue

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// plainValue matches the values written as plain scalars (FMT-21): statuses
// and timestamps.
var plainValue = regexp.MustCompile(`^[0-9A-Za-z]([0-9A-Za-z._:+-]*[0-9A-Za-z._+-])?$`)

// errUnsafe explains why a file is not edited in place (plan risk table).
func errUnsafe(format string, args ...any) error {
	return fmt.Errorf("cannot edit the Issue file safely: %s; edit it by hand and run \"iss validate\"", fmt.Sprintf(format, args...))
}

// editable checks that f can be patched line by line.
func editable(f *File) error {
	if f.Err != nil {
		return fmt.Errorf("cannot edit an invalid Issue file: %w; run \"iss validate\"", f.Err)
	}
	if f.Flow {
		return errUnsafe("the frontmatter is a flow mapping ({...})")
	}
	for _, k := range f.Keys {
		if t := f.text(k.Line); t == "" || t[0] == ' ' || t[0] == '\t' {
			return errUnsafe("the frontmatter is indented (line %d)", k.Line)
		}
	}
	return nil
}

func (f *File) eol() string {
	if f.CRLF {
		return "\r\n"
	}
	return "\n"
}

// toFileEOL converts LF text to the file's line ending style.
func (f *File) toFileEOL(s string) string {
	if f.CRLF {
		return strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}

// encodeString writes s as a YAML string, quoted only when needed (FMT-21).
func encodeString(s string) (string, error) {
	if strings.ContainsAny(s, "\r\n") {
		return "", errors.New("value must be a single line")
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return "", err
	}
	out := strings.TrimSuffix(string(b), "\n")
	if strings.Contains(out, "\n") {
		return "", errors.New("value cannot be written on one line")
	}
	return out, nil
}

// replaceLines returns Raw with bytes [start,end) replaced by repl.
func replaceLines(f *File, start, end int, repl string) []byte {
	out := make([]byte, 0, len(f.Raw)-(end-start)+len(repl))
	out = append(out, f.Raw[:start]...)
	out = append(out, repl...)
	return append(out, f.Raw[end:]...)
}

// setLine writes "key: value" in place of the key's lines, or before the
// closing --- when the key is absent (FMT-17, FMT-18, FMT-22).
func setLine(f *File, key, value string) ([]byte, error) {
	if err := editable(f); err != nil {
		return nil, err
	}
	if k := f.Key(key); k != nil {
		return replaceLines(f, k.start, k.end, key+": "+value+k.Comment+f.eol()), nil
	}
	at := f.lines[f.closeLine-1].start
	return replaceLines(f, at, at, key+": "+value+f.eol()), nil
}

// SetKey sets a scalar key and returns the new file bytes. Only that key's
// lines change; a trailing comment on its line is kept. status, created and
// reopened are written as plain scalars, other values with the YAML library's
// string encoding. Use SetLabels for labels.
func SetKey(f *File, key, value string) ([]byte, error) {
	if !plainValue.MatchString(key) {
		return nil, fmt.Errorf("invalid key %q", key)
	}
	if key == "labels" {
		return nil, errors.New("use SetLabels to set labels")
	}
	var enc string
	switch key {
	case "status", "created", "reopened":
		if !plainValue.MatchString(value) {
			return nil, fmt.Errorf("invalid %s %q", key, value)
		}
		enc = value
	default:
		var err error
		if enc, err = encodeString(value); err != nil {
			return nil, fmt.Errorf("invalid %s: %w", key, err)
		}
	}
	return setLine(f, key, enc)
}

// RemoveKey removes a key and its lines. A missing key leaves the file as is.
func RemoveKey(f *File, key string) ([]byte, error) {
	if err := editable(f); err != nil {
		return nil, err
	}
	k := f.Key(key)
	if k == nil {
		return append([]byte(nil), f.Raw...), nil
	}
	return replaceLines(f, k.start, k.end, ""), nil
}

// encodeLabels writes labels as a flow sequence, `[a, b]` (FMT-20).
func encodeLabels(labels []string) (string, error) {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, l := range labels {
		if l == "" || strings.ContainsAny(l, " \t\r\n,") {
			return "", fmt.Errorf("invalid label %q: labels are not empty and have no whitespace or comma", l)
		}
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: l})
	}
	b, err := yaml.Marshal(seq)
	if err != nil {
		return "", err
	}
	enc := strings.TrimSuffix(string(b), "\n")
	if strings.Contains(enc, "\n") {
		return "", errors.New("labels cannot be written on one line")
	}
	return enc, nil
}

// SetLabels writes the labels key in flow style (FMT-20). An empty list
// removes the key.
func SetLabels(f *File, labels []string) ([]byte, error) {
	if len(labels) == 0 {
		return RemoveKey(f, "labels")
	}
	enc, err := encodeLabels(labels)
	if err != nil {
		return nil, err
	}
	return setLine(f, "labels", enc)
}

// AppendComment adds a Comment at the end of the file (FMT-12, FMT-13).
func AppendComment(f *File, at time.Time, author, text string) ([]byte, error) {
	if f.Err != nil {
		return nil, fmt.Errorf("cannot comment on an invalid Issue file: %w; run \"iss validate\"", f.Err)
	}
	if author == "" || strings.ContainsAny(author, "\r\n") {
		return nil, errors.New("author must be one non-empty line")
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		l = strings.TrimRight(l, " \t\r")
		if commentHeading.MatchString(l) {
			l = " " + l
		}
		lines[i] = l
	}

	var b strings.Builder
	b.Write(f.Raw)
	if n := len(f.Raw); n > 0 && f.Raw[n-1] != '\n' {
		b.WriteString(f.eol())
	}
	var add strings.Builder
	if f.commentsLine == 0 {
		add.WriteString("\n## Comments\n")
	}
	fmt.Fprintf(&add, "\n### %s %s\n%s\n", at.UTC().Format(timeLayout), author, strings.Join(lines, "\n"))
	b.WriteString(f.toFileEOL(add.String()))
	return []byte(b.String()), nil
}
