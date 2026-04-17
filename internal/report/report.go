package report

import (
	"fmt"
	"strings"

	"github.com/zm/buildcleaner/internal/executor"
	"github.com/zm/buildcleaner/internal/planner"
	"github.com/zm/buildcleaner/internal/project"
)

func FormatPlan(plan planner.Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Detected repositories: %d\n", len(plan.Projects))
	fmt.Fprintf(&b, "Estimated reclaimable space: %s\n", HumanSize(plan.TotalEstimatedBytes))
	for _, projectPlan := range plan.Projects {
		fmt.Fprintf(&b, "- %s | path=%s | type=%s | tech=%s | estimated=%s\n",
			projectPlan.Project.Name,
			projectPlan.Project.Path,
			projectPlan.Project.RepoType,
			formatTechStacks(projectPlan.Project.TechStacks),
			HumanSize(projectPlan.EstimatedBytes),
		)
		for _, candidate := range projectPlan.Candidates {
			fmt.Fprintf(&b, "  • %s [%s]\n", candidate.Path, candidate.Rule)
		}
	}
	return b.String()
}

func FormatResult(scanned int, plan planner.Plan, result executor.Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Repositories scanned: %d\n", scanned)
	fmt.Fprintf(&b, "Repositories selected: %d\n", len(plan.Projects))
	fmt.Fprintf(&b, "Repositories cleaned: %d\n", cleanedProjects(result))
	fmt.Fprintf(&b, "Paths deleted: %d\n", result.PathsDeleted)
	fmt.Fprintf(&b, "Estimated reclaimed: %s\n", HumanSize(plan.TotalEstimatedBytes))
	fmt.Fprintf(&b, "Actual reclaimed: %s\n", HumanSize(result.ActualReclaimedBytes))
	for _, projectResult := range result.Projects {
		fmt.Fprintf(&b, "- %s: deleted %d path(s), reclaimed %s\n", projectResult.ProjectName, projectResult.DeletedPaths, HumanSize(projectResult.ActualReclaimedBytes))
	}
	if len(result.Failures) > 0 {
		fmt.Fprintf(&b, "Failures:\n")
		for _, failure := range result.Failures {
			fmt.Fprintf(&b, "- %s [%s] %s\n", failure.Path, failure.Class, failure.Rule)
		}
	}
	return b.String()
}

func HumanSize(bytes int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(bytes)
	unit := units[0]
	for i := 0; i < len(units)-1 && value >= 1024; i++ {
		value /= 1024
		unit = units[i+1]
	}
	if unit == "B" {
		return fmt.Sprintf("%d %s", bytes, unit)
	}
	return fmt.Sprintf("%.1f %s", value, unit)
}

func cleanedProjects(result executor.Result) int {
	count := 0
	for _, projectResult := range result.Projects {
		if projectResult.DeletedPaths > 0 {
			count++
		}
	}
	return count
}

func formatTechStacks(techs []project.TechStack) string {
	if len(techs) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(techs))
	for _, tech := range techs {
		parts = append(parts, string(tech))
	}
	return "[" + strings.Join(parts, ",") + "]"
}
