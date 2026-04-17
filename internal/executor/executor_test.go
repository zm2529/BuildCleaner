package executor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zm/buildcleaner/internal/cleaners"
	"github.com/zm/buildcleaner/internal/planner"
	"github.com/zm/buildcleaner/internal/project"
)

func TestExecuteDeletesCandidatesAndReportsReclaimedBytes(t *testing.T) {
	repoPath := t.TempDir()
	mustMkdirAll(t, filepath.Join(repoPath, ".git"))
	artifact := filepath.Join(repoPath, "build")
	mustWriteFile(t, filepath.Join(artifact, "file.txt"), []byte("12345"))
	repo, _ := project.NewRepository(repoPath, project.RepoTypeGit)

	plan := planner.Plan{Projects: []planner.ProjectPlan{{Project: repo, Candidates: []cleaners.Candidate{{Path: artifact, Rule: "test:build", Risk: "safe"}}, EstimatedBytes: 5}}}

	var events []ProgressEvent
	result := Execute(plan, func(event ProgressEvent) { events = append(events, event) })

	if len(result.Projects) != 1 {
		t.Fatalf("len(result.Projects) = %d, want 1", len(result.Projects))
	}
	if result.PathsDeleted != 1 {
		t.Fatalf("PathsDeleted = %d, want 1", result.PathsDeleted)
	}
	if result.ActualReclaimedBytes != 5 {
		t.Fatalf("ActualReclaimedBytes = %d, want 5", result.ActualReclaimedBytes)
	}
	if _, err := os.Stat(artifact); !os.IsNotExist(err) {
		t.Fatalf("artifact still exists or stat error unexpected: %v", err)
	}
	if len(events) == 0 || events[len(events)-1].TotalReclaimedBytes != 5 {
		t.Fatalf("progress events = %#v, want final reclaimed 5", events)
	}
}

func TestExecuteClassifiesNotFoundAndContinues(t *testing.T) {
	repoPath := t.TempDir()
	mustMkdirAll(t, filepath.Join(repoPath, ".git"))
	existing := filepath.Join(repoPath, "dist")
	missing := filepath.Join(repoPath, "missing")
	mustWriteFile(t, filepath.Join(existing, "file.txt"), []byte("abc"))
	repo, _ := project.NewRepository(repoPath, project.RepoTypeGit)

	plan := planner.Plan{Projects: []planner.ProjectPlan{{Project: repo, Candidates: []cleaners.Candidate{
		{Path: missing, Rule: "test:missing", Risk: "safe"},
		{Path: existing, Rule: "test:dist", Risk: "safe"},
	}, EstimatedBytes: 3}}}

	result := Execute(plan, nil)

	if result.PathsDeleted != 1 {
		t.Fatalf("PathsDeleted = %d, want 1", result.PathsDeleted)
	}
	if len(result.Failures) != 1 {
		t.Fatalf("len(Failures) = %d, want 1", len(result.Failures))
	}
	if result.Failures[0].Class != FailureNotFound {
		t.Fatalf("failure class = %q, want %q", result.Failures[0].Class, FailureNotFound)
	}
	if _, err := os.Stat(existing); !os.IsNotExist(err) {
		t.Fatalf("existing artifact should have been deleted, stat err = %v", err)
	}
}

func TestExecuteAllowsExternalMatchForXcodeProjectName(t *testing.T) {
	repoPath := t.TempDir()
	mustMkdirAll(t, filepath.Join(repoPath, ".git"))
	mustMkdirAll(t, filepath.Join(repoPath, "Runner.xcodeproj"))
	externalRoot := t.TempDir()
	external := filepath.Join(externalRoot, "Runner-abc")
	mustWriteFile(t, filepath.Join(external, "file"), []byte("abc"))
	repo, _ := project.NewRepository(repoPath, project.RepoTypeGit)
	repo.Name = "AppShell"

	plan := planner.Plan{Projects: []planner.ProjectPlan{{Project: repo, Candidates: []cleaners.Candidate{{Path: external, Rule: "xcode:derived_data", External: true, Risk: "safe"}}, EstimatedBytes: 3}}}

	result := Execute(plan, nil)

	if result.PathsDeleted != 1 {
		t.Fatalf("PathsDeleted = %d, want 1", result.PathsDeleted)
	}
	if len(result.Failures) != 0 {
		t.Fatalf("Failures = %#v, want none", result.Failures)
	}
	if _, err := os.Stat(external); !os.IsNotExist(err) {
		t.Fatalf("external artifact should be deleted, stat err = %v", err)
	}
}

func TestExecuteRejectsExternalOwnershipMismatch(t *testing.T) {
	repoPath := t.TempDir()
	externalRoot := t.TempDir()
	mustMkdirAll(t, filepath.Join(repoPath, ".git"))
	external := filepath.Join(externalRoot, "OtherProject-abc")
	mustWriteFile(t, filepath.Join(external, "file"), []byte("abc"))
	repo, _ := project.NewRepository(repoPath, project.RepoTypeGit)
	repo.Name = "MyApp"

	plan := planner.Plan{Projects: []planner.ProjectPlan{{Project: repo, Candidates: []cleaners.Candidate{{Path: external, Rule: "xcode:derived_data", External: true, Risk: "safe"}}, EstimatedBytes: 3}}}

	result := Execute(plan, nil)

	if result.PathsDeleted != 0 {
		t.Fatalf("PathsDeleted = %d, want 0", result.PathsDeleted)
	}
	if len(result.Failures) != 1 || result.Failures[0].Class != FailureOwnershipMismatch {
		t.Fatalf("Failures = %#v, want ownership mismatch", result.Failures)
	}
	if _, err := os.Stat(external); err != nil {
		t.Fatalf("external artifact should remain, stat err = %v", err)
	}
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
