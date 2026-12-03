// Package cli parses arguments, dispatches commands and prints results.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

// Env is everything a command may touch outside its own arguments, so tests
// can run commands in process (VER-2). Commands must not read globals.
type Env struct {
	Args    []string // command line without the program name
	Getenv  func(string) string
	Dir     string // working directory
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Now     func() time.Time
	Rand    io.Reader
	Version string // "dev" unless set at release with -ldflags
}

// command is one `iss` subcommand. setup declares the command's flags on fs
// and returns the function that runs it with the positional arguments.
type command struct {
	name    string
	summary string
	usage   string // arguments after the name, for example "<title...> [flags]"
	example string
	setup   func(fs *flag.FlagSet) func(env Env, args []string) int
}

// Run executes one `iss` invocation and returns its exit code (CLI-6).
func Run(env Env) int {
	return run(env, []command{initCommand(), newCommand(), listCommand(), showCommand(), startCommand(), editCommand(), commentCommand(), statusCommand(), closeCommand(), reopenCommand(), syncCommand(), validateCommand(), reidCommand()}) // later tasks add their commands here
}

func run(env Env, cmds []command) int {
	var all []command
	// help lists every command, itself included, so it reads `all` when it runs.
	all = append(cmds, versionCommand(), command{
		name:    "help",
		summary: "show help for iss or one command",
		usage:   "[command]",
		example: "iss help new",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int { return help(env, all, args) }
		},
	})

	if len(env.Args) == 0 {
		printUsage(env.Stderr, all)
		return 2
	}
	name, args := env.Args[0], env.Args[1:]
	switch name {
	case "--version":
		name = "version"
	case "-h", "--help":
		name = "help"
	}
	c := find(all, name)
	if c == nil {
		return fail(env, 2, "unknown command %q; run \"iss help\"", name)
	}
	return dispatch(env, *c, args)
}

func versionCommand() command {
	return command{
		name:    "version",
		summary: "print the iss version",
		example: "iss version",
		setup: func(*flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int {
				if len(args) > 0 {
					return fail(env, 2, "unexpected argument %q; run \"iss help version\"", args[0])
				}
				fmt.Fprintf(env.Stdout, "iss %s\n", env.Version)
				return 0
			}
		},
	}
}

func find(cmds []command, name string) *command {
	for i := range cmds {
		if cmds[i].name == name {
			return &cmds[i]
		}
	}
	return nil
}

// fail prints an error on stderr (CLI-4) and returns the exit code.
func fail(env Env, code int, format string, a ...any) int {
	fmt.Fprintf(env.Stderr, "iss: %s\n", fmt.Sprintf(format, a...))
	return code
}

func dispatch(env Env, c command, args []string) int {
	fs := flag.NewFlagSet(c.name, flag.ContinueOnError)
	fs.SetOutput(io.Discard) // errors are reported here, in the CLI-4 form
	runCmd := c.setup(fs)
	pos, err := parseFlags(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		printCommandHelp(env.Stdout, c, fs)
		return 0
	}
	if err != nil {
		return fail(env, 2, "%v; run \"iss help %s\"", err, c.name)
	}
	return runCmd(env, pos)
}

// parseFlags parses fs from args and returns the positional arguments. Unlike
// flag.FlagSet.Parse alone, flags may follow positional arguments (CLI-1).
// shortcut: a flag value of exactly "--" ends flag parsing early, rare enough; upgrade to a custom parser if it matters.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if n := len(args) - len(rest); n > 0 && args[n-1] == "--" {
			return append(pos, rest...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

func help(env Env, cmds []command, args []string) int {
	switch len(args) {
	case 0:
		printUsage(env.Stdout, cmds)
		return 0
	case 1:
		c := find(cmds, args[0])
		if c == nil {
			return fail(env, 2, "unknown command %q; run \"iss help\"", args[0])
		}
		fs := flag.NewFlagSet(c.name, flag.ContinueOnError)
		c.setup(fs)
		printCommandHelp(env.Stdout, *c, fs)
		return 0
	}
	return fail(env, 2, "help takes at most one command; run \"iss help\"")
}

func printUsage(w io.Writer, cmds []command) {
	fmt.Fprint(w, "iss is a git-based issue tracker.\n\nUsage:\n  iss <command> [arguments] [flags]\n\nCommands:\n")
	width := 0
	for _, c := range cmds {
		width = max(width, len(c.name))
	}
	for _, c := range cmds {
		fmt.Fprintf(w, "  %-*s  %s\n", width, c.name, c.summary)
	}
	fmt.Fprint(w, "\nRun \"iss help <command>\" for details and an example.\n")
}

func printCommandHelp(w io.Writer, c command, fs *flag.FlagSet) {
	fmt.Fprintf(w, "Usage:\n  %s\n\n%s\n", strings.TrimSpace("iss "+c.name+" "+c.usage), c.summary)
	if hasFlags(fs) {
		fmt.Fprint(w, "\nFlags:\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	fmt.Fprintf(w, "\nExample:\n  %s\n", c.example)
}

func hasFlags(fs *flag.FlagSet) bool {
	found := false
	fs.VisitAll(func(*flag.Flag) { found = true })
	return found
}
