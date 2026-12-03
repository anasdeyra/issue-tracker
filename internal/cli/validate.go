package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/anasdeyra/issue-tracker/internal/issue"
)

func validateCommand() command {
	return command{
		name:    "validate",
		summary: "check every Issue file and config.yml against the format",
		example: "iss validate",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) > 0 {
					return fail(env, 2, "validate takes no arguments; run \"iss help validate\"")
				}
				return runValidate(env)
			}
		},
	}
}

// runValidate implements VALC-1 to VALC-3. It reads files only: the one git
// process is the one that finds the repository root.
func runValidate(env Env) int {
	root, err := trackerRoot(env)
	if err != nil {
		return fail(env, 1, "%v", err)
	}
	entries, err := loadEntries(root)
	if err != nil {
		return fail(env, 1, "cannot read .issues/: %v", err)
	}
	files := make([]*issue.File, len(entries))
	for i, e := range entries {
		files[i] = e.File
	}
	findings, n := issue.Validate(files), len(files)

	const cfgPath = ".issues/config.yml"
	data, err := os.ReadFile(filepath.Join(root, cfgPath))
	if err == nil {
		n++ // config.yml counts as a checked file
		findings = append(findings, issue.ValidateConfig(cfgPath, data)...)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fail(env, 1, "cannot read %s: %v", cfgPath, err)
	}
	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})

	errs, warns := 0, 0
	for _, f := range findings {
		if f.Kind == issue.SevError {
			errs++
		} else {
			warns++
		}
		fmt.Fprintf(env.Stdout, "%s:%d: %s: %s\n", f.Path, f.Line, f.Kind, f.Message)
	}
	fmt.Fprintf(env.Stdout, "%d files, %d errors, %d warnings\n", n, errs, warns)
	if errs > 0 {
		return 1
	}
	return 0
}
