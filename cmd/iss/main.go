// Command iss is a git-based issue tracker.
package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"time"

	"github.com/anasdeyra/issue-tracker/internal/cli"
)

// version is set at release: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "iss: cannot read the working directory: %v\n", err)
		os.Exit(1)
	}
	os.Exit(cli.Run(cli.Env{
		Args:    os.Args[1:],
		Getenv:  os.Getenv,
		Dir:     dir,
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Now:     time.Now,
		Rand:    rand.Reader,
		Version: version,
	}))
}
