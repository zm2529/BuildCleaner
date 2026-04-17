package ui

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/zm/buildcleaner/internal/config"
	"github.com/zm/buildcleaner/internal/planner"
	"github.com/zm/buildcleaner/internal/project"
	"github.com/zm/buildcleaner/internal/report"
)

type Selector struct {
	In           io.Reader
	Out          io.Writer
	ForceTUI     bool
	Signal       <-chan os.Signal
	ResizeSignal <-chan os.Signal
	OpenDir      func(path string) error
}

type selectorMode string

type sortMode int

const (
	selectorModeList    selectorMode = "list"
	selectorModeConfirm selectorMode = "confirm"

	sortModeDiscovery sortMode = iota
	sortModeName
	sortModeModified
	sortModeSize
)

type selectorModel struct {
	repos           []project.Repository
	plans           map[string]planner.ProjectPlan
	selected        map[string]bool
	mode            config.Mode
	cursor          int
	previewIndex    int
	width           int
	height          int
	stage           selectorMode
	confirmAccepted bool
	listOffset      int
	previewOffset   int
	sortMode        sortMode
	currentItemEnd  int
}

type ProgressSnapshot struct {
	Scanned        int
	Selected       int
	CurrentProject string
	CurrentRule    string
	ProjectIndex   int
	ProjectCount   int
	StepIndex      int
	StepCount      int
	ProjectBytes   int64
	TotalBytes     int64
}

type ProgressView struct{ snapshot ProgressSnapshot }

type ResultSnapshot struct {
	Scanned          int
	Selected         int
	Cleaned          int
	PathsDeleted     int
	Estimated        int64
	Actual           int64
	ProjectSummaries []string
	Failures         []string
}

type ResultView struct{ snapshot ResultSnapshot }

func NewResultView(snapshot ResultSnapshot) ResultView       { return ResultView{snapshot: snapshot} }
func NewProgressView(snapshot ProgressSnapshot) ProgressView { return ProgressView{snapshot: snapshot} }

func (v ResultView) Render(width, height int) string {
	if width < 40 {
		width = 40
	}
	var b bytes.Buffer
	b.WriteString(clearScreen())
	b.WriteString(themeHeader(fitLine("BuildCleaner — Cleanup complete", width)) + "\n")
	b.WriteString(themeDivider(strings.Repeat("─", width)) + "\n")
	b.WriteString(themeAccent(fitLine(fmt.Sprintf("Scanned: %d  Selected: %d  Cleaned: %d", v.snapshot.Scanned, v.snapshot.Selected, v.snapshot.Cleaned), width)) + "\n")
	b.WriteString(themeAccent(fitLine(fmt.Sprintf("Paths deleted: %d", v.snapshot.PathsDeleted), width)) + "\n")
	b.WriteString(themeMeta(fitLine("Estimated reclaimed: "+report.HumanSize(v.snapshot.Estimated), width)) + "\n")
	b.WriteString(themeMeta(fitLine("Actual reclaimed: "+report.HumanSize(v.snapshot.Actual), width)) + "\n")
	if len(v.snapshot.ProjectSummaries) > 0 {
		b.WriteString("\n" + themeSection("Projects") + "\n")
		for _, line := range v.snapshot.ProjectSummaries {
			b.WriteString(themeSelected(fitLine("• "+line, width)) + "\n")
		}
	}
	if len(v.snapshot.Failures) > 0 {
		b.WriteString("\n" + themeSection("Failures") + "\n")
		for _, line := range v.snapshot.Failures {
			b.WriteString(themeWarning(fitLine("• "+line, width)) + "\n")
		}
	}
	b.WriteString(clearToEndOfScreen())
	return b.String()
}

