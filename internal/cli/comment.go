package cli

import (
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
)

func commentCommand() command {
	return command{
		name:    "comment",
		summary: "append a Comment to an Issue",
		usage:   "<id> [text...] [flags]",
		example: `iss comment a3f9k Works on main now`,
		setup: func(fl *flag.FlagSet) func(Env, []string) int {
			var file, author string
			fl.StringVar(&file, "file", "", "read the text from a file; - reads stdin")
			fl.StringVar(&author, "author", "", "author; default is git config user.name")
			return func(env Env, args []string) int {
				if len(args) == 0 {
					return fail(env, 2, "comment takes an Issue ID and text; run \"iss help comment\"")
				}
				given := false
				fl.Visit(func(f *flag.Flag) { given = given || f.Name == "file" })
				if given && len(args) > 1 {
					return fail(env, 2, "use text arguments or --file, not both; run \"iss help comment\"")
				}
				text := strings.Join(args[1:], " ")
				if given {
					b, err := readBodyFile(env, file)
					if err != nil {
						return fail(env, 1, "cannot read the text: %v", err)
					}
					text = b
				}
				if text = strings.Trim(text, "\r\n"); strings.TrimSpace(text) == "" {
					return fail(env, 2, "comment text is empty; run \"iss help comment\"")
				}
				return runComment(env, args[0], text, author)
			}
		},
	}
}

// commentAuthor is --author, else git config user.name (CLI-8).
func commentAuthor(root, flagAuthor string) (string, error) {
	if a := strings.TrimSpace(flagAuthor); a != "" {
		return a, nil
	}
	a, err := gitx.UserName(root)
	if err != nil {
		return "", err
	}
	if a == "" {
		return "", errors.New("no author; set git user.name or pass --author")
	}
	return a, nil
}

// now is the current UTC time truncated to seconds (CLI-7).
func now(env Env) time.Time { return env.Now().UTC().Truncate(time.Second) }

// runComment implements COM-2.
func runComment(env Env, arg, text, flagAuthor string) int {
	root, e, err := loadOne(env, arg)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	author, err := commentAuthor(root, flagAuthor)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	data, err := issue.AppendComment(e.File, now(env), author, text)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	if err := writeIssue(root, e, data); err != nil {
		return fail(env, 1, "%v", err)
	}
	fmt.Fprintln(env.Stdout, e.Path)
	return 0
}
