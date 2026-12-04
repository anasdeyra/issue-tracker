package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
)

// listFlag is a flag that may repeat, each value holding comma-separated items
// (CLI-10).
type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(v string) error {
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			*l = append(*l, p)
		}
	}
	return nil
}

func newCommand() command {
	return command{
		name:    "new",
		summary: "create an Issue",
		usage:   "<title...> [flags]",
		example: `iss new Login fails with a plus sign --label bug --assignee anas`,
		setup: func(fl *flag.FlagSet) func(Env, []string) int {
			var labels listFlag
			var assignee, body, bodyFile string
			fl.Var(&labels, "label", "label to set; repeat or separate with commas")
			fl.StringVar(&assignee, "assignee", "", "who works on it")
			fl.StringVar(&body, "body", "", "description text")
			fl.StringVar(&bodyFile, "body-file", "", "read the description from a file; - reads stdin")
			return func(env Env, args []string) int {
				given := map[string]bool{}
				fl.Visit(func(f *flag.Flag) { given[f.Name] = true })
				if given["body"] && given["body-file"] {
					return fail(env, 2, "use --body or --body-file, not both; run \"iss help new\"")
				}
				return runNew(env, args, issue.New{Labels: labels, Assignee: assignee, Body: body}, given["body-file"], bodyFile)
			}
		},
	}
}

// runNew implements NEW-2 to NEW-4. n carries the flag values; readBody says
// the description comes from bodyFile.
func runNew(env Env, args []string, n issue.New, readBody bool, bodyFile string) int {
	n.Title = strings.Join(args, " ")
	switch {
	case strings.TrimSpace(n.Title) == "":
		return fail(env, 2, "title is empty; run \"iss help new\"")
	case strings.ContainsAny(n.Title, "\r\n"):
		return fail(env, 2, "title must be a single line; run \"iss help new\"")
	case strings.ContainsAny(n.Assignee, "\r\n"):
		return fail(env, 2, "assignee must be a single line; run \"iss help new\"")
	}
	for _, l := range n.Labels {
		if strings.ContainsAny(l, " \t\r\n") {
			return fail(env, 2, "label %q must not contain whitespace; run \"iss help new\"", l)
		}
	}
	if readBody {
		b, err := readBodyFile(env, bodyFile)
		if err != nil {
			return fail(env, 1, "cannot read the body: %v", err)
		}
		n.Body = b
	}

	root, err := trackerRoot(env)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	entries, err := loadEntries(root)
	if err != nil {
		return fail(env, 1, "cannot read .issues/: %v", err)
	}
	refs, err := gitx.Refs(root)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	history, err := gitx.AddedIssueFiles(root)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	irefs := make([]issue.Ref, len(refs))
	for i, r := range refs {
		irefs[i] = issue.Ref(r)
	}
	known, reserved := knownIDs(entries, history), issue.ReservedWords(irefs)

	n.Created = env.Now()
	slug := issue.Slug(n.Title)
	for {
		n.ID = issue.Generate(env.Rand, known, reserved)
		data, err := issue.RenderNew(n)
		if err != nil {
			return fail(env, 2, "%v", err)
		}
		name := n.ID + ".md"
		if slug != "" {
			name = n.ID + "-" + slug + ".md"
		}
		err = createExclusive(filepath.Join(root, ".issues", name), data)
		if errors.Is(err, fs.ErrExist) { // ID-8: reject this candidate and draw again
			known = issue.SortIDs(append(known, n.ID))
			continue
		}
		if err != nil {
			return fail(env, 1, "cannot write .issues/%s: %v", name, err)
		}
		fmt.Fprintf(env.Stdout, "%s .issues/%s\n", n.ID, name)
		return 0
	}
}

func readBodyFile(env Env, path string) (string, error) {
	if path == "-" {
		b, err := io.ReadAll(env.Stdin)
		return string(b), err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(env.Dir, path)
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

// createExclusive writes a new file and fails with fs.ErrExist when the path
// is taken (ID-8). A failed write removes the partial file (NFR-3).
// shortcut: no temp file and rename (FMT-23), because O_EXCL needs the final
// name; a crash mid-write could leave a partial new Issue that validate flags.
func createExclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		// Windows reports "is a directory" instead of ErrExist when a directory holds the name.
		if _, serr := os.Lstat(path); serr == nil {
			return fs.ErrExist
		}
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
