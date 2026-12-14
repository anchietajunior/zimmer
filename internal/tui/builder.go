package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	workflowsHints           = "enter or click: open in builder   n new workflow   esc back   q quit"
	builderHints             = "enter or click: edit step   a add step after the selected one   x delete   ←/→ step   esc back   q quit"
	instructionsPreview      = 5
	endOfWorkflowLabel       = "end of the workflow"
	agentDefaultLabel        = "agent default"
	minimumInstructionsWidth = 20
)

const (
	fieldKeyName         = "name"
	fieldKeyDescription  = "description"
	fieldKeyTitle        = "title"
	fieldKeyAgent        = "agent"
	fieldKeyModel        = "model"
	fieldKeyEffort       = "effort"
	fieldKeyInstructions = "instructions"
	fieldKeyArtifact     = "artifact"
	fieldKeyRun          = "run"
	fieldKeyNext         = "next"
)

var effortLevels = []string{"low", "medium", "high", "xhigh", "max"}

type builderState struct {
	workflow config.Workflow
	problems []string
	selected int
}

func (model *Model) openWorkflows() {
	model.workflowsProject = ""
	if row, found := model.selectedRow(); found {
		model.workflowsProject = row.project.Name
	}
	model.selectedWorkflow = 0
	model.reloadWorkflows()
	model.level = levelWorkflows
}

func (model *Model) reloadWorkflows() {
	workflows, err := model.home.ListWorkflows(model.workflowsProject)
	if err != nil {
		model.notice = err.Error()
	}
	model.workflows = workflows
	model.selectedWorkflow = min(model.selectedWorkflow, max(len(workflows)-1, 0))
}

func (model *Model) openBuilder(workflow config.Workflow) {
	model.builder = builderState{workflow: workflow}
	model.reloadBuilder("")
	model.level = levelBuilder
}

func (model *Model) reloadBuilder(selectID string) {
	workflow, err := config.LoadWorkflow(model.builder.workflow.Path)
	if err != nil {
		model.notice = err.Error()
		return
	}
	model.builder.workflow = workflow
	model.builder.problems = config.CheckWorkflow(workflow, model.state.agents)
	if position := slices.IndexFunc(workflow.Steps, func(step config.Step) bool { return step.ID == selectID }); position >= 0 {
		model.builder.selected = position
	}
	model.builder.selected = min(model.builder.selected, max(len(workflow.Steps)-1, 0))
}

func (model Model) selectedBuilderStep() (config.Step, bool) {
	steps := model.builder.workflow.Steps
	if len(steps) == 0 {
		return config.Step{}, false
	}
	return steps[model.builder.selected], true
}

func (model Model) updateWorkflowsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "backspace", "left", "h":
		model.level = levelOverview
	case "up", "k":
		model.selectedWorkflow = max(model.selectedWorkflow-1, 0)
	case "down", "j":
		model.selectedWorkflow = min(model.selectedWorkflow+1, max(len(model.workflows)-1, 0))
	case "enter", "right", "l":
		if len(model.workflows) > 0 {
			model.openBuilder(model.workflows[model.selectedWorkflow])
		}
	case "n":
		model.openNewWorkflowForm()
	}
	return model, nil
}

func (model Model) updateBuilderKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key != "x" {
		model.pendingDeleteID = ""
	}
	stepCount := len(model.builder.workflow.Steps)
	switch key {
	case "esc", "backspace":
		model.reloadWorkflows()
		model.level = levelWorkflows
	case "left", "h":
		model.builder.selected = max(model.builder.selected-1, 0)
	case "right", "l":
		model.builder.selected = min(model.builder.selected+1, max(stepCount-1, 0))
	case "enter":
		if stepCount > 0 {
			model.openStepForm(false)
		}
	case "a":
		model.openStepForm(true)
	case "x":
		model.deleteSelectedStep()
	}
	return model, nil
}

