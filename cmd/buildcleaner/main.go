package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/zm/buildcleaner/internal/config"
	"github.com/zm/buildcleaner/internal/discovery"
	"github.com/zm/buildcleaner/internal/executor"
	"github.com/zm/buildcleaner/internal/planner"
	"github.com/zm/buildcleaner/internal/project"
	"github.com/zm/buildcleaner/internal/report"
	"github.com/zm/buildcleaner/internal/ui"
)

var forceTUI bool

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cfgPath := config.ConfigPath(home)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return runCleanup(nil, cfgPath, cfg, in, out)
	}

	switch args[0] {
	case "scan":
		return runScan(args[1:], cfg, in, out)
	case "doctor":
		return runDoctor(home, cfgPath, cfg, out)
	case "config":
		return runConfig(args[1:], cfgPath, cfg, out)
	default:
		return runCleanup(args, cfgPath, cfg, in, out)
	}
}

func runScan(paths []string, cfg config.Config, in io.Reader, out io.Writer) error {
	showProgress := forceTUI || ui.SupportsTUI(in, out)
	plan, err := discoverAndPlanWithProgress(paths, cfg, func(path string) {
		if showProgress {
			renderScanProgress(out, path)
		}
	})
	if err != nil {
		return err
	}
	if showProgress {
		clearScanProgress(out)
	}
	fmt.Fprint(out, report.FormatPlan(plan))
	return nil
}

func runDoctor(home, cfgPath string, cfg config.Config, out io.Writer) error {
	fmt.Fprintf(out, "Config path: %s\n", cfgPath)
	fmt.Fprintf(out, "Config mode: %s\n", cfg.Mode)
	fmt.Fprintf(out, "Home directory: %s\n", home)
	fmt.Fprintf(out, "DerivedData path: %s\n", filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData"))
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return err
	}
	fmt.Fprintln(out, "Doctor: ready")
	return nil
}

func runConfig(args []string, cfgPath string, cfg config.Config, out io.Writer) error {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mode := fs.String("mode", "", "set cleanup mode")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *mode != "" {
		if err := config.ValidateMode(config.Mode(*mode)); err != nil {
			return err
		}
		cfg.Mode = config.Mode(*mode)
		if err := config.Save(cfgPath, cfg); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "Mode: %s\nList entries: %d\n", cfg.Mode, len(cfg.List))
	for _, ref := range cfg.List {
		fmt.Fprintf(out, "- %s | %s | %s\n", ref.ID, ref.Name, ref.Path)
	}
	return nil
}

