package project

import (
	"path/filepath"
	"testing"
)

func TestNormalizePathReturnsAbsoluteCleanPath(t *testing.T) {
	base := t.TempDir()
	raw := filepath.Join(base, "foo", "..", "repo", ".")

	got, err := NormalizePath(raw)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}

	want := filepath.Join(base, "repo")
	if got != want {
		t.Fatalf("NormalizePath() = %q, want %q", got, want)
	}
}

func TestIDForPathIsStableAcrossEquivalentPaths(t *testing.T) {
	base := t.TempDir()
	p1 := filepath.Join(base, "repo")
	p2 := filepath.Join(base, "repo", ".")

	id1, err := IDForPath(p1)
	if err != nil {
		t.Fatalf("IDForPath(%q) error = %v", p1, err)
	}
	id2, err := IDForPath(p2)
	if err != nil {
		t.Fatalf("IDForPath(%q) error = %v", p2, err)
	}

	if id1 == "" {
		t.Fatal("IDForPath() returned empty id")
	}
	if id1 != id2 {
		t.Fatalf("equivalent paths produced different ids: %q vs %q", id1, id2)
	}
}

func TestNewRepositoryPopulatesIdentityAndName(t *testing.T) {
	base := t.TempDir()
	repoPath := filepath.Join(base, "ExampleApp")

	repo, err := NewRepository(repoPath, RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}

	if repo.Name != "ExampleApp" {
		t.Fatalf("repo.Name = %q, want %q", repo.Name, "ExampleApp")
	}
	if repo.RepoType != RepoTypeGit {
		t.Fatalf("repo.RepoType = %q, want %q", repo.RepoType, RepoTypeGit)
	}
	if repo.ID == "" {
		t.Fatal("repo.ID should not be empty")
	}
}
