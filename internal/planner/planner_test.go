package planner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zm/buildcleaner/internal/project"
)

func TestBuildProjectPlanIncludesLocalAndAssociatedExternalArtifacts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	repoPath := filepath.Join(home, "code", "MyApp")
	mustMkdirAll(t, filepath.Join(repoPath, ".git"))
	mustMkdirAll(t, filepath.Join(repoPath, "MyApp.xcodeproj"))
	mustWriteFile(t, filepath.Join(repoPath, "build", "artifact.bin"), []byte("12345"))

	derivedMatch := filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData", "MyApp-abc123")
	derivedOther := filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData", "Other-zzz")
	mustWriteFile(t, filepath.Join(derivedMatch, "Build", "Products", "app"), []byte("1234567"))
	mustWriteFile(t, filepath.Join(derivedOther, "Build", "Products", "app"), []byte("xx"))

	repo, err := project.NewRepository(repoPath, project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}
	repo.TechStacks = []project.TechStack{project.TechApple}

	plan, err := BuildProjectPlan(repo)
	if err != nil {
		t.Fatalf("BuildProjectPlan() error = %v", err)
	}

	if len(plan.Candidates) != 2 {
		t.Fatalf("len(plan.Candidates) = %d, want 2", len(plan.Candidates))
	}

	assertHasCandidate(t, plan, filepath.Join(repoPath, "build"), false, "apple:build")
	assertHasCandidate(t, plan, derivedMatch, true, "xcode:derived_data")

	for _, candidate := range plan.Candidates {
		if candidate.Path == derivedOther {
			t.Fatalf("unexpected unrelated derived data candidate: %q", candidate.Path)
		}
	}
	if plan.EstimatedBytes <= 0 {
		t.Fatalf("EstimatedBytes = %d, want > 0", plan.EstimatedBytes)
	}
}

func TestBuildProjectPlanDeduplicatesNestedCandidates(t *testing.T) {
	repoPath := t.TempDir()
	mustMkdirAll(t, filepath.Join(repoPath, ".git"))
	mustWriteFile(t, filepath.Join(repoPath, "build", "CMakeFiles", "state"), []byte("123"))
	mustWriteFile(t, filepath.Join(repoPath, "build", "artifact.o"), []byte("456"))

	repo, err := project.NewRepository(repoPath, project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}
	repo.TechStacks = []project.TechStack{project.TechCPP}

	plan, err := BuildProjectPlan(repo)
	if err != nil {
		t.Fatalf("BuildProjectPlan() error = %v", err)
	}

	if len(plan.Candidates) != 1 {
		t.Fatalf("len(plan.Candidates) = %d, want 1", len(plan.Candidates))
	}
	if plan.Candidates[0].Path != filepath.Join(repoPath, "build") {
		t.Fatalf("candidate path = %q, want build dir", plan.Candidates[0].Path)
	}
}

func TestBuildAggregatesProjects(t *testing.T) {
	repoAPath := t.TempDir()
	repoBPath := t.TempDir()
	mustMkdirAll(t, filepath.Join(repoAPath, ".git"))
	mustMkdirAll(t, filepath.Join(repoBPath, ".git"))
	mustWriteFile(t, filepath.Join(repoAPath, "dist", "bundle.js"), []byte("aaa"))
	mustWriteFile(t, filepath.Join(repoBPath, "target", "debug", "app"), []byte("bbbb"))

	repoA, _ := project.NewRepository(repoAPath, project.RepoTypeGit)
	repoA.TechStacks = []project.TechStack{project.TechNode}
	repoB, _ := project.NewRepository(repoBPath, project.RepoTypeGit)
	repoB.TechStacks = []project.TechStack{project.TechRust}

	plan, err := Build([]project.Repository{repoA, repoB})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	if len(plan.Projects) != 2 {
		t.Fatalf("len(plan.Projects) = %d, want 2", len(plan.Projects))
	}
	if plan.TotalEstimatedBytes <= 0 {
		t.Fatalf("TotalEstimatedBytes = %d, want > 0", plan.TotalEstimatedBytes)
	}
}

func assertHasCandidate(t *testing.T, plan ProjectPlan, path string, external bool, rule string) {
	t.Helper()
	for _, candidate := range plan.Candidates {
		if candidate.Path == path {
			if candidate.External != external {
				t.Fatalf("candidate %q external = %v, want %v", path, candidate.External, external)
			}
			if candidate.Rule != rule {
				t.Fatalf("candidate %q rule = %q, want %q", path, candidate.Rule, rule)
			}
			return
		}
	}
	t.Fatalf("candidate %q not found in %#v", path, plan.Candidates)
}

func mustMkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", path, err)
	}
}

func mustWriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}

func TestBuildProjectPlanPrefersWholeArchBuildDirectory(t *testing.T) {
	repoPath := t.TempDir()
	mustMkdirAll(t, filepath.Join(repoPath, ".git"))
	archBuild := filepath.Join(repoPath, "thirdparty", "openssl", "arm64-v8a-build")
	mustWriteFile(t, filepath.Join(archBuild, "obj", "libcrypto.a"), []byte("1234567890"))
	mustWriteFile(t, filepath.Join(archBuild, "build", "nested.txt"), []byte("123"))

	repo, err := project.NewRepository(repoPath, project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}
	repo.TechStacks = []project.TechStack{project.TechAndroid, project.TechCPP}

	plan, err := BuildProjectPlan(repo)
	if err != nil {
		t.Fatalf("BuildProjectPlan() error = %v", err)
	}

	if len(plan.Candidates) != 1 {
		t.Fatalf("len(plan.Candidates) = %d, want 1", len(plan.Candidates))
	}
	if plan.Candidates[0].Path != archBuild {
		t.Fatalf("candidate path = %q, want %q", plan.Candidates[0].Path, archBuild)
	}
	if plan.EstimatedBytes != 13 {
		t.Fatalf("EstimatedBytes = %d, want 13", plan.EstimatedBytes)
	}
}
