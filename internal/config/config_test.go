package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zm/buildcleaner/internal/project"
)

func TestDefaultConfigMatchesSpec(t *testing.T) {
	cfg := Default()

	if cfg.Version != 1 {
		t.Fatalf("Version = %d, want 1", cfg.Version)
	}
	if cfg.Mode != ModeDefaultClean {
		t.Fatalf("Mode = %q, want %q", cfg.Mode, ModeDefaultClean)
	}
	if cfg.Scan.MaxDepth != 8 {
		t.Fatalf("Scan.MaxDepth = %d, want 8", cfg.Scan.MaxDepth)
	}
	if cfg.Scan.FollowSymlinks {
		t.Fatal("Scan.FollowSymlinks = true, want false")
	}
	assertContains(t, cfg.Scan.IgnoreDirNames, ".git")
	assertContains(t, cfg.Scan.IgnoreDirNames, "node_modules")
	assertContains(t, cfg.Scan.IgnoreDirNames, "Library")
}

func TestLoadCreatesDefaultWhenMissingAndSavePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Mode != ModeDefaultClean {
		t.Fatalf("loaded mode = %q, want default clean", cfg.Mode)
	}

	cfg.Mode = ModeDefaultSkip
	cfg.List = []ProjectRef{{ID: "repo:abc", Name: "A", Path: "/tmp/a"}}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("saved config is empty")
	}

	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load(reloaded) error = %v", err)
	}
	if reloaded.Mode != ModeDefaultSkip {
		t.Fatalf("reloaded mode = %q, want %q", reloaded.Mode, ModeDefaultSkip)
	}
	if len(reloaded.List) != 1 || reloaded.List[0].ID != "repo:abc" {
		t.Fatalf("reloaded list = %#v, want repo:abc", reloaded.List)
	}
}

func TestShouldIncludeUsesModeSemanticsAndStableIdentity(t *testing.T) {
	repo, err := project.NewRepository(filepath.Join(t.TempDir(), "MyApp"), project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}

	cleanCfg := Default()
	if !cleanCfg.ShouldInclude(repo) {
		t.Fatal("default_clean with empty list should include repo")
	}
	cleanCfg.List = []ProjectRef{{ID: repo.ID, Name: repo.Name, Path: repo.Path}}
	if cleanCfg.ShouldInclude(repo) {
		t.Fatal("default_clean with repo in list should skip repo")
	}

	skipCfg := Default()
	skipCfg.Mode = ModeDefaultSkip
	if skipCfg.ShouldInclude(repo) {
		t.Fatal("default_skip with empty list should skip repo")
	}
	skipCfg.List = []ProjectRef{{ID: repo.ID, Name: "stale", Path: "/stale"}}
	if !skipCfg.ShouldInclude(repo) {
		t.Fatal("default_skip with matching id should include repo")
	}
}

func TestShouldIncludeFallsBackToNormalizedPath(t *testing.T) {
	repo, err := project.NewRepository(filepath.Join(t.TempDir(), "Repo"), project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}

	cfg := Default()
	cfg.List = []ProjectRef{{Path: filepath.Join(repo.Path, ".")}}
	if cfg.ShouldInclude(repo) {
		t.Fatal("default_clean should skip repo when list entry matches normalized path")
	}
}

func assertContains(t *testing.T, values []string, want string) {
	t.Helper()
	for _, value := range values {
		if value == want {
			return
		}
	}
	t.Fatalf("%q not found in %#v", want, values)
}