func (v ProgressView) Render(width, height int) string {
	if width < 40 {
		width = 40
	}
	var b bytes.Buffer
	b.WriteString(clearScreen())
	b.WriteString(themeHeader(fitLine("BuildCleaner — Cleaning repositories", width)) + "\n")
	b.WriteString(themeDivider(strings.Repeat("─", width)) + "\n")
	b.WriteString(themeAccent(fitLine(fmt.Sprintf("Scanned: %d  Selected: %d", v.snapshot.Scanned, v.snapshot.Selected), width)) + "\n")
	b.WriteString(themeAccent(fitLine(fmt.Sprintf("Project: %d/%d  Step: %d/%d", v.snapshot.ProjectIndex, v.snapshot.ProjectCount, v.snapshot.StepIndex, v.snapshot.StepCount), width)) + "\n")
	b.WriteString(themeSelected(fitLine("Current project: "+v.snapshot.CurrentProject, width)) + "\n")
	b.WriteString(themeSection(fitLine("Current rule: "+v.snapshot.CurrentRule, width)) + "\n")
	b.WriteString(themeMeta(fitLine("Project reclaimed: "+report.HumanSize(v.snapshot.ProjectBytes), width)) + "\n")
	b.WriteString(themeMeta(fitLine("Total reclaimed: "+report.HumanSize(v.snapshot.TotalBytes), width)) + "\n")
	b.WriteString(clearToEndOfScreen())
	return b.String()
}

func (s Selector) Select(reader *bufio.Reader, repos []project.Repository, cfg config.Config, plans map[string]planner.ProjectPlan) (map[string]bool, config.Mode, error) {
	if s.ForceTUI || canUseTUI(s.In, s.Out) {
		return s.selectTUI(reader, repos, cfg, plans)
	}
	return s.selectLineMode(reader, repos, cfg, plans)
}

func (s Selector) selectTUI(reader *bufio.Reader, repos []project.Repository, cfg config.Config, plans map[string]planner.ProjectPlan) (map[string]bool, config.Mode, error) {
	width, height := terminalSize(s.In, s.Out)
	model := newSelectorModel(repos, cfg, plans)
	model.width = width
	model.height = height
	render := func() error { _, err := fmt.Fprint(s.Out, model.render()); return err }

	cleanup := func() { fmt.Fprint(s.Out, showCursor()+leaveAlternateScreen()) }
	rawEnabled := false
	if file := terminalFile(s.In); isTerminal(file) {
		restore, err := enableRawMode(file)
		if err == nil {
			rawEnabled = true
			cleanup = func() { _ = restore(); fmt.Fprint(s.Out, showCursor()+leaveAlternateScreen()) }
		}
	}
	defer cleanup()

	sigCh := s.Signal
	resizeCh := s.ResizeSignal
	var stopNotify func()
	if sigCh == nil || resizeCh == nil {
		ch := make(chan os.Signal, 2)
		if sigCh == nil && resizeCh == nil {
			signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGWINCH)
			sigCh = ch
			resizeCh = ch
		} else if sigCh == nil {
			signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
			sigCh = ch
		} else {
			signal.Notify(ch, syscall.SIGWINCH)
			resizeCh = ch
		}
		stopNotify = func() { signal.Stop(ch) }
	}
	if stopNotify != nil {
		defer stopNotify()
	}

	cmdCh := make(chan struct {
		cmd string
		err error
	}, 1)
	go func() {
		for {
			cmd, err := readTUICommand(reader, rawEnabled)
			cmdCh <- struct {
				cmd string
				err error
			}{cmd: cmd, err: err}
			if err != nil {
				return
			}
		}
	}()

	if _, err := fmt.Fprint(s.Out, enterAlternateScreen()+hideCursor()); err != nil {
		return nil, cfg.Mode, err
	}
	if err := render(); err != nil {
		return nil, cfg.Mode, err
	}

	for {
		select {
		case sig := <-sigCh:
			if sig == syscall.SIGWINCH {
				width, height = terminalSize(s.In, s.Out)
				model.width, model.height = width, height
				if err := render(); err != nil {
					return nil, model.mode, err
				}
				continue
			}
			return model.selected, model.mode, ErrCancelled
		case <-resizeCh:
			width, height = terminalSize(s.In, s.Out)
			model.width, model.height = width, height
			if err := render(); err != nil {
				return nil, model.mode, err
			}
		case msg := <-cmdCh:
			if msg.err != nil && msg.err != io.EOF {
				return nil, model.mode, msg.err
			}
			if msg.cmd == "open_current" {
				if path := model.currentPath(); path != "" {
					_ = openDirectory(path, s.OpenDir)
				}
				if err := render(); err != nil {
					return nil, model.mode, err
				}
				continue
			}
			continueFlow, confirmed := model.handleCommand(msg.cmd)
			if continueFlow {
				fmt.Fprint(s.Out, showCursor()+"\n")
				if !confirmed {
					return model.selected, model.mode, ErrCancelled
				}
				return model.selected, model.mode, nil
			}
			width, height = terminalSize(s.In, s.Out)
			model.width, model.height = width, height
			if err := render(); err != nil {
				return nil, model.mode, err
			}
			if msg.err == io.EOF {
				fmt.Fprint(s.Out, showCursor()+"\n")
				return model.selected, model.mode, ErrCancelled
			}
		}
	}
}

