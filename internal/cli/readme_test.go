package cli

import (
	"os"
	"strings"
	"testing"
)

// The README is the user documentation: it must keep pace with the commands
// and state the compatibility promises.
func TestReadmeDocumentsTheCLI(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(b)

	// covers: CLI-2
	for _, name := range commandNames(t) {
		if name != "help" && name != "version" && !strings.Contains(readme, "`iss "+name) {
			t.Errorf("README does not mention the command `iss %s`", name)
		}
	}
	// covers: ENV-2, NFR-5
	for _, c := range []struct{ what, want string }{
		{"minimum git version", "git 1.8.4"},
		{"format version", "format version 1"},
		{"install command", "go install github.com/anasdeyra/issue-tracker/cmd/iss@latest"},
		{"Closing Commit convention", "Closes: "},
		{"stale branches", "git fetch --prune"},
		{"conflict markers to search for", "<<<<<<<"},
	} {
		if !strings.Contains(readme, c.want) {
			t.Errorf("README does not contain %q (%s)", c.want, c.what)
		}
	}
}
