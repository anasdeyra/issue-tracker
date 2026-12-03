// Command ver1 checks SRD requirement VER-1: every requirement ID in the SRD
// is cited by a `covers:` comment in a Go test file, and every cited ID exists.
//
//	go run ./scripts/ver1 [srd.md [repository root]]
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	idPattern = regexp.MustCompile(`[A-Z]+-\d+`)
	// A requirement is defined as a bold ID at the start of a list item, or as
	// the first cell of a table row. Other mentions of an ID do not define it.
	definition = regexp.MustCompile(`(?m)^(?:- \*\*|\| )([A-Z]+-\d+)\b`)
	covers     = regexp.MustCompile(`//\s*covers:(.*)`)
)

// requirementIDs returns the sorted IDs the SRD defines.
func requirementIDs(srd string) []string {
	set := map[string]bool{}
	for _, m := range definition.FindAllStringSubmatch(srd, -1) {
		set[m[1]] = true
	}
	return sortedKeys(set)
}

// citedIDs returns the sorted IDs named after `covers:` in Go source.
func citedIDs(src string) []string {
	set := map[string]bool{}
	for _, m := range covers.FindAllStringSubmatch(src, -1) {
		for _, id := range idPattern.FindAllString(m[1], -1) {
			set[id] = true
		}
	}
	return sortedKeys(set)
}

func sortedKeys(set map[string]bool) []string {
	var out []string
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func main() {
	srdPath, root := "docs/srd.md", "."
	if len(os.Args) > 1 {
		srdPath = os.Args[1]
	}
	if len(os.Args) > 2 {
		root = os.Args[2]
	}
	srd, err := os.ReadFile(srdPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ver1:", err)
		os.Exit(2)
	}
	cited := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, "_test.go") {
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, id := range citedIDs(string(src)) {
				cited[id] = true
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "ver1:", err)
		os.Exit(2)
	}

	ids := requirementIDs(string(srd))
	bad := 0
	for _, id := range ids {
		if !cited[id] {
			fmt.Printf("not covered by any test: %s\n", id)
			bad++
		}
		delete(cited, id)
	}
	for _, id := range sortedKeys(cited) {
		fmt.Printf("cited by a test but not in the SRD: %s\n", id)
		bad++
	}
	if bad > 0 {
		os.Exit(1)
	}
	fmt.Printf("VER-1: all %d requirement IDs are cited by a test\n", len(ids))
}
