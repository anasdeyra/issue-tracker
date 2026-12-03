package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestBuildDependencies(t *testing.T) {
	// covers: ENV-3
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "../../...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if !strings.HasPrefix(pkg, "github.com/anasdeyra/issue-tracker") && pkg != "go.yaml.in/yaml/v3" {
			t.Errorf("build dependency %s is neither the standard library nor go.yaml.in/yaml/v3", pkg)
		}
	}
}

// Whether the tests pass on every operating system can only be shown by running
// them there, so this test checks that the CI workflow does.
func TestCIRunsOnThreeOperatingSystems(t *testing.T) {
	// covers: NFR-2, VER-4
	data, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs struct {
			Test struct {
				Strategy struct {
					Matrix struct{ OS []string }
				}
				Steps []struct {
					If  string `yaml:"if"`
					Run string
				}
			}
		}
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	job := wf.Jobs.Test
	if want := []string{"ubuntu-latest", "macos-latest", "windows-latest"}; !slices.Equal(job.Strategy.Matrix.OS, want) {
		t.Errorf("matrix os = %v, want %v", job.Strategy.Matrix.OS, want)
	}
	for run, cond := range map[string]string{
		`test -z "$(gofmt -l .)"`: "matrix.os == 'ubuntu-latest'",
		"go vet ./...":            "matrix.os == 'ubuntu-latest'",
		"go test -race ./...":     "matrix.os == 'ubuntu-latest'",
		"go test ./...":           "matrix.os != 'ubuntu-latest'",
	} {
		found := false
		for _, s := range job.Steps {
			found = found || s.Run == run && s.If == cond
		}
		if !found {
			t.Errorf("no step runs %q if %s", run, cond)
		}
	}
}
