package executor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zm/buildcleaner/internal/planner"
)

type FailureClass string

const (
	FailureNotFound          FailureClass = "not_found"
	FailurePermissionDenied  FailureClass = "permission_denied"
	FailureDeleteFailed      FailureClass = "delete_failed"
	FailureOwnershipMismatch FailureClass = "ownership_mismatch"
)

type Failure struct {
	ProjectID string
	Path      string
	Rule      string
	Class     FailureClass
	Err       string
}

type ProjectResult struct {
	ProjectID            string
	ProjectName          string
	DeletedPaths         int
	ActualReclaimedBytes int64
}

type Result struct {
	Projects             []ProjectResult
	PathsDeleted         int
	ActualReclaimedBytes int64
	Failures             []Failure
}

type ProgressEvent struct {
	ProjectIndex        int
	ProjectCount        int
	ProjectName         string
	ProjectStep         int
	ProjectStepCount    int
	Rule                string
	ProjectReclaimed    int64
	TotalReclaimedBytes int64
}

func Execute(plan planner.Plan, progress func(ProgressEvent)) Result {
	result := Result{Projects: make([]ProjectResult, 0, len(plan.Projects))}
	totalReclaimed := int64(0)

	for projectIndex, projectPlan := range plan.Projects {
		projectResult := ProjectResult{ProjectID: projectPlan.Project.ID, ProjectName: projectPlan.Project.Name}
		associationNames := associatedNames(projectPlan.Project.Name, projectPlan.Project.Path)
		for stepIndex, candidate := range projectPlan.Candidates {
			reclaimed, failure := deleteCandidate(associationNames, candidate.Path, candidate.External)
			if failure != nil {
				result.Failures = append(result.Failures, Failure{
					ProjectID: projectPlan.Project.ID,
					Path:      candidate.Path,
					Rule:      candidate.Rule,
					Class:     *failure,
					Err:       candidate.Path,
				})
			} else {
				projectResult.DeletedPaths++
				projectResult.ActualReclaimedBytes += reclaimed
				result.PathsDeleted++
				totalReclaimed += reclaimed
				result.ActualReclaimedBytes += reclaimed
			}
			if progress != nil {
				progress(ProgressEvent{
					ProjectIndex:        projectIndex + 1,
					ProjectCount:        len(plan.Projects),
					ProjectName:         projectPlan.Project.Name,
					ProjectStep:         stepIndex + 1,
					ProjectStepCount:    len(projectPlan.Candidates),
					Rule:                candidate.Rule,
					ProjectReclaimed:    projectResult.ActualReclaimedBytes,
					TotalReclaimedBytes: totalReclaimed,
				})
			}
		}
		result.Projects = append(result.Projects, projectResult)
	}
	return result
}

func deleteCandidate(associationNames []string, path string, external bool) (int64, *FailureClass) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			failure := FailureNotFound
			return 0, &failure
		}
		if errors.Is(err, os.ErrPermission) {
			failure := FailurePermissionDenied
			return 0, &failure
		}
		failure := FailureDeleteFailed
		return 0, &failure
	}
	if external && !verifyExternalAssociation(associationNames, path) {
		failure := FailureOwnershipMismatch
		return 0, &failure
	}
	if info.Mode()&os.ModeSymlink != 0 {
		failure := FailureDeleteFailed
		return 0, &failure
	}
	size, err := estimatePath(path)
	if err != nil {
		failure := FailureDeleteFailed
		return 0, &failure
	}
	if err := os.RemoveAll(path); err != nil {
		if errors.Is(err, os.ErrPermission) {
			failure := FailurePermissionDenied
			return 0, &failure
		}
		failure := FailureDeleteFailed
		return 0, &failure
	}
	return size, nil
}

func verifyExternalAssociation(projectNames []string, path string) bool {
	base := filepath.Base(path)
	for _, projectName := range projectNames {
		if strings.HasPrefix(base, projectName+"-") || base == projectName {
			return true
		}
	}
	return false
}

func associatedNames(repoName, repoPath string) []string {
	names := []string{repoName}
	entries, err := os.ReadDir(repoPath)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() && strings.HasSuffix(entry.Name(), ".xcodeproj") {
				names = append(names, strings.TrimSuffix(entry.Name(), ".xcodeproj"))
			}
			if entry.IsDir() && strings.HasSuffix(entry.Name(), ".xcworkspace") {
				names = append(names, strings.TrimSuffix(entry.Name(), ".xcworkspace"))
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func estimatePath(path string) (int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return info.Size(), nil
	}
	total := int64(0)
	err = filepath.Walk(path, func(current string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total, err
}
