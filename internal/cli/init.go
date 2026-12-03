package cli

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/anasdeyra/issue-tracker/internal/gitx"
	"github.com/anasdeyra/issue-tracker/internal/issue"
)

// agentReadme is the text of .issues/README.md (AGT-1).
//
//go:embed agentreadme.md
var agentReadme string

const agentsSnippet = `Add this to AGENTS.md or CLAUDE.md so Agents use the tracker:

  ## Issues
  Issues are Markdown files in .issues/. Read .issues/README.md before you
  create, change or close one.
`

func initCommand() command {
	return command{
		name:    "init",
		summary: "create .issues/ and its README",
		example: "iss init",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) > 0 {
					return fail(env, 2, "unexpected argument %q; run \"iss help init\"", args[0])
				}
				return runInit(env)
			}
		},
	}
}

// runInit implements INIT-1 and INIT-2. It never overwrites an existing README.
func runInit(env Env) int {
	root, err := gitx.Root(env.Dir)
	if errors.Is(err, gitx.ErrNotRepository) {
		return fail(env, 1, "not a git repository")
	}
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	dir := filepath.Join(root, ".issues")
	readme := filepath.Join(dir, "README.md")
	var created []string

	if st, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(env, 1, "cannot create .issues/: %v", err)
		}
		created = append(created, ".issues/")
	} else if err != nil || !st.IsDir() {
		return fail(env, 1, ".issues exists but is not a directory; move it away and run \"iss init\" again")
	}
	if _, err := os.Lstat(readme); errors.Is(err, os.ErrNotExist) {
		if err := issue.WriteAtomic(readme, []byte(agentReadme)); err != nil {
			return fail(env, 1, "cannot write .issues/README.md: %v", err)
		}
		created = append(created, ".issues/README.md")
	} else if err != nil {
		return fail(env, 1, "cannot read .issues/README.md: %v", err)
	}

	for _, p := range created {
		fmt.Fprintf(env.Stdout, "created %s\n", p)
	}
	if len(created) == 0 {
		fmt.Fprintln(env.Stdout, "already initialised")
	}
	fmt.Fprintf(env.Stdout, "\n%s", agentsSnippet)
	return 0
}
