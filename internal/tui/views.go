package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/runner"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	overviewHints  = "enter open   n new task   r new run here   w new workspace   e workflows   / jump   p add project   q quit"
	workspaceHints = "enter or click: open step   ←/→ step   s stop   r resume or new run   esc back   q quit"
	stepHints      = "esc back   tab Live/Prompt/Artifact   ↑/↓ scroll   ←/→ previous/next step   r retry   q quit"
)

func (model Model) View() string {
	if model.width == 0 {
		return ""
	}
	var body []string
	var hints string
	switch {
	case model.overlay == overlayTask:
		body, hints = model.taskForm.view(), taskFormHints
	case model.overlay == overlayJump:
		body, hints = model.jumpForm.view(), jumpHints
	case model.overlay == overlayAddProject:
		body, hints = model.addProjectView(), addProjectHints
	case model.overlay == overlayForm:
		body, hints = model.form.view(), model.form.hints()
	case model.level == levelWorkflows:
		body, _ = model.workflowsBody()
		hints = workflowsHints
	case model.level == levelBuilder:
		body, _ = model.builderBody()
		hints = builderHints
	case model.level == levelOverview:
		body, _ = model.overviewBody()
		hints = overviewHints
	case model.level == levelWorkspace:
		body, _ = model.workspaceBody()
		hints = workspaceHints
	default:
		body = model.stepBody()
		hints = stepHints
	}
	return model.screen(body, hints)
}

func (model Model) screen(body []string, hints string) string {
	bodyHeight := max(model.height-footerLines, 0)
	if len(body) > bodyHeight {
		body = body[:bodyHeight]
	}
	for len(body) < bodyHeight {
		body = append(body, "")
	}
	notice := ""
	if model.notice != "" {
		notice = " " + runningStyle.Render(firstLine(model.notice))
	}
	lines := append(body, notice, " "+mutedStyle.Render(hints))
	for index, line := range lines {
		lines[index] = ansi.Truncate(line, model.width, "")
	}
	return strings.Join(lines, "\n")
}

func (model Model) overviewBody() ([]string, map[int]string) {
	keyAtLine := map[int]string{}
	lines := []string{spread(" "+boldStyle.Render("zimmer"), model.overviewSummary()+" ", model.width), ""}
	switch {
	case !model.loaded:
		return append(lines, " Loading…"), keyAtLine
	case model.state.err != "":
		return append(lines, " "+failedStyle.Render(model.state.err)), keyAtLine
	case len(model.state.groups) == 0:
		return append(lines,
			" No projects yet.",
			" Press p to add one, or run: zimmer project add <path>",
		), keyAtLine
	}

	nameWidth, workflowWidth := model.overviewColumnWidths()
	for _, group := range model.state.groups {
		lines = append(lines, " "+boldStyle.Render(group.project.Name)+"  "+mutedStyle.Render(config.AbbreviateHome(group.project.Path)))
		if group.err != "" {
			lines = append(lines, "   "+failedStyle.Render(firstLine(group.err)))
		}
		for _, row := range group.rows {
			keyAtLine[len(lines)] = row.key()
			lines = append(lines, model.overviewRow(row, nameWidth, workflowWidth))
		}
		lines = append(lines, "")
	}
	return lines, keyAtLine
}

func (model Model) overviewSummary() string {
	running, failed := 0, 0
	for _, row := range model.state.rows() {
		if row.run == nil {
			continue
		}
		switch row.run.Status() {
		case runner.StatusRunning:
			running++
		case runner.StatusFailed:
			failed++
		}
	}
	var parts []string
	if running > 0 {
		parts = append(parts, runningStyle.Render(fmt.Sprintf("%d running", running)))
	}
	if failed > 0 {
		parts = append(parts, failedStyle.Render(fmt.Sprintf("%d failed", failed)))
	}
	return strings.Join(parts, mutedStyle.Render(" · "))
}

func (model Model) overviewColumnWidths() (int, int) {
	nameWidth, workflowWidth := 10, 8
	for _, row := range model.state.rows() {
		nameWidth = max(nameWidth, len(row.workspace.Name))
		if row.run != nil {
			workflowWidth = max(workflowWidth, len(row.run.Info.Workflow))
		}
	}
	return nameWidth + 3, workflowWidth + 3
}

func (model Model) overviewRow(row workspaceRow, nameWidth int, workflowWidth int) string {
	marker := "  "
	name := padRight(row.workspace.Name, nameWidth)
	if row.key() == model.selectedKey {
		marker = accentStyle.Render(" ▸")
		name = accentStyle.Render(name)
	}
	left := marker + " " + name
	if row.run == nil {
		return left + padRight("", workflowWidth) + mutedStyle.Render("no run")
	}
	left += padRight(row.run.Info.Workflow, workflowWidth)
	right := runStatusText(*row.run, model.frame, model.now) + " "
	available := model.width - lipgloss.Width(left) - lipgloss.Width(right) - 2
	line := model.stepLine(*row.run, false)
	if lipgloss.Width(line) > available {
		line = model.stepLine(*row.run, true)
	}
	return spread(left+line, right, model.width)
}

