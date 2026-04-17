package planner

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/zm/buildcleaner/internal/cleaners"
	"github.com/zm/buildcleaner/internal/project"
)

type ProjectPlan struct {
	Project        project.Repository
	Candidates     []cleaners.Candidate
	EstimatedBytes int64
}

type Plan struct {
	Projects            []ProjectPlan
	TotalEstimatedBytes int64
}

func BuildProjectPlan(repo project.Repository) (ProjectPlan, error) {
	candidates, err := cleaners.Plan(repo)
	if err != nil {
		return ProjectPlan{}, err
	}
	estimated := int64(0)
	for index := range candidates {
		size, err := estimatePath(candidates[index].Path)
		if err != nil {
			return ProjectPlan{}, err
		}
		estimated += size
	}
	return ProjectPlan{Project: repo, Candidates: candidates, EstimatedBytes: estimated}, nil
}

func Build(repos []project.Repository) (Plan, error) {
	plans := make([]ProjectPlan, 0, len(repos))
	total := int64(0)
	for _, repo := range repos {
		projectPlan, err := BuildProjectPlan(repo)
		if err != nil {
			return Plan{}, err
		}
		total += projectPlan.EstimatedBytes
		plans = append(plans, projectPlan)
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].Project.Path < plans[j].Project.Path })
	return Plan{Projects: plans, TotalEstimatedBytes: total}, nil
}

func estimatePath(path string) (int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	if !info.IsDir() {
		return info.Size(), nil
	}
	total := int64(0)
	err = filepath.WalkDir(path, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total, err
}