func (s Selector) selectLineMode(reader *bufio.Reader, repos []project.Repository, cfg config.Config, plans map[string]planner.ProjectPlan) (map[string]bool, config.Mode, error) {
	selected := map[string]bool{}
	for _, repo := range repos {
		selected[repo.ID] = cfg.ShouldInclude(repo)
	}
	mode := cfg.Mode
	currentSort := sortModeSize
	applySort(repos, currentSort, plans)
	for {
		fmt.Fprintf(s.Out, "\nPolicy mode: %s | Sort: %s\n", mode, sortModeLabel(currentSort))
		fmt.Fprintln(s.Out, "[0] Select/unselect all")
		for i, repo := range repos {
			mark := " "
			if selected[repo.ID] {
				mark = "x"
			}
			size := "0 B"
			if plan, ok := plans[repo.ID]; ok {
				size = report.HumanSize(plan.EstimatedBytes)
			}
			fmt.Fprintf(s.Out, "[%d] [%s] %s type=%s path=%s tech=%s estimated=%s modified=%s\n", i+1, mark, repo.Name, repo.RepoType, repo.Path, formatTechStacks(repo.TechStacks), size, repo.ModifiedAt.Format("2006-01-02 15:04"))
		}
		fmt.Fprintln(s.Out, "Commands: number=toggle, a=toggle all, m=switch mode, s=sort, o=open in Finder, pN=preview project N, c=continue")
		fmt.Fprint(s.Out, "> ")
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, mode, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" || line == "c" {
			return selected, mode, nil
		}
		switch {
		case line == "a" || line == "0":
			allSelected := true
			for _, repo := range repos {
				if !selected[repo.ID] {
					allSelected = false
					break
				}
			}
			for _, repo := range repos {
				selected[repo.ID] = !allSelected
			}
		case line == "m":
			if mode == config.ModeDefaultClean {
				mode = config.ModeDefaultSkip
				fmt.Fprintln(s.Out, "Default skip: repositories in the list are included by default")
			} else {
				mode = config.ModeDefaultClean
				fmt.Fprintln(s.Out, "Default clean: repositories in the list are skipped by default")
			}
		case line == "s":
			currentSort = nextSortMode(currentSort)
			applySort(repos, currentSort, plans)
		case line == "o":
			if len(repos) > 0 {
				_ = openDirectory(repos[0].Path, s.OpenDir)
			}
		case strings.HasPrefix(line, "p"):
			idx, convErr := strconv.Atoi(strings.TrimPrefix(line, "p"))
			if convErr == nil && idx >= 1 && idx <= len(repos) {
				if plan, ok := plans[repos[idx-1].ID]; ok {
					fmt.Fprint(s.Out, report.FormatPlan(planner.Plan{Projects: []planner.ProjectPlan{plan}, TotalEstimatedBytes: plan.EstimatedBytes}))
				}
			}
		default:
			idx, convErr := strconv.Atoi(line)
			if convErr == nil && idx >= 1 && idx <= len(repos) {
				repo := repos[idx-1]
				selected[repo.ID] = !selected[repo.ID]
			}
		}
		if err == io.EOF {
			return selected, mode, nil
		}
	}
}

func Confirm(reader *bufio.Reader, out io.Writer, prompt string) (bool, error) {
	fmt.Fprintf(out, "%s Type 'yes' to continue: ", prompt)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return false, err
	}
	return strings.TrimSpace(strings.ToLower(line)) == "yes", nil
}

func newSelectorModel(repos []project.Repository, cfg config.Config, plans map[string]planner.ProjectPlan) selectorModel {
	selected := map[string]bool{}
	for _, repo := range repos {
		selected[repo.ID] = cfg.ShouldInclude(repo)
	}
	model := selectorModel{repos: repos, plans: plans, selected: selected, mode: cfg.Mode, cursor: 0, previewIndex: -1, width: 120, height: 30, stage: selectorModeList, sortMode: sortModeSize}
	applySort(model.repos, model.sortMode, model.plans)
	return model
}

