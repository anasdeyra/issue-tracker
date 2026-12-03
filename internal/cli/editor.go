package cli

import (
	"os/exec"
	"runtime"
	"strings"
)

// editorString is the editor command line: $VISUAL, then $EDITOR, then vi on
// Unix and notepad on Windows (CLI-9).
func editorString(getenv func(string) string) string {
	if getenv != nil {
		for _, k := range []string{"VISUAL", "EDITOR"} {
			if v := getenv(k); strings.TrimSpace(v) != "" {
				return v
			}
		}
	}
	if runtime.GOOS == "windows" {
		return "notepad"
	}
	return "vi"
}

// splitEditor splits a Windows editor string on spaces outside double quotes;
// the quotes themselves are dropped (CLI-9).
func splitEditor(s string) []string {
	var parts []string
	var cur strings.Builder
	quoted, started := false, false
	for _, r := range s {
		switch {
		case r == '"':
			quoted, started = !quoted, true
		case r == ' ' && !quoted:
			if started {
				parts = append(parts, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if started {
		parts = append(parts, cur.String())
	}
	return parts
}

// runEditor opens file in the user's editor and waits for it. On Unix it runs
// as git does, through the shell (CLI-9).
func runEditor(env Env, file string) error {
	editor := editorString(env.Getenv)
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		parts := splitEditor(editor)
		cmd = exec.Command(parts[0], append(parts[1:], file)...)
	} else {
		cmd = exec.Command("sh", "-c", editor+` "$1"`, "sh", file)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = env.Stdin, env.Stdout, env.Stderr
	return cmd.Run()
}