func (model *Model) deleteSelectedStep() {
	step, found := model.selectedBuilderStep()
	if !found {
		return
	}
	if model.pendingDeleteID != step.ID {
		model.pendingDeleteID = step.ID
		model.notice = "press x again to delete " + step.Title
		return
	}
	model.pendingDeleteID = ""
	if err := config.RemoveStep(model.builder.workflow.Path, step.ID); err != nil {
		model.notice = err.Error()
		return
	}
	model.reloadBuilder("")
	model.notice = "deleted " + step.Title
}

func (model *Model) openNewWorkspaceForm() {
	row, found := model.selectedRow()
	if !found {
		model.notice = "add a project first: press p"
		return
	}
	model.form = fieldForm{
		purpose: purposeNewWorkspace,
		title:   "New workspace in " + row.project.Name,
		note:    "A git worktree on a new branch with this name. zimmer copies the project's copy files into it.",
		project: row.project,
		fields:  []formField{newTextField(fieldKeyName, "Name", "", "feat-login")},
	}
	model.form.focus(0)
	model.overlay = overlayForm
}

func (model *Model) openNewWorkflowForm() {
	model.form = fieldForm{
		purpose: purposeNewWorkflow,
		title:   "New workflow",
		note:    "Saved in " + config.AbbreviateHome(model.home.SharedWorkflowsDir()) + ", shared by all projects.",
		fields: []formField{
			newTextField(fieldKeyName, "Name", "", "review-heavy"),
			newTextField(fieldKeyDescription, "Description", "", "one line that says when to use this workflow"),
		},
	}
	model.form.focus(0)
	model.overlay = overlayForm
}

func (model *Model) createWorkflowFromForm() {
	name := config.Slug(model.form.value(fieldKeyName))
	path := filepath.Join(model.home.SharedWorkflowsDir(), name+".md")
	if err := config.CreateWorkflow(path, model.form.value(fieldKeyDescription)); err != nil {
		model.notice = err.Error()
		return
	}
	workflow, err := config.LoadWorkflow(path)
	if err != nil {
		model.notice = err.Error()
		return
	}
	model.overlay = overlayNone
	model.openBuilder(workflow)
	model.notice = "created " + name + "; press a to add its first step"
}

func (model *Model) openStepForm(isNew bool) {
	steps := model.builder.workflow.Steps
	step := config.Step{}
	form := fieldForm{purpose: purposeStep, title: "New step in " + model.builder.workflow.Name}
	position := len(steps)
	nextID := ""
	if isNew {
		if len(steps) > 0 {
			position = model.builder.selected + 1
			form.afterID = steps[model.builder.selected].ID
		}
		if position < len(steps) {
			nextID = steps[position].ID
		}
		if len(model.state.agents) > 0 {
			step.Agent = model.state.agents[0].ID
		}
	} else {
		position = model.builder.selected
		step = steps[position]
		form.stepID = step.ID
		form.title = "Edit step " + step.Title
		if position+1 < len(steps) {
			nextID = steps[position+1].ID
		}
	}

	form.fields = []formField{
		newTextField(fieldKeyTitle, "Title", step.Title, "Plan"),
		newTextField(fieldKeyDescription, "Description", step.Description, "one line for humans"),
	}
	if step.IsShell() {
		form.fields = append(form.fields, newTextField(fieldKeyRun, "Command", step.Run, "make test"))
	} else {
		form.fields = append(form.fields,
			newChoiceField(fieldKeyAgent, "Agent", model.agentOptions(), step.Agent),
			newTextField(fieldKeyModel, "Model", step.Model, agentDefaultLabel),
			newChoiceField(fieldKeyEffort, "Effort", effortOptions(), step.Effort),
			newLongTextField(fieldKeyInstructions, "Instructions", step.Instructions, max(model.width-formValueColumn-2, minimumInstructionsWidth)),
			newTextField(fieldKeyArtifact, "Artifact", step.Artifact, "what this step hands to the next steps"),
		)
	}
	if nextOptions := nextStepOptions(steps, form.stepID); len(nextOptions) > 1 {
		form.fields = append(form.fields, newChoiceField(fieldKeyNext, "Next step", nextOptions, nextID))
	}
	form.note = "Inputs for the instructions: " + strings.Join(inputPlaceholders(steps[:position]), " ")
	form.focus(0)
	model.form = form
	model.overlay = overlayForm
}