func (m *selectorModel) handleCommand(command string) (bool, bool) {
	if m.stage == selectorModeConfirm {
		switch command {
		case "confirm_yes":
			m.confirmAccepted = true
			return true, true
		case "confirm_no", "continue":
			m.confirmAccepted = false
			return true, false
		case "up", "down", "toggle_preview", "switch_mode", "toggle_all", "toggle_current", "sort_cycle", "preview_down", "preview_up":
			return false, false
		default:
			if command == "yes" {
				m.confirmAccepted = true
				return true, true
			}
			if command == "n" || command == "no" || command == "q" {
				m.confirmAccepted = false
				return true, false
			}
		}
		return false, false
	}

	switch {
	case command == "continue" || command == "enter":
		m.stage = selectorModeConfirm
		return false, false
	case command == "down":
		if m.cursor < len(m.repos) {
			m.cursor++
		}
	case command == "preview_down":
		m.previewOffset++
	case command == "open_current":
		return false, false
	case command == "preview_up":
		if m.previewOffset > 0 {
			m.previewOffset--
		}
	case command == "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case command == "sort_cycle":
		m.sortMode = nextSortMode(m.sortMode)
		applySort(m.repos, m.sortMode, m.plans)
		m.listOffset = 0
	case command == "toggle_all":
		allSelected := true
		for _, repo := range m.repos {
			if !m.selected[repo.ID] {
				allSelected = false
				break
			}
		}
		for _, repo := range m.repos {
			m.selected[repo.ID] = !allSelected
		}
	case command == "toggle_current":
		if m.cursor == 0 {
			m.handleCommand("toggle_all")
			break
		}
		repo := m.repos[m.cursor-1]
		m.selected[repo.ID] = !m.selected[repo.ID]
	case command == "switch_mode":
		if m.mode == config.ModeDefaultClean {
			m.mode = config.ModeDefaultSkip
		} else {
			m.mode = config.ModeDefaultClean
		}
	case command == "toggle_preview":
		if m.cursor == 0 {
			break
		}
		if m.previewIndex == m.cursor-1 {
			m.previewIndex = -1
		} else {
			m.previewIndex = m.cursor - 1
			m.previewOffset = 0
		}
	case strings.HasPrefix(command, "preview:"):
		idx, _ := strconv.Atoi(strings.TrimPrefix(command, "preview:"))
		if idx >= 1 && idx <= len(m.repos) {
			m.cursor = idx
			m.previewIndex = idx - 1
			m.previewOffset = 0
		}
	case strings.HasPrefix(command, "toggle:"):
		idx, _ := strconv.Atoi(strings.TrimPrefix(command, "toggle:"))
		if idx == 0 {
			m.handleCommand("toggle_all")
		} else if idx >= 1 && idx <= len(m.repos) {
			m.cursor = idx
			repo := m.repos[idx-1]
			m.selected[repo.ID] = !m.selected[repo.ID]
		}
	}
	return false, false
}

func (m selectorModel) currentPath() string {
	if m.cursor <= 0 || m.cursor-1 >= len(m.repos) {
		return ""
	}
	return m.repos[m.cursor-1].Path
}

func (m selectorModel) render() string { return m.renderWithSize(m.width, m.height) }

