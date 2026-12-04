// Package gitx runs git and parses its output. It returns raw data; the rules
// that interpret it live in package issue.
package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNotRepository is returned when a directory is not inside a git repository.
var ErrNotRepository = errors.New("not a git repository")

// Error is a failed git command. It keeps git's exit code and stderr (GIT-3).
type Error struct {
	Args     []string
	ExitCode int
	Stderr   string
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("git %s: exit status %d", strings.Join(e.Args, " "), e.ExitCode)
	if s := strings.TrimSpace(e.Stderr); s != "" {
		msg += ": " + s
	}
	return msg
}

// Run runs `git args...` in dir and returns its stdout. git is started
// directly with an argument array, never through a shell (GIT-1). A non-zero
// exit gives an *Error; a git that cannot start gives the underlying error.
func Run(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	// LC_ALL=C keeps git's messages in English so callers can recognise them.
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, &Error{Args: args, ExitCode: exit.ExitCode(), Stderr: stderr.String()}
		}
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// Root returns the top of the working tree that contains dir (CLI-3), or
// ErrNotRepository.
func Root(dir string) (string, error) {
	out, err := Run(dir, "rev-parse", "--show-toplevel")
	var ge *Error
	if errors.As(err, &ge) && strings.Contains(strings.ToLower(ge.Stderr), "not a git repository") {
		return "", ErrNotRepository
	}
	if err != nil {
		return "", err
	}
	// git prints forward slashes on Windows; Clean converts them.
	return filepath.Clean(strings.TrimSuffix(string(out), "\n")), nil
}
