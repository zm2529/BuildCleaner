package ui

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zm/buildcleaner/internal/cleaners"
	"github.com/zm/buildcleaner/internal/config"
	"github.com/zm/buildcleaner/internal/planner"
	"github.com/zm/buildcleaner/internal/project"
)

func TestSelectorSelectUsesTUIRenderingAndKeys(t *testing.T) {
	repoA, err := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository(repoA) error = %v", err)
	}
	repoA.TechStacks = []project.TechStack{project.TechNode}
	repoB, err := project.NewRepository(filepath.Join(t.TempDir(), "RepoB"), project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository(repoB) error = %v", err)
	}
	repoB.TechStacks = []project.TechStack{project.TechPython}

	plans := map[string]planner.ProjectPlan{
		repoA.ID: {Project: repoA, Candidates: []cleaners.Candidate{{Path: filepath.Join(repoA.Path, "dist"), Rule: "node:dist"}}, EstimatedBytes: 1234},
		repoB.ID: {Project: repoB, Candidates: []cleaners.Candidate{{Path: filepath.Join(repoB.Path, ".pytest_cache"), Rule: "python:.pytest_cache"}}, EstimatedBytes: 5678},
	}

	var out bytes.Buffer
	selector := Selector{Out: &out, ForceTUI: true}
	selected, mode, err := selector.Select(bufio.NewReader(strings.NewReader("j\np\nm\n \nc\ny\n")), []project.Repository{repoA, repoB}, config.Default(), plans)
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if mode != config.ModeDefaultSkip {
		t.Fatalf("mode = %q, want %q", mode, config.ModeDefaultSkip)
	}
	if selected[repoB.ID] {
		t.Fatalf("selected[%q] = true, want false after toggle", repoB.ID)
	}
	got := out.String()
	if !strings.Contains(got, "\x1b[2J") {
		t.Fatalf("output = %q, want ANSI full-screen clear", got)
	}
	if !strings.Contains(got, "Interactive selection") {
		t.Fatalf("output = %q, want TUI header", got)
	}
	if !strings.Contains(got, "Preview") {
		t.Fatalf("output = %q, want preview panel", got)
	}
	if !strings.Contains(got, "RepoA") || !strings.Contains(got, "RepoB") {
		t.Fatalf("output = %q, want repo rows", got)
	}
}

func TestSelectorSelectTUIToggleAll(t *testing.T) {
	repoA, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	repoB, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoB"), project.RepoTypeGit)
	var out bytes.Buffer
	selector := Selector{Out: &out, ForceTUI: true}

	selected, _, err := selector.Select(bufio.NewReader(strings.NewReader("a\nc\ny\n")), []project.Repository{repoA, repoB}, config.Default(), map[string]planner.ProjectPlan{})
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if selected[repoA.ID] || selected[repoB.ID] {
		t.Fatalf("selected = %#v, want all false after toggle all", selected)
	}
}

func TestCanUseTUIRejectsPipes(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	defer r.Close()
	defer w.Close()
	if canUseTUI(r, w) {
		t.Fatal("canUseTUI(pipe, pipe) = true, want false")
	}
}

func TestSelectorRenderFitsRequestedWidth(t *testing.T) {
	repo, err := project.NewRepository(filepath.Join(t.TempDir(), "VeryLongRepositoryNameThatWouldOtherwiseOverflowTheTerminalWidth"), project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}
	repo.TechStacks = []project.TechStack{project.TechAndroid, project.TechCPP, project.TechNode}
	model := newSelectorModel([]project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{
		repo.ID: {
			Project:        repo,
			Candidates:     []cleaners.Candidate{{Path: filepath.Join(repo.Path, "thirdparty", "openssl", "arm64-v8a-build"), Rule: "android:arch_build"}},
			EstimatedBytes: 432149628,
		},
	})
	model.previewIndex = 0

	rendered := stripANSI(model.renderWithSize(80, 20))
	for _, line := range strings.Split(rendered, "\n") {
		if len([]rune(line)) > 80 {
			t.Fatalf("line exceeds width 80: %q (%d)", line, len([]rune(line)))
		}
	}
	if !strings.Contains(rendered, "…") {
		t.Fatalf("rendered = %q, want truncated ellipsis", rendered)
	}
}