func (m selectorModel) renderWithSize(width, height int) string {
	if m.stage == selectorModeConfirm {
		return m.renderConfirm(width, height)
	}
	if width < 40 {
		width = 40
	}
	if height < 12 {
		height = 12
	}
	leftWidth := chooseLeftWidth(width)
	rightWidth := maxInt(18, width-leftWidth-3)
	listHeight := maxInt(5, height-9)
	previewHeight := maxInt(3, height-9)

	var b bytes.Buffer
	b.WriteString(clearScreen())
	b.WriteString(themeHeader(fitLine("BuildCleaner — Interactive selection", width)) + "\n")
	b.WriteString(themeMeta(fitLine(modeDescription(m.mode)+" | Sort: "+sortModeLabel(m.sortMode)+" | Selected: "+report.HumanSize(selectedBytes(m.repos, m.selected, m.plans)), width)) + "\n")
	b.WriteString(themeAccent(fitLine("Keys: ↑/↓ or j/k move • space toggle • a all • m mode • s sort • o open • p preview • Enter/c continue", width)) + "\n")
	b.WriteString(themeDivider(strings.Repeat("─", width)) + "\n")
	leftLines := m.renderListLines(leftWidth, listHeight)
	rightLines := m.renderPreviewLines(rightWidth, previewHeight)
	rows := maxInt(len(leftLines), len(rightLines))
	for i := 0; i < rows; i++ {
		left, right := "", ""
		if i < len(leftLines) {
			left = leftLines[i]
		}
		if i < len(rightLines) {
			right = rightLines[i]
		}
		fmt.Fprintf(&b, "%s %s %s\n", padRight(left, leftWidth), themeDivider("│"), padRight(right, rightWidth))
	}
	return b.String()
}

func (m selectorModel) renderConfirm(width, height int) string {
	if width < 40 {
		width = 40
	}
	var b bytes.Buffer
	b.WriteString(clearScreen())
	b.WriteString(themeHeader(fitLine("BuildCleaner — Confirm cleanup", width)) + "\n")
	b.WriteString(themeDivider(strings.Repeat("─", width)) + "\n")
	selectedCount := 0
	totalBytes := int64(0)
	for _, repo := range m.repos {
		if m.selected[repo.ID] {
			selectedCount++
			if plan, ok := m.plans[repo.ID]; ok {
				totalBytes += plan.EstimatedBytes
			}
		}
	}
	b.WriteString(themeAccent(fitLine(fmt.Sprintf("Repositories selected: %d", selectedCount), width)) + "\n")
	b.WriteString(themeAccent(fitLine("Estimated reclaimable space: "+report.HumanSize(totalBytes), width)) + "\n")
	b.WriteString(themeWarning(fitLine("Type yes / y to continue, or n / q / Enter to cancel.", width)) + "\n\n")
	for _, repo := range m.repos {
		if m.selected[repo.ID] {
			if plan, ok := m.plans[repo.ID]; ok {
				b.WriteString(themeSelected(fitLine("• "+repo.Name+" — "+report.HumanSize(plan.EstimatedBytes), width)) + "\n")
			}
		}
	}
	b.WriteString(clearToEndOfScreen())
	return b.String()
}

func (m *selectorModel) renderListLines(width, height int) []string {
	rows := make([]string, 0, height)
	cursorRow := 0
	cursorEnd := 0
	allSelected := true
	for _, repo := range m.repos {
		if !m.selected[repo.ID] {
			allSelected = false
			break
		}
	}
	mark := "[ ]"
	if allSelected {
		mark = "[x]"
	}
	rows = append(rows, styleListRow(fitLine(m.cursorPrefix(0)+" "+mark+" Select all", width), m.cursor == 0, allSelected))
	for i, repo := range m.repos {
		selectedMark := "[ ]"
		if m.selected[repo.ID] {
			selectedMark = "[x]"
		}
		estimated := "0 B"
		if plan, ok := m.plans[repo.ID]; ok {
			estimated = report.HumanSize(plan.EstimatedBytes)
		}
		repoRows := []string{}
		repoRows = append(repoRows, styleListRow(fitLine(fmt.Sprintf("%s %s %s", m.cursorPrefix(i+1), selectedMark, repo.Name), width), m.cursor == i+1, m.selected[repo.ID]))
		repoRows = append(repoRows, themeMetaLines(wrapLine(fmt.Sprintf("type=%s  tech=%s", repo.RepoType, formatTechStacks(repo.TechStacks)), width))...)
		repoRows = append(repoRows, themeMetaLines(wrapLine("estimated="+estimated+"  modified="+formatModifiedAt(repo.ModifiedAt), width))...)
		repoRows = append(repoRows, themePathLines(wrapLine("path="+repo.Path, width))...)
		repoRows = append(repoRows, "")
		if m.cursor == i+1 {
			cursorRow = len(rows)
			cursorEnd = len(rows) + len(repoRows) - 1
		}
		rows = append(rows, repoRows...)
	}
	start := clampItemWindow(m.listOffset, cursorRow, cursorEnd, height, len(rows))
	m.listOffset = start
	end := minInt(len(rows), start+height)
	visible := append([]string{}, rows[start:end]...)
	return visible
}