func (model Model) stepLine(run runner.Run, compact bool) string {
	var parts []string
	for _, state := range run.Steps {
		icon := statusIcon(stepStatus(run, state), model.frame)
		if compact {
			parts = append(parts, icon)
		} else {
			parts = append(parts, icon+" "+state.Step.Title)
		}
	}
	if !compact {
		return strings.Join(parts, mutedStyle.Render(" ── "))
	}
	line := strings.Join(parts, " ")
	if current := run.CurrentStepIndex(); current >= 0 {
		line += " " + run.Steps[current].Step.Title
	}
	return line
}

func (model Model) workspaceBody() ([]string, []rect) {
	row, found := model.selectedRow()
	if !found {
		return []string{" " + accentStyle.Render("←") + " " + mutedStyle.Render("workspace not found: "+model.selectedKey)}, nil
	}
	title := " " + accentStyle.Render("←") + " " + row.project.Name + mutedStyle.Render(" › ") + boldStyle.Render(row.workspace.Name)
	if row.run == nil {
		return []string{title, "", " No runs in this workspace yet. Press r to start one."}, nil
	}
	run := *row.run
	title += mutedStyle.Render(" · " + run.Info.Workflow)
	lines := []string{spread(title, runStatusText(run, model.frame, model.now)+" ", model.width), ""}

	items := make([]box, len(run.Steps))
	for index, state := range run.Steps {
		liveLine := ""
		if stepStatus(run, state) == runner.StatusRunning && row.lastLiveLine != "" {
			liveLine = mutedStyle.Render("› " + row.lastLiveLine)
		}
		items[index] = box{
			selected: index == model.selectedStep,
			lines: []string{
				boldStyle.Render(state.Step.Title),
				mutedStyle.Render(agentLabel(state.Step, model.stepModel(state))),
				stepStatusText(run, index, model.frame, model.now),
				liveLine,
			},
		}
	}
	gridLines, areas := renderBoxGrid(items, model.width, len(lines))
	lines = append(lines, gridLines...)
	lines = append(lines, "", " "+mutedStyle.Render("Task: ")+firstLine(run.Task))
	return lines, areas
}

func (model Model) selectedStepState() (runner.Run, runner.StepState, bool) {
	run, found := model.selectedRun()
	if !found || model.selectedStep >= len(run.Steps) {
		return runner.Run{}, runner.StepState{}, false
	}
	return *run, run.Steps[model.selectedStep], true
}

func (model Model) stepBody() []string {
	row, _ := model.selectedRow()
	run, state, found := model.selectedStepState()
	if !found {
		return []string{" " + accentStyle.Render("←") + " " + mutedStyle.Render("step not found")}
	}
	title := " " + accentStyle.Render("←") + " " + row.workspace.Name + mutedStyle.Render(" › ") + boldStyle.Render(state.Step.Title)
	separator := mutedStyle.Render(strings.Repeat("─", model.width))
	tabs := model.tabsLine() + " "
	labelWidth := max(model.width-lipgloss.Width(tabs)-2, 1)
	label := ansi.Truncate(" "+agentLabel(state.Step, model.stepModel(state)), labelWidth, "…")
	lines := []string{
		spread(title, stepStatusText(run, model.selectedStep, model.frame, model.now)+" ", model.width),
		spread(mutedStyle.Render(label), tabs, model.width),
		separator,
	}
	lines = append(lines, strings.Split(model.viewport.View(), "\n")...)
	return append(lines, separator)
}

func (model Model) stepModel(state runner.StepState) string {
	if state.Record.Model != "" {
		return state.Record.Model
	}
	if agent, found := config.FindAgent(model.state.agents, state.Step.Agent); found {
		return agent.Model
	}
	return ""
}

func (model Model) tabsLine() string {
	var parts []string
	for index, name := range tabNames {
		label := " " + name + " "
		if stepTab(index) == model.tab {
			parts = append(parts, activeTab.Render(label))
		} else {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, " ")
}

func (model Model) tabAreas() []rect {
	totalWidth := 0
	for index, name := range tabNames {
		if index > 0 {
			totalWidth++
		}
		totalWidth += len(name) + 2
	}
	x := model.width - 1 - totalWidth
	areas := make([]rect, len(tabNames))
	for index, name := range tabNames {
		areas[index] = rect{x: x, y: 1, width: len(name) + 2, height: 1}
		x += len(name) + 3
	}
	return areas
}

func (model *Model) refreshStepContent() {
	if model.level != levelStep {
		return
	}
	_, state, found := model.selectedStepState()
	if !found {
		model.viewport.SetContent("")
		return
	}
	content := ""
	switch model.tab {
	case tabLive:
		content = runner.ReadLogTail(state.Files.Log, liveLogMaxBytes)
		if content == "" {
			content = "(no output yet)"
		}
	case tabPrompt:
		prompt, err := os.ReadFile(state.Files.Prompt)
		content = string(prompt)
		if err != nil {
			content = "(the step has not started)"
		}
	case tabArtifact:
		content = state.Record.Artifact
		if content == "" {
			content = "(no artifact yet)"
		}
	}
	wrapWidth := max(model.width-2, 10)
	wrapped := ansi.Wrap(strings.TrimRight(content, "\n"), wrapWidth, "")
	model.viewport.SetContent(indent(wrapped))
	if model.follow {
		model.viewport.GotoBottom()
	}
}

func indent(text string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		lines[index] = " " + line
	}
	return strings.Join(lines, "\n")
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}
