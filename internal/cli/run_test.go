package cli

import (
	"bytes"
	"flag"
	"fmt"
	"strings"
	"testing"
)

// result is what one in-process invocation produced.
type result struct {
	code           int
	stdout, stderr string
}

// stubCommand mimics `iss new`: one list flag and positional arguments.
// It records what it was given in *got.
type stubCommand struct {
	label string
	pos   []string
}

func (s *stubCommand) command() command {
	return command{
		name:    "new",
		summary: "create a stub",
		usage:   "<title...> [flags]",
		example: `iss new "a b" --label x`,
		setup: func(fs *flag.FlagSet) func(Env, []string) int {
			fs.StringVar(&s.label, "label", "", "label to set")
			return func(env Env, args []string) int {
				s.pos = args
				fmt.Fprintln(env.Stdout, "ok")
				return 0
			}
		},
	}
}

func invoke(cmds []command, args ...string) result {
	var out, errb bytes.Buffer
	code := run(Env{
		Args:    args,
		Stdin:   strings.NewReader(""),
		Stdout:  &out,
		Stderr:  &errb,
		Version: "9.9.9",
	}, cmds)
	return result{code, out.String(), errb.String()}
}

func TestHelp(t *testing.T) {
	t.Parallel()
	stub := &stubCommand{}
	cmds := []command{stub.command()}

	// covers: CLI-2, CLI-6
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}} {
		r := invoke(cmds, args...)
		if r.code != 0 || !strings.Contains(r.stdout, "Usage:") || !strings.Contains(r.stdout, "create a stub") || r.stderr != "" {
			t.Errorf("%v: got %+v", args, r)
		}
	}

	// covers: CLI-2
	for _, args := range [][]string{{"help", "new"}, {"new", "--help"}, {"new", "x", "-h"}} {
		r := invoke(cmds, args...)
		for _, want := range []string{"iss new <title...> [flags]", "-label", "label to set", `iss new "a b" --label x`} {
			if r.code != 0 || !strings.Contains(r.stdout, want) {
				t.Errorf("%v: want %q in %+v", args, want, r)
			}
		}
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	// covers: CLI-2, CLI-6
	for _, args := range [][]string{{"version"}, {"--version"}} {
		r := invoke(nil, args...)
		if r.code != 0 || r.stdout != "iss 9.9.9\n" || r.stderr != "" {
			t.Errorf("%v: got %+v", args, r)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()
	stub := &stubCommand{}
	cmds := []command{stub.command()}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no command", nil, "Usage:"},
		{"unknown command", []string{"frob"}, `unknown command "frob"`},
		{"unknown flag", []string{"new", "--nope"}, "not defined: -nope"},
		{"flag missing value", []string{"new", "--label"}, "needs an argument"},
		{"help for unknown command", []string{"help", "frob"}, `unknown command "frob"`},
		{"version with argument", []string{"version", "extra"}, "unexpected argument"},
	}
	for _, tt := range tests {
		r := invoke(cmds, tt.args...)
		// covers: CLI-4, CLI-6
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("%s: got %+v, want exit 2, empty stdout, stderr with %q", tt.name, r, tt.want)
		}
		if len(tt.args) > 0 && !strings.HasPrefix(r.stderr, "iss: ") {
			t.Errorf("%s: stderr %q lacks the \"iss: \" prefix", tt.name, r.stderr)
		}
	}
}

func TestFlagsAnywhere(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		args      []string
		wantLabel string
		wantPos   []string
	}{
		{"flag before", []string{"new", "--label", "x", "a b"}, "x", []string{"a b"}},
		// covers: CLI-1 (the plan's `iss new "a b" --label x` example)
		{"flag after", []string{"new", "a b", "--label", "x"}, "x", []string{"a b"}},
		{"equals form", []string{"new", "a", "--label=x", "b"}, "x", []string{"a", "b"}},
		{"single dash", []string{"new", "a", "-label", "x"}, "x", []string{"a"}},
		{"between", []string{"new", "a", "--label", "x", "b", "c"}, "x", []string{"a", "b", "c"}},
		{"double dash ends flags", []string{"new", "a", "--", "--label", "x"}, "", []string{"a", "--label", "x"}},
		{"dash is positional", []string{"new", "-", "--label", "x"}, "x", []string{"-"}},
		{"no arguments", []string{"new"}, "", nil},
	}
	for _, tt := range tests {
		stub := &stubCommand{}
		r := invoke([]command{stub.command()}, tt.args...)
		// covers: CLI-1
		if r.code != 0 || stub.label != tt.wantLabel || strings.Join(stub.pos, "\x00") != strings.Join(tt.wantPos, "\x00") {
			t.Errorf("%s: code=%d label=%q pos=%q, want label=%q pos=%q (stderr %q)",
				tt.name, r.code, stub.label, stub.pos, tt.wantLabel, tt.wantPos, r.stderr)
		}
	}
}

func TestCommandExitCodePassesThrough(t *testing.T) {
	t.Parallel()
	// covers: CLI-6 (exit 1 is a command's own failure)
	failing := command{
		name: "boom",
		setup: func(fs *flag.FlagSet) func(Env, []string) int {
			return func(env Env, args []string) int { return 1 }
		},
	}
	if r := invoke([]command{failing}, "boom"); r.code != 1 {
		t.Errorf("got %+v, want exit 1", r)
	}
}

// commandNames returns the commands that `iss help` lists.
func commandNames(t *testing.T) []string {
	t.Helper()
	r := runEnv(Env{Args: []string{"help"}, Dir: t.TempDir()})
	var names []string
	_, list, _ := strings.Cut(r.stdout, "Commands:\n")
	list, _, _ = strings.Cut(list, "\n\n")
	for _, l := range strings.Split(list, "\n") {
		names = append(names, strings.Fields(l)[0])
	}
	if len(names) < 10 {
		t.Fatalf("found too few commands in `iss help`: %q", names)
	}
	return names
}

func TestEveryHelpHasAnExample(t *testing.T) {
	t.Parallel()
	// covers: CLI-2
	for _, name := range commandNames(t) {
		for _, args := range [][]string{{"help", name}, {name, "--help"}} {
			r := runEnv(Env{Args: args, Dir: t.TempDir()})
			_, ex, ok := strings.Cut(r.stdout, "\nExample:\n  ")
			if r.code != 0 || !ok || !strings.HasPrefix(ex, "iss "+name) && name != "help" {
				t.Errorf("iss %s: want exit 0 and an example starting with %q, got %d:\n%s", strings.Join(args, " "), "iss "+name, r.code, r.stdout)
			}
		}
	}
}