func (m *selectorModel) renderPreviewLines(width, height int) []string {
	rows := []string{themeSection(fitLine("Preview", width)), themeDivider(fitLine(strings.Repeat("-", minInt(width, 7)), width))}
	if m.previewIndex < 0 {
		rows = append(rows, themeMetaLines(wrapLine("Select a repository and press p to inspect cleanup targets. Use J/K to scroll preview.", width))...)
		for len(rows) < height {
			rows = append(rows, "")
		}
		if len(rows) > height {
			rows = rows[:height]
		}
		return rows
	}
	repo := m.repos[m.previewIndex]
	plan, ok := m.plans[repo.ID]
	if !ok || len(plan.Candidates) == 0 {
		rows = append(rows, themeMetaLines(wrapLine(repo.Name+" has no planned cleanup targets.", width))...)
		for len(rows) < height {
			rows = append(rows, "")
		}
		if len(rows) > height {
			rows = rows[:height]
		}
		return rows
	}
	rows = append(rows, themeSelected(fitLine(fmt.Sprintf("%s (%s)", repo.Name, report.HumanSize(plan.EstimatedBytes)), width)))
	if m.previewOffset < 0 {
		m.previewOffset = 0
	}
	if m.previewOffset > len(plan.Candidates)-1 {
		m.previewOffset = len(plan.Candidates) - 1
	}
	for _, candidate := range plan.Candidates[m.previewOffset:] {
		rows = append(rows, themeSectionLines(wrapLine("• "+candidate.Rule, width))...)
		rows = append(rows, themePathLines(wrapLine(candidate.Path, width))...)
	}
	if len(rows) > height {
		rows = rows[:height]
	}
	for len(rows) < height {
		rows = append(rows, "")
	}
	return rows
}

func (m selectorModel) cursorPrefix(index int) string {
	if m.cursor == index {
		return "›"
	}
	return " "
}
func modeDescription(mode config.Mode) string {
	if mode == config.ModeDefaultSkip {
		return "Default skip: repositories in the list are included by default"
	}
	return "Default clean: repositories in the list are skipped by default"
}

func readTUICommand(reader *bufio.Reader, raw bool) (string, error) {
	if raw {
		return readRawCommand(reader)
	}
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	trimmed := strings.TrimRight(line, "\r\n")
	switch {
	case trimmed == "", trimmed == "c":
		return "continue", err
	case trimmed == "j":
		return "down", err
	case trimmed == "k":
		return "up", err
	case trimmed == "J":
		return "preview_down", err
	case trimmed == "K":
		return "preview_up", err
	case trimmed == "a", trimmed == "0":
		return "toggle_all", err
	case trimmed == "m":
		return "switch_mode", err
	case trimmed == "o":
		return "open_current", err
	case trimmed == "s":
		return "sort_cycle", err
	case trimmed == "p":
		return "toggle_preview", err
	case trimmed == "y", trimmed == "yes":
		return "confirm_yes", err
	case trimmed == "n", trimmed == "no", trimmed == "q":
		return "confirm_no", err
	case strings.HasPrefix(trimmed, "p"):
		return "preview:" + strings.TrimPrefix(trimmed, "p"), err
	case trimmed == " ":
		return "toggle_current", err
	default:
		if _, convErr := strconv.Atoi(trimmed); convErr == nil {
			return "toggle:" + trimmed, err
		}
		return trimmed, err
	}
}

func readRawCommand(reader *bufio.Reader) (string, error) {
	b, err := reader.ReadByte()
	if err != nil {
		return "", err
	}
	switch b {
	case '\r', '\n':
		return "enter", nil
	case 'j':
		return "down", nil
	case 'k':
		return "up", nil
	case 'J':
		return "preview_down", nil
	case 'K':
		return "preview_up", nil
	case 'a':
		return "toggle_all", nil
	case 'm':
		return "switch_mode", nil
	case 'o':
		return "open_current", nil
	case 's':
		return "sort_cycle", nil
	case 'p':
		return "toggle_preview", nil
	case 'c':
		return "continue", nil
	case 'q', 'n':
		return "confirm_no", nil
	case 'y':
		return "confirm_yes", nil
	case ' ':
		return "toggle_current", nil
	case 0x1b:
		next, err := reader.ReadByte()
		if err != nil {
			return "", err
		}
		if next != '[' {
			return "", nil
		}
		arrow, err := reader.ReadByte()
		if err != nil {
			return "", err
		}
		switch arrow {
		case 'A':
			return "up", nil
		case 'B':
			return "down", nil
		default:
			return "", nil
		}
	default:
		if b >= '0' && b <= '9' {
			return "toggle:" + string([]byte{b}), nil
		}
		return string([]byte{b}), nil
	}
}

