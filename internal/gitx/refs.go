package gitx

import (
	"errors"
	"strings"
)

// Ref is a git ref and, for a symbolic ref such as refs/remotes/origin/HEAD,
// the ref it points to.
type Ref struct {
	Name   string // full name, for example "refs/heads/main"
	Symref string // empty unless the ref is symbolic
}

// Refs returns every ref under refs/heads and refs/remotes with its symref
// target, in one git process. A repository with no commits has none.
func Refs(root string) ([]Ref, error) {
	out, err := Run(root, "for-each-ref", "--format=%(refname)%00%(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	var refs []Ref
	for _, line := range strings.Split(string(out), "\n") {
		if line == "" {
			continue
		}
		name, sym, _ := strings.Cut(line, "\x00")
		refs = append(refs, Ref{Name: name, Symref: sym})
	}
	return refs, nil
}

// UserName returns `git config user.name`, or "" when it is not set.
func UserName(root string) (string, error) {
	out, err := Run(root, "config", "--get", "user.name")
	var ge *Error
	if errors.As(err, &ge) && ge.ExitCode == 1 { // git's code for an unset key
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Checkout runs `git checkout args...` in root. It is the only git command that
// changes repository state, and only `iss start` calls it (ENV-5). A failure
// is an *Error that carries git's stderr.
func Checkout(root string, args ...string) error {
	_, err := Run(root, append([]string{"checkout"}, args...)...)
	return err
}
