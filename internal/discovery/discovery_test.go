package discovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zm/buildcleaner/internal/config"
	"github.com/zm/buildcleaner/internal/project"
)

func TestDiscoverFindsRepositoryRootsAndTechStacks(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "repos")
	cfg := config.Default().Scan

	repos, err := Discover([]string{root}, cfg)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}

	if len(repos) != 6 {
		t.Fatalf("len(repos) = %d, want 6", len(repos))
	}

	assertRepoHasTech(t, repos, "flutter_app", project.TechFlutter)
	assertRepoHasTech(t, repos, "flutter_app", project.TechApple)
	assertRepoHasTech(t, repos, "flutter_app", project.TechAndroid)
	assertRepoHasTech(t, repos, "xcode_app", project.TechApple)
	assertRepoHasTech(t, repos, "python_proj", project.TechPython)
	assertRepoHasTech(t, repos, "rust_crate", project.TechRust)
	assertRepoHasTech(t, repos, "cmake_proj", project.TechCPP)
	assertRepoHasTech(t, repos, "node_app", project.TechNode)
}

func TestDiscoverSkipsIgnoredDirectories(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "noisy")
	cfg := config.Default().Scan

	repos, err := Discover([]string{root}, cfg)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if len(repos) != 0 {
		t.Fatalf("len(repos) = %d, want 0 because node_modules should be ignored", len(repos))
	}
}

func TestDiscoverStopsAtRepositoryRootForNestedRepositories(t *testing.T) {
	base := t.TempDir()
	repoRoot := filepath.Join(base, "outer")
	nested := filepath.Join(repoRoot, "nested")
	mustMkdirAll(t, filepath.Join(repoRoot, ".git"))
	mustMkdirAll(t, filepath.Join(nested, ".git"))

	repos, err := Discover([]string{base}, config.Default().Scan)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("len(repos) = %d, want 1", len(repos))
	}
	if repos[0].Name != "outer" {
		t.Fatalf("repo name = %q, want outer", repos[0].Name)
	}
}

func assertRepoHasTech(t *testing.T, repos []project.Repository, name string, want project.TechStack) {
	t.Helper()
	for _, repo := range repos {
		if repo.Name != name {
			continue
		}
		for _, tech := range repo.TechStacks {
			if tech == want {
				return
			}
		}
		t.Fatalf("repo %q tech stacks = %#v, want %q", name, repo.TechStacks, want)
	}
	t.Fatalf("repo %q not found", name)
}

func mustMkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", path, err)
	}
}

func TestDiscoverWithProgressReportsVisitedPaths(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "repos")
	var visited []string
	_, err := DiscoverWithProgress([]string{root}, config.Default().Scan, func(path string) {
		visited = append(visited, path)
	})
	if err != nil {
		t.Fatalf("DiscoverWithProgress() error = %v", err)
	}
	if len(visited) == 0 {
		t.Fatal("visited paths = 0, want progress callbacks")
	}
	foundRoot := false
	for _, path := range visited {
		if strings.Contains(path, filepath.Join("testdata", "repos")) {
			foundRoot = true
			break
		}
	}
	if !foundRoot {
		t.Fatalf("visited = %#v, want root path progress", visited)
	}
}