func stripANSI(s string) string {
	var out []rune
	inEscape := false
	for _, r := range s {
		switch {
		case inEscape && ((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')):
			inEscape = false
		case inEscape:
			continue
		case r == 0x1b:
			inEscape = true
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

func TestSelectorTUITransitionsToConfirmScreen(t *testing.T) {
	repo, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	model := newSelectorModel([]project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{
		repo.ID: {Project: repo, Candidates: []cleaners.Candidate{{Path: filepath.Join(repo.Path, "dist"), Rule: "node:dist"}}, EstimatedBytes: 1234},
	})
	model.handleCommand("continue")
	rendered := stripANSI(model.renderWithSize(100, 20))
	if !strings.Contains(rendered, "Confirm cleanup") {
		t.Fatalf("rendered = %q, want confirm screen", rendered)
	}
	if !strings.Contains(rendered, "Type yes") {
		t.Fatalf("rendered = %q, want confirmation hint", rendered)
	}
}

func TestProgressModelRendersTUIProgressView(t *testing.T) {
	view := NewProgressView(ProgressSnapshot{
		Scanned:        1,
		Selected:       1,
		CurrentProject: "tpc_c_cplusplus",
		CurrentRule:    "build:arch_root",
		ProjectIndex:   1,
		ProjectCount:   1,
		StepIndex:      3,
		StepCount:      12,
		ProjectBytes:   512 * 1024 * 1024,
		TotalBytes:     1024 * 1024 * 1024,
	})
	rendered := stripANSI(view.Render(100, 20))
	if !strings.Contains(rendered, "Cleaning repositories") {
		t.Fatalf("rendered = %q, want progress header", rendered)
	}
	if !strings.Contains(rendered, "tpc_c_cplusplus") {
		t.Fatalf("rendered = %q, want current project", rendered)
	}
	if !strings.Contains(rendered, "build:arch_root") {
		t.Fatalf("rendered = %q, want current rule", rendered)
	}
	if !strings.Contains(rendered, "1.0 GB") {
		t.Fatalf("rendered = %q, want total bytes summary", rendered)
	}
}

func TestSelectorRenderScrollsLongRepositoryList(t *testing.T) {
	repos := make([]project.Repository, 0, 12)
	plans := map[string]planner.ProjectPlan{}
	for i := 0; i < 12; i++ {
		repo, _ := project.NewRepository(filepath.Join(t.TempDir(), fmt.Sprintf("Repo-%02d", i)), project.RepoTypeGit)
		repos = append(repos, repo)
		plans[repo.ID] = planner.ProjectPlan{Project: repo, EstimatedBytes: int64(100 - i)}
	}
	model := newSelectorModel(repos, config.Default(), plans)
	for i := 0; i < 10; i++ {
		model.handleCommand("down")
	}
	rendered := stripANSI(model.renderWithSize(80, 14))
	if !strings.Contains(rendered, "Repo-09") {
		t.Fatalf("rendered = %q, want lower visible repo after scrolling", rendered)
	}
	if strings.Contains(rendered, "Repo-00") {
		t.Fatalf("rendered = %q, want top repo scrolled out of view", rendered)
	}
}

func TestSelectorRenderScrollsPreviewContent(t *testing.T) {
	repo, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	candidates := make([]cleaners.Candidate, 0, 12)
	for i := 0; i < 12; i++ {
		candidates = append(candidates, cleaners.Candidate{Path: filepath.Join(repo.Path, fmt.Sprintf("build/%02d", i)), Rule: fmt.Sprintf("rule-%02d", i)})
	}
	model := newSelectorModel([]project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{
		repo.ID: {Project: repo, Candidates: candidates, EstimatedBytes: 1234},
	})
	model.cursor = 1
	model.handleCommand("toggle_preview")
	for i := 0; i < 6; i++ {
		model.handleCommand("preview_down")
	}
	rendered := stripANSI(model.renderWithSize(90, 14))
	if !strings.Contains(rendered, "rule-06") {
		t.Fatalf("rendered = %q, want lower preview item after preview scroll", rendered)
	}
	if strings.Contains(rendered, "rule-00") {
		t.Fatalf("rendered = %q, want early preview item scrolled out", rendered)
	}
}

func TestResultViewRendersSummaryScreen(t *testing.T) {
	view := NewResultView(ResultSnapshot{
		Scanned:          1,
		Selected:         1,
		Cleaned:          1,
		PathsDeleted:     23,
		Estimated:        2 * 1024 * 1024 * 1024,
		Actual:           1536 * 1024 * 1024,
		ProjectSummaries: []string{"tpc_c_cplusplus — deleted 23 path(s), reclaimed 1.5 GB"},
		Failures:         []string{"/tmp/example [permission_denied] build:arch_root"},
	})
	rendered := stripANSI(view.Render(100, 20))
	if !strings.Contains(rendered, "Cleanup complete") {
		t.Fatalf("rendered = %q, want result header", rendered)
	}
	if !strings.Contains(rendered, "Paths deleted: 23") {
		t.Fatalf("rendered = %q, want deleted count", rendered)
	}
	if !strings.Contains(rendered, "1.5 GB") {
		t.Fatalf("rendered = %q, want actual reclaimed size", rendered)
	}
	if !strings.Contains(rendered, "permission_denied") {
		t.Fatalf("rendered = %q, want failure summary", rendered)
	}
}

func TestSelectorRenderUsesWideWindowBetter(t *testing.T) {
	repo, err := project.NewRepository(filepath.Join(t.TempDir(), "VeryLongRepositoryNameThatShouldFitInWideWindow"), project.RepoTypeGit)
	if err != nil {
		t.Fatalf("NewRepository() error = %v", err)
	}
	repo.Path = "/Users/zm/Documents/code/github/VeryLongRepositoryNameThatShouldFitInWideWindow/Module/Submodule"
	repo.TechStacks = []project.TechStack{project.TechApple, project.TechCPP}
	model := newSelectorModel([]project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{repo.ID: {Project: repo, EstimatedBytes: 1234}})
	rendered := stripANSI(model.renderWithSize(200, 20))
	if !strings.Contains(rendered, repo.Path) {
		t.Fatalf("rendered = %q, want full path visible in wide window", rendered)
	}
}

func TestSelectorInterruptRestoresCursor(t *testing.T) {
	selector := Selector{Out: &bytes.Buffer{}, ForceTUI: true}
	repo, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	sigCh := make(chan os.Signal, 1)
	sigCh <- os.Interrupt
	selector.Signal = sigCh
	var out bytes.Buffer
	selector.Out = &out
	_, _, err := selector.Select(bufio.NewReader(strings.NewReader("")), []project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{})
	if err != ErrCancelled {
		t.Fatalf("Select() error = %v, want ErrCancelled", err)
	}
	if !strings.Contains(out.String(), "[?25h") {
		t.Fatalf("output = %q, want cursor restore sequence", out.String())
	}
}

func TestSelectorSortModesCycleNameDateSize(t *testing.T) {
	repoA, _ := project.NewRepository(filepath.Join(t.TempDir(), "Zulu"), project.RepoTypeGit)
	repoB, _ := project.NewRepository(filepath.Join(t.TempDir(), "Alpha"), project.RepoTypeGit)
	repoC, _ := project.NewRepository(filepath.Join(t.TempDir(), "Middle"), project.RepoTypeGit)
	repoA.ModifiedAt = time.Unix(100, 0)
	repoB.ModifiedAt = time.Unix(300, 0)
	repoC.ModifiedAt = time.Unix(200, 0)
	plans := map[string]planner.ProjectPlan{
		repoA.ID: {Project: repoA, EstimatedBytes: 5},
		repoB.ID: {Project: repoB, EstimatedBytes: 50},
		repoC.ID: {Project: repoC, EstimatedBytes: 20},
	}
	model := newSelectorModel([]project.Repository{repoA, repoB, repoC}, config.Default(), plans)
	if model.sortMode != sortModeSize || model.repos[0].Name != "Alpha" || model.repos[1].Name != "Middle" || model.repos[2].Name != "Zulu" {
		t.Fatalf("default size sort repos = %#v", []string{model.repos[0].Name, model.repos[1].Name, model.repos[2].Name})
	}
	model.handleCommand("sort_cycle")
	if model.sortMode != sortModeDiscovery {
		t.Fatalf("sortMode = %v, want discovery", model.sortMode)
	}
	model.handleCommand("sort_cycle")
	if model.repos[0].Name != "Alpha" || model.repos[1].Name != "Middle" || model.repos[2].Name != "Zulu" {
		t.Fatalf("name sort repos = %#v", []string{model.repos[0].Name, model.repos[1].Name, model.repos[2].Name})
	}
	model.handleCommand("sort_cycle")
	if model.repos[0].Name != "Alpha" || model.repos[2].Name != "Zulu" {
		t.Fatalf("date sort repos = %#v", []string{model.repos[0].Name, model.repos[1].Name, model.repos[2].Name})
	}
}

func TestSelectorHeaderShowsSelectedBytes(t *testing.T) {
	repoA, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	repoB, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoB"), project.RepoTypeGit)
	plans := map[string]planner.ProjectPlan{
		repoA.ID: {Project: repoA, EstimatedBytes: 1024},
		repoB.ID: {Project: repoB, EstimatedBytes: 2048},
	}
	model := newSelectorModel([]project.Repository{repoA, repoB}, config.Default(), plans)
	rendered := stripANSI(model.renderWithSize(120, 20))
	if !strings.Contains(rendered, "Selected: 3.0 KB") {
		t.Fatalf("rendered = %q, want selected total size in header", rendered)
	}
}

func TestSelectorOpenDirectoryUsesOpener(t *testing.T) {
	repo, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	var opened string
	selector := Selector{Out: &bytes.Buffer{}, ForceTUI: true, OpenDir: func(path string) error { opened = path; return nil }}
	_, _, err := selector.Select(bufio.NewReader(strings.NewReader("j\no\nc\ny\n")), []project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{repo.ID: {Project: repo, EstimatedBytes: 1}})
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if opened != repo.Path {
		t.Fatalf("opened path = %q, want %q", opened, repo.Path)
	}
}

func TestSelectorRenderUsesMultipleColors(t *testing.T) {
	repo, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	model := newSelectorModel([]project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{repo.ID: {Project: repo, EstimatedBytes: 1234}})
	rendered := model.renderWithSize(100, 20)
	if !strings.Contains(rendered, "[36m") {
		t.Fatalf("rendered = %q, want cyan header color", rendered)
	}
	if !strings.Contains(rendered, "[32m") {
		t.Fatalf("rendered = %q, want green selection color", rendered)
	}
	if !strings.Contains(rendered, "[33m") {
		t.Fatalf("rendered = %q, want yellow cursor/highlight color", rendered)
	}
}

func TestSelectorUsesAlternateScreenSequences(t *testing.T) {
	repo, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	var out bytes.Buffer
	selector := Selector{Out: &out, ForceTUI: true}
	_, _, err := selector.Select(bufio.NewReader(strings.NewReader("c\ny\n")), []project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{})
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "[?1049h") {
		t.Fatalf("output = %q, want enter alternate screen", got)
	}
	if !strings.Contains(got, "[?1049l") {
		t.Fatalf("output = %q, want leave alternate screen", got)
	}
}

func TestSelectorRerendersOnResizeSignal(t *testing.T) {
	repo, _ := project.NewRepository(filepath.Join(t.TempDir(), "RepoA"), project.RepoTypeGit)
	repo.Path = "/Users/zm/Documents/code/github/VeryLongRepositoryNameThatShouldFitAfterResize/Module/Submodule"
	resizeCh := make(chan os.Signal, 1)
	var out bytes.Buffer
	selector := Selector{Out: &out, ForceTUI: true, ResizeSignal: resizeCh}
	t.Setenv("COLUMNS", "80")
	t.Setenv("LINES", "20")
	go func() {
		resizeCh <- syscall.SIGWINCH
	}()
	_, _, err := selector.Select(bufio.NewReader(strings.NewReader("c\ny\n")), []project.Repository{repo}, config.Default(), map[string]planner.ProjectPlan{repo.ID: {Project: repo, EstimatedBytes: 1234}})
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	got := out.String()
	if strings.Count(got, clearScreen()) < 2 {
		t.Fatalf("output = %q, want multiple renders after resize", got)
	}
}

func TestPadRightPreservesVisibleWidthForColoredLine(t *testing.T) {
	line := themeSelected("[x] RepoA")
	padded := padRight(line, 20)
	visible := stripANSI(padded)
	if len([]rune(visible)) != 20 {
		t.Fatalf("visible width = %d, want 20, visible=%q raw=%q", len([]rune(visible)), visible, padded)
	}
}