func runCleanup(paths []string, cfgPath string, cfg config.Config, in io.Reader, out io.Writer) error {
	showProgress := forceTUI || ui.SupportsTUI(in, out)
	plan, err := discoverAndPlanWithProgress(paths, cfg, func(path string) {
		if showProgress {
			renderScanProgress(out, path)
		}
	})
	if err != nil {
		return err
	}
	if showProgress {
		clearScanProgress(out)
	}
	if len(plan.Projects) == 0 {
		fmt.Fprintln(out, "No repositories detected.")
		return nil
	}

	plansByID := map[string]planner.ProjectPlan{}
	repos := make([]project.Repository, 0, len(plan.Projects))
	for _, projectPlan := range plan.Projects {
		plansByID[projectPlan.Project.ID] = projectPlan
		repos = append(repos, projectPlan.Project)
	}

	reader := bufio.NewReader(in)
	selector := ui.Selector{In: in, Out: out, ForceTUI: forceTUI}
	selected, mode, err := selector.Select(reader, repos, cfg, plansByID)
	if err != nil {
		if err == ui.ErrCancelled {
			fmt.Fprintln(out, "Cancelled.")
			return nil
		}
		return err
	}
	cfg.Mode = mode
	cfg.SetPolicyForSelection(repos, selected)
	if err := config.Save(cfgPath, cfg); err != nil {
		return err
	}

	filteredRepos := make([]project.Repository, 0, len(repos))
	for _, repo := range repos {
		if selected[repo.ID] {
			filteredRepos = append(filteredRepos, repo)
		}
	}
	if len(filteredRepos) == 0 {
		fmt.Fprintln(out, "No repositories selected.")
		return nil
	}

	finalPlan, err := planner.Build(filteredRepos)
	if err != nil {
		return err
	}

	useTUI := forceTUI || ui.SupportsTUI(in, out)
	var result executor.Result
	if useTUI {
		result = executor.Execute(finalPlan, func(event executor.ProgressEvent) {
			view := ui.NewProgressView(ui.ProgressSnapshot{
				Scanned:        len(repos),
				Selected:       len(filteredRepos),
				CurrentProject: event.ProjectName,
				CurrentRule:    event.Rule,
				ProjectIndex:   event.ProjectIndex,
				ProjectCount:   event.ProjectCount,
				StepIndex:      event.ProjectStep,
				StepCount:      event.ProjectStepCount,
				ProjectBytes:   event.ProjectReclaimed,
				TotalBytes:     event.TotalReclaimedBytes,
			})
			fmt.Fprint(out, view.Render(120, 30))
		})
		projectSummaries := make([]string, 0, len(result.Projects))
		for _, projectResult := range result.Projects {
			projectSummaries = append(projectSummaries, fmt.Sprintf("%s — deleted %d path(s), reclaimed %s", projectResult.ProjectName, projectResult.DeletedPaths, report.HumanSize(projectResult.ActualReclaimedBytes)))
		}
		failures := make([]string, 0, len(result.Failures))
		for _, failure := range result.Failures {
			failures = append(failures, fmt.Sprintf("%s [%s] %s", failure.Path, failure.Class, failure.Rule))
		}
		resultView := ui.NewResultView(ui.ResultSnapshot{
			Scanned: len(repos), Selected: len(filteredRepos), Cleaned: countCleanedProjects(result), PathsDeleted: result.PathsDeleted,
			Estimated: finalPlan.TotalEstimatedBytes, Actual: result.ActualReclaimedBytes,
			ProjectSummaries: projectSummaries, Failures: failures,
		})
		fmt.Fprint(out, resultView.Render(120, 30))
		fmt.Fprint(out, "\x1b[?25h\n")
	} else {
		fmt.Fprintln(out, report.FormatPlan(finalPlan))
		confirmed, err := ui.Confirm(reader, out, "Delete the planned cleanup targets?")
		if err != nil {
			return err
		}
		if !confirmed {
			fmt.Fprintln(out, "Cancelled.")
			return nil
		}
		result = executor.Execute(finalPlan, func(event executor.ProgressEvent) {
			fmt.Fprintf(out, "Overall: %d/%d projects | Current: %s | Rule: %s | Project progress: %d/%d | Total reclaimed: %s\n",
				event.ProjectIndex,
				event.ProjectCount,
				event.ProjectName,
				event.Rule,
				event.ProjectStep,
				event.ProjectStepCount,
				report.HumanSize(event.TotalReclaimedBytes),
			)
		})
	}
	if !useTUI {
		fmt.Fprint(out, report.FormatResult(len(repos), finalPlan, result))
	}
	return nil
}

func discoverAndPlan(paths []string, cfg config.Config) (planner.Plan, error) {
	return discoverAndPlanWithProgress(paths, cfg, nil)
}

func discoverAndPlanWithProgress(paths []string, cfg config.Config, progress func(string)) (planner.Plan, error) {
	repos, err := discovery.DiscoverWithProgress(paths, cfg.Scan, progress)
	if err != nil {
		return planner.Plan{}, err
	}
	return planner.Build(repos)
}

func countCleanedProjects(result executor.Result) int {
	count := 0
	for _, projectResult := range result.Projects {
		if projectResult.DeletedPaths > 0 {
			count++
		}
	}
	return count
}

func renderScanProgress(out io.Writer, path string) {
	msg := fmt.Sprintf("\rScanning repositories… %s", path)
	if len([]rune(msg)) > 140 {
		runes := []rune(msg)
		msg = string(runes[:139]) + "…"
	}
	fmt.Fprint(out, msg)
}

func clearScanProgress(out io.Writer) {
	fmt.Fprint(out, "\r\x1b[2K")
}