func (model Model) agentOptions() []choiceOption {
	var options []choiceOption
	for _, agent := range model.state.agents {
		options = append(options, choiceOption{value: agent.ID, label: agent.ID})
	}
	if len(options) == 0 {
		options = append(options, choiceOption{value: "", label: "no agents in agents.md"})
	}
	return options
}

func effortOptions() []choiceOption {
	options := []choiceOption{{value: "", label: agentDefaultLabel}}
	for _, level := range effortLevels {
		options = append(options, choiceOption{value: level, label: level})
	}
	return options
}

func nextStepOptions(steps []config.Step, editedID string) []choiceOption {
	var options []choiceOption
	for _, step := range steps {
		if step.ID != editedID {
			options = append(options, choiceOption{value: step.ID, label: step.Title})
		}
	}
	return append(options, choiceOption{value: "", label: endOfWorkflowLabel})
}

func inputPlaceholders(earlierSteps []config.Step) []string {
	placeholders := []string{"{{" + config.PlaceholderTask + "}}"}
	for _, step := range earlierSteps {
		placeholders = append(placeholders, "{{"+step.ID+"}}")
	}
	return placeholders
}

func (model *Model) saveStepForm() {
	form := model.form
	step := config.Step{
		Title:        form.value(fieldKeyTitle),
		Description:  form.value(fieldKeyDescription),
		Agent:        form.value(fieldKeyAgent),
		Model:        form.value(fieldKeyModel),
		Effort:       form.value(fieldKeyEffort),
		Instructions: form.value(fieldKeyInstructions),
		Artifact:     form.value(fieldKeyArtifact),
		Run:          form.value(fieldKeyRun),
	}
	savedID := config.Slug(step.Title)
	if savedID == "" {
		model.notice = "the title needs at least one letter or digit"
		return
	}
	path := model.builder.workflow.Path
	var err error
	if form.stepID == "" {
		err = config.AddStep(path, step, form.afterID)
	} else {
		err = config.UpdateStep(path, form.stepID, step)
	}
	if err == nil && form.has(fieldKeyNext) {
		err = config.SetNextStep(path, savedID, form.value(fieldKeyNext))
	}
	if err != nil {
		model.notice = err.Error()
		return
	}
	model.overlay = overlayNone
	model.reloadBuilder(savedID)
	model.notice = "saved " + step.Title
}

func (model Model) workflowsBody() ([]string, map[int]int) {
	indexAtLine := map[int]int{}
	scope := "shared"
	if model.workflowsProject != "" {
		scope = model.workflowsProject
	}
	lines := []string{" " + accentStyle.Render("←") + " " + boldStyle.Render("Workflows") + mutedStyle.Render(" · "+scope), ""}
	if len(model.workflows) == 0 {
		return append(lines, " No workflows yet. Press n to create one."), indexAtLine
	}
	nameWidth := 10
	for _, workflow := range model.workflows {
		nameWidth = max(nameWidth, len(workflow.Name)+3)
	}
	for index, workflow := range model.workflows {
		marker := "  "
		name := padRight(workflow.Name, nameWidth)
		if index == model.selectedWorkflow {
			marker = accentStyle.Render(" ▸")
			name = accentStyle.Render(name)
		}
		scopeLabel := ""
		if workflow.InProject {
			scopeLabel = mutedStyle.Render("(project) ")
		}
		chain := strings.Join(workflow.StepTitles(), " → ")
		if chain == "" {
			chain = "no steps yet"
		}
		indexAtLine[len(lines)] = index
		lines = append(lines, marker+" "+name+scopeLabel+workflow.Description)
		indexAtLine[len(lines)] = index
		lines = append(lines, "   "+strings.Repeat(" ", nameWidth)+mutedStyle.Render(chain))
	}
	return lines, indexAtLine
}

