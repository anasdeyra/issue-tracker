package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// GoReleaser itself only runs on a release tag, so this test keeps its
// configuration honest on every CI run.
func TestReleaseConfig(t *testing.T) {
	// covers: ENV-1
	data, err := os.ReadFile("../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Builds []struct {
			Main    string
			Env     []string
			Goos    []string
			Goarch  []string
			Ldflags []string
		}
		Archives []struct {
			Overrides []struct {
				Goos    string
				Formats []string
			} `yaml:"format_overrides"`
		}
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Builds) != 1 {
		t.Fatalf("want one build, got %d", len(cfg.Builds))
	}
	b := cfg.Builds[0]
	if b.Main != "./cmd/iss" {
		t.Errorf("main = %q, want ./cmd/iss", b.Main)
	}
	if !slices.Contains(b.Env, "CGO_ENABLED=0") {
		t.Errorf("env = %v, want CGO_ENABLED=0", b.Env)
	}
	slices.Sort(b.Goos)
	slices.Sort(b.Goarch)
	if !slices.Equal(b.Goos, []string{"darwin", "linux", "windows"}) || !slices.Equal(b.Goarch, []string{"amd64", "arm64"}) {
		t.Errorf("targets = %v x %v, want linux, darwin, windows x amd64, arm64", b.Goos, b.Goarch)
	}
	if !strings.Contains(strings.Join(b.Ldflags, " "), "-X main.version={{.Version}}") {
		t.Errorf("ldflags = %v, want -X main.version={{.Version}}", b.Ldflags)
	}
	if len(cfg.Archives) != 1 || len(cfg.Archives[0].Overrides) != 1 ||
		cfg.Archives[0].Overrides[0].Goos != "windows" || !slices.Equal(cfg.Archives[0].Overrides[0].Formats, []string{"zip"}) {
		t.Errorf("archives = %+v, want a zip override for windows", cfg.Archives)
	}

	wf, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		On struct {
			Push struct{ Tags []string }
		}
	}
	if err := yaml.Unmarshal(wf, &w); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.On.Push.Tags, []string{"v*"}) {
		t.Errorf("release workflow tags = %v, want [v*]", w.On.Push.Tags)
	}
}
