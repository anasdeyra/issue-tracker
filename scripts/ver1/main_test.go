package main

import (
	"reflect"
	"testing"
)

func TestRequirementIDs(t *testing.T) {
	// covers: VER-1
	srd := `## 4
- **ENV-1** text mentioning ST-9 in passing
- **NFR-1 Performance.** text
| ID | Kind |
|---|---|
| VAL-1 | error | see FMT-3 |
| PR1 | NEW-4, ID-8 |
`
	got := requirementIDs(srd)
	want := []string{"ENV-1", "NFR-1", "VAL-1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("requirementIDs = %v, want %v", got, want)
	}
}

func TestCitedIDs(t *testing.T) {
	// covers: VER-1
	src := `package x
// covers: ENV-1, ST-5 rule 3
func TestA(t *testing.T) {
	// a comment without the marker mentions FMT-3
	// covers: VAL-1: and some words, PR9
}
`
	got := citedIDs(src)
	want := []string{"ENV-1", "ST-5", "VAL-1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("citedIDs = %v, want %v", got, want)
	}
}