func SupportsTUI(in io.Reader, out io.Writer) bool { return canUseTUI(in, out) }
func canUseTUI(in io.Reader, out io.Writer) bool {
	inFile := terminalFile(in)
	outFile := terminalFile(out)
	return isTerminal(inFile) && isTerminal(outFile)
}
func terminalFile(v any) *os.File {
	file, ok := v.(*os.File)
	if !ok {
		return nil
	}
	return file
}
func enableRawMode(file *os.File) (func() error, error) {
	getState := exec.Command("stty", "-g")
	getState.Stdin = file
	state, err := getState.Output()
	if err != nil {
		return func() error { return nil }, err
	}
	setRaw := exec.Command("stty", "-echo", "-icanon", "min", "1", "time", "0")
	setRaw.Stdin = file
	if err := setRaw.Run(); err != nil {
		return func() error { return nil }, err
	}
	restoreState := strings.TrimSpace(string(state))
	return func() error {
		restore := exec.Command("stty", restoreState)
		restore.Stdin = file
		return restore.Run()
	}, nil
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
func isTerminal(file *os.File) bool {
	if file == nil {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
func terminalSize(in io.Reader, out io.Writer) (int, int) {
	file := terminalFile(in)
	if !isTerminal(file) {
		file = terminalFile(out)
	}
	if isTerminal(file) {
		cmd := exec.Command("stty", "size")
		cmd.Stdin = file
		if raw, err := cmd.Output(); err == nil {
			parts := strings.Fields(strings.TrimSpace(string(raw)))
			if len(parts) == 2 {
				if rows, err1 := strconv.Atoi(parts[0]); err1 == nil {
					if cols, err2 := strconv.Atoi(parts[1]); err2 == nil && rows > 0 && cols > 0 {
						return cols, rows
					}
				}
			}
		}
	}
	cols := envInt("COLUMNS", 120)
	rows := envInt("LINES", 30)
	return cols, rows
}
func envInt(name string, fallback int) int {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}
func fitLine(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}
func wrapLine(text string, width int) []string {
	if width <= 1 {
		return []string{fitLine(text, width)}
	}
	remaining := []rune(text)
	lines := make([]string, 0, 4)
	for len(remaining) > 0 {
		if len(remaining) <= width {
			lines = append(lines, string(remaining))
			break
		}
		chunk := remaining[:width]
		space := -1
		for i := len(chunk) - 1; i >= 0; i-- {
			if chunk[i] == ' ' {
				space = i
				break
			}
		}
		if space > width/3 {
			lines = append(lines, string(chunk[:space]))
			remaining = remaining[space+1:]
		} else {
			lines = append(lines, string(chunk[:width-1])+"…")
			remaining = remaining[width-1:]
		}
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}
func padRight(text string, width int) string {
	prefix, plain, suffix := unwrapWholeLineColor(text)
	truncated := fitLine(plain, width)
	runes := []rune(truncated)
	if len(runes) < width {
		truncated += strings.Repeat(" ", width-len(runes))
	}
	if prefix == "" {
		return truncated
	}
	return prefix + truncated + suffix
}

func unwrapWholeLineColor(text string) (string, string, string) {
	if !strings.HasPrefix(text, "[") || !strings.HasSuffix(text, "[0m") {
		return "", text, ""
	}
	idx := strings.IndexByte(text, 'm')
	if idx <= 0 {
		return "", text, ""
	}
	prefix := text[:idx+1]
	suffix := "[0m"
	body := strings.TrimSuffix(text[idx+1:], suffix)
	return prefix, body, suffix
}

func selectedBytes(repos []project.Repository, selected map[string]bool, plans map[string]planner.ProjectPlan) int64 {
	total := int64(0)
	for _, repo := range repos {
		if !selected[repo.ID] {
			continue
		}
		if plan, ok := plans[repo.ID]; ok {
			total += plan.EstimatedBytes
		}
	}
	return total
}

func openDirectory(path string, opener func(string) error) error {
	if opener != nil {
		return opener(path)
	}
	cmd := exec.Command("open", path)
	return cmd.Start()
}

func clampItemWindow(start, itemStart, itemEnd, height, total int) int {
	if total <= height {
		return 0
	}
	if itemStart < start {
		start = itemStart
	}
	if itemEnd >= start+height {
		start = itemEnd - height + 1
	}
	maxStart := total - height
	if start < 0 {
		return 0
	}
	if start > maxStart {
		return maxStart
	}
	return start
}

func clampWindow(start, cursorRow, height, total int) int {
	if total <= height {
		return 0
	}
	if cursorRow < start {
		start = cursorRow
	}
	if cursorRow >= start+height {
		start = cursorRow - height + 1
	}
	maxStart := total - height
	if start < 0 {
		return 0
	}
	if start > maxStart {
		return maxStart
	}
	return start
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func chooseLeftWidth(width int) int {
	if width >= 180 {
		return width * 3 / 5
	}
	if width >= 120 {
		return width * 11 / 20
	}
	return maxInt(28, width/2-2)
}
func sortModeLabel(mode sortMode) string {
	switch mode {
	case sortModeName:
		return "name"
	case sortModeModified:
		return "modified"
	case sortModeSize:
		return "reclaimable_size"
	default:
		return "discovery"
	}
}
func nextSortMode(mode sortMode) sortMode {
	switch mode {
	case sortModeDiscovery:
		return sortModeName
	case sortModeName:
		return sortModeModified
	case sortModeModified:
		return sortModeSize
	default:
		return sortModeDiscovery
	}
}
func applySort(repos []project.Repository, mode sortMode, plans map[string]planner.ProjectPlan) {
	sort.SliceStable(repos, func(i, j int) bool {
		a, b := repos[i], repos[j]
		switch mode {
		case sortModeName:
			return a.Name < b.Name
		case sortModeModified:
			if a.ModifiedAt.Equal(b.ModifiedAt) {
				return a.Name < b.Name
			}
			return a.ModifiedAt.After(b.ModifiedAt)
		case sortModeSize:
			sa, sb := int64(0), int64(0)
			if p, ok := plans[a.ID]; ok {
				sa = p.EstimatedBytes
			}
			if p, ok := plans[b.ID]; ok {
				sb = p.EstimatedBytes
			}
			if sa == sb {
				return a.Name < b.Name
			}
			return sa > sb
		default:
			return false
		}
	})
}
func formatModifiedAt(modified interface {
	IsZero() bool
	Format(string) string
}) string {
	if modified.IsZero() {
		return "unknown"
	}
	return modified.Format("2006-01-02 15:04")
}
func clearScreen() string              { return "\r\x1b[3J\x1b[2J\x1b[H\x1b[1;1H" }
func clearToEndOfScreen() string       { return "\x1b[J" }
func enterAlternateScreen() string     { return "\x1b[?1049h" }
func leaveAlternateScreen() string     { return "\x1b[?1049l" }
func hideCursor() string               { return "\x1b[?25l" }
func showCursor() string               { return "\x1b[?25h" }
func color(code, text string) string   { return "\x1b[" + code + "m" + text + "\x1b[0m" }
func themeHeader(text string) string   { return color("36", text) }
func themeAccent(text string) string   { return color("37", text) }
func themeSection(text string) string  { return color("35", text) }
func themeSelected(text string) string { return color("32", text) }
func themeWarning(text string) string  { return color("33", text) }
func themeMeta(text string) string     { return color("90", text) }
func themeDivider(text string) string  { return color("34", text) }
func styleListRow(text string, current, selected bool) string {
	if current {
		return color("33", text)
	}
	if selected {
		return color("32", text)
	}
	return color("37", text)
}
func themeMetaLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, themeMeta(line))
	}
	return out
}
func themePathLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, color("90", line))
	}
	return out
}
func themeSectionLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, themeSection(line))
	}
	return out
}

var ErrCancelled = fmt.Errorf("cancelled")