func (model Model) builderBody() ([]string, []rect) {
	workflow := model.builder.workflow
	title := " " + accentStyle.Render("←") + " Workflows" + mutedStyle.Render(" › ") + boldStyle.Render(workflow.Name)
	lines := []string{spread(title, model.builderStatus()+" ", model.width), " " + mutedStyle.Render(workflow.Description), ""}
	if len(workflow.Steps) == 0 {
		return append(lines, " No steps yet. Press a to add the first step."), nil
	}

	items := make([]box, len(workflow.Steps))
	for index, step := range workflow.Steps {
		items[index] = box{
			selected: index == model.builder.selected,
			failed:   stepHasProblem(step, model.builder.problems),
			lines: []string{
				boldStyle.Render(step.Title),
				mutedStyle.Render(agentLabel(step, modelOrAgentDefault(step, model.state.agents))),
			},
		}
	}
	gridLines, areas := renderBoxGrid(items, model.width, len(lines))
	lines = append(lines, gridLines...)
	lines = append(lines, "")
	lines = append(lines, model.stepPanel()...)
	return lines, areas
}

func (model Model) builderStatus() string {
	switch count := len(model.builder.problems); count {
	case 0:
		return doneStyle.Render("✓ valid")
	case 1:
		return failedStyle.Render("✗ 1 problem")
	default:
		return failedStyle.Render(fmt.Sprintf("✗ %d problems", count))
	}
}

func (model Model) stepPanel() []string {
	steps := model.builder.workflow.Steps
	step := steps[model.builder.selected]
	lines := []string{" " + boldStyle.Render(step.Title) + mutedStyle.Render("  id "+step.ID)}
	addLine := func(label string, value string) {
		if value != "" {
			lines = append(lines, mutedStyle.Render("   "+padRight(label, formLabelWidth))+value)
		}
	}
	addLine("Description", step.Description)
	if step.IsShell() {
		addLine("Command", step.Run)
	} else {
		addLine("Agent", agentLabel(step, modelOrAgentDefault(step, model.state.agents)))
		addLine("Effort", effortOrAgentDefault(step, model.state.agents))
		addLine("Artifact", step.Artifact)
		lines = append(lines, instructionsPreviewLines(step.Instructions)...)
	}
	next := endOfWorkflowLabel
	if model.builder.selected+1 < len(steps) {
		next = steps[model.builder.selected+1].Title
	}
	addLine("Next step", next)
	if len(model.builder.problems) > 0 {
		lines = append(lines, "")
		for _, problem := range model.builder.problems {
			lines = append(lines, " "+failedStyle.Render(problem))
		}
	}
	return lines
}

func instructionsPreviewLines(instructions string) []string {
	if instructions == "" {
		return nil
	}
	instructionLines := strings.Split(instructions, "\n")
	if len(instructionLines) > instructionsPreview {
		instructionLines = append(instructionLines[:instructionsPreview], "…")
	}
	lines := make([]string, len(instructionLines))
	for index, line := range instructionLines {
		label := ""
		if index == 0 {
			label = "Instructions"
		}
		lines[index] = mutedStyle.Render("   "+padRight(label, formLabelWidth)) + line
	}
	return lines
}

func stepHasProblem(step config.Step, problems []string) bool {
	prefix := fmt.Sprintf("step %q:", step.Title)
	return slices.ContainsFunc(problems, func(problem string) bool { return strings.HasPrefix(problem, prefix) })
}

func modelOrAgentDefault(step config.Step, agents []config.Agent) string {
	if step.Model != "" {
		return step.Model
	}
	if agent, found := config.FindAgent(agents, step.Agent); found {
		return agent.Model
	}
	return ""
}

func effortOrAgentDefault(step config.Step, agents []config.Agent) string {
	if step.Effort != "" {
		return step.Effort
	}
	if agent, found := config.FindAgent(agents, step.Agent); found && agent.Effort != "" {
		return agent.Effort + mutedStyle.Render(" ("+agentDefaultLabel+")")
	}
	return ""
}
