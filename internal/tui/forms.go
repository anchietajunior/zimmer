package tui

import (
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	taskFormHints       = "enter start   tab next field   ↑/↓ workflow   ctrl+e task in $EDITOR   esc cancel"
	jumpHints           = "type to filter   ↑/↓ select   enter open   esc cancel"
	addProjectHints     = "enter add   esc cancel"
	workspaceSlugLength = 30
)

const (
	fieldTask = iota
	fieldWorkflow
	fieldWorkspaceName
)

type taskForm struct {
	project       project.Project
	workspace     *project.Workspace
	workflows     []config.Workflow
	workflowIndex int
	field         int
	task          textinput.Model
	workspaceName textinput.Model
	nameEdited    bool
	editorText    string
}

type editorDoneMsg struct {
	text string
	err  error
}

func (model *Model) openTaskForm(newWorkspace bool) {
	row, found := model.selectedRow()
	if !found {
		model.notice = "select a workspace first"
		return
	}
	workflows, err := model.home.ListWorkflows(row.project.Name)
	if err != nil {
		model.notice = err.Error()
		return
	}
	if len(workflows) == 0 {
		model.notice = "no workflows yet; run: zimmer init"
		return
	}
	form := taskForm{project: row.project, workflows: workflows, task: textinput.New(), workspaceName: textinput.New()}
	form.task.Placeholder = "what should the agents do?"
	form.task.Prompt = ""
	form.task.Focus()
	form.workspaceName.Prompt = ""
	if !newWorkspace {
		workspace := row.workspace
		form.workspace = &workspace
	}
	if row.run != nil {
		for index, workflow := range workflows {
			if workflow.Name == row.run.Info.Workflow {
				form.workflowIndex = index
			}
		}
	}
	model.taskForm = form
	model.overlay = overlayTask
}

func (form taskForm) fieldCount() int {
	if form.workspace == nil {
		return 3
	}
	return 2
}

func (form *taskForm) focusField(field int) {
	form.field = field
	form.task.Blur()
	form.workspaceName.Blur()
	switch field {
	case fieldTask:
		form.task.Focus()
	case fieldWorkspaceName:
		form.workspaceName.Focus()
	}
}

func (form taskForm) taskText() string {
	if form.editorText != "" {
		return strings.TrimSpace(form.editorText)
	}
	return strings.TrimSpace(form.task.Value())
}

func (form *taskForm) applyEditorResult(msg editorDoneMsg) {
	if msg.err != nil || strings.TrimSpace(msg.text) == "" {
		return
	}
	form.editorText = msg.text
	form.task.SetValue(firstLine(msg.text))
	if !form.nameEdited {
		form.workspaceName.SetValue(config.ShortSlug(msg.text, workspaceSlugLength))
	}
}

func (form taskForm) view() []string {
	title := " " + boldStyle.Render("New task in "+form.project.Name)
	if form.workspace != nil {
		title = " " + boldStyle.Render("New run in "+form.project.Name+"/"+form.workspace.Name)
	}
	lines := []string{title, ""}
	taskValue := form.task.View()
	editorLineCount := strings.Count(strings.TrimSpace(form.editorText), "\n") + 1
	if form.editorText != "" && editorLineCount > 1 {
		taskValue += mutedStyle.Render("  (from $EDITOR, " + strconv.Itoa(editorLineCount) + " lines)")
	}
	lines = append(lines, form.label("Task", fieldTask)+taskValue)
	for index, workflow := range form.workflows {
		label := strings.Repeat(" ", 14)
		if index == 0 {
			label = form.label("Workflow", fieldWorkflow)
		}
		marker := "  "
		name := padRight(workflow.Name, 12)
		if index == form.workflowIndex {
			marker = accentStyle.Render("▸ ")
			name = accentStyle.Render(name)
		}
		lines = append(lines, label+marker+name+mutedStyle.Render(workflow.Description))
	}
	if form.workspace == nil {
		lines = append(lines, form.label("Workspace", fieldWorkspaceName)+form.workspaceName.View())
	}
	return lines
}

func (form taskForm) label(name string, field int) string {
	text := "   " + padRight(name, 11)
	if form.field == field {
		return accentStyle.Render(text)
	}
	return mutedStyle.Render(text)
}

func (model Model) updateOverlay(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "esc" {
		model.overlay = overlayNone
		return model, nil
	}
	switch model.overlay {
	case overlayTask:
		return model.updateTaskForm(msg)
	case overlayJump:
		return model.updateJump(msg)
	case overlayForm:
		return model.updateFieldForm(msg)
	default:
		return model.updateAddProject(msg)
	}
}

func (model Model) forwardToOverlay(msg tea.Msg) (tea.Model, tea.Cmd) {
	var command tea.Cmd
	switch model.overlay {
	case overlayTask:
		model.taskForm.task, command = model.taskForm.task.Update(msg)
	case overlayJump:
		model.jumpForm.query, command = model.jumpForm.query.Update(msg)
	case overlayAddProject:
		model.pathInput, command = model.pathInput.Update(msg)
	case overlayForm:
		return model.forwardToFieldForm(msg)
	}
	return model, command
}

func (model Model) updateTaskForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	form := &model.taskForm
	switch msg.String() {
	case "tab":
		form.focusField((form.field + 1) % form.fieldCount())
		return model, nil
	case "shift+tab":
		form.focusField((form.field + form.fieldCount() - 1) % form.fieldCount())
		return model, nil
	case "enter":
		if form.taskText() == "" {
			model.notice = "write the task first"
			return model, nil
		}
		model.overlay = overlayNone
		return model, startTaskCmd(model.home, *form)
	case "ctrl+e":
		return model, openEditorCmd(form.taskText())
	}

	var command tea.Cmd
	switch form.field {
	case fieldTask:
		before := form.task.Value()
		form.task, command = form.task.Update(msg)
		if form.task.Value() != before {
			form.editorText = ""
			if !form.nameEdited {
				form.workspaceName.SetValue(config.ShortSlug(form.task.Value(), workspaceSlugLength))
			}
		}
	case fieldWorkflow:
		switch msg.String() {
		case "up", "k":
			form.workflowIndex = max(form.workflowIndex-1, 0)
		case "down", "j":
			form.workflowIndex = min(form.workflowIndex+1, len(form.workflows)-1)
		}
	case fieldWorkspaceName:
		before := form.workspaceName.Value()
		form.workspaceName, command = form.workspaceName.Update(msg)
		if form.workspaceName.Value() != before {
			form.nameEdited = true
		}
	}
	return model, command
}

func openEditorCmd(initialText string) tea.Cmd {
	file, err := os.CreateTemp("", "zimmer-task-*.md")
	if err != nil {
		return func() tea.Msg { return editorDoneMsg{err: err} }
	}
	_, _ = file.WriteString(initialText)
	_ = file.Close()
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	command := exec.Command("sh", "-c", editor+` "$1"`, "sh", file.Name())
	return tea.ExecProcess(command, func(err error) tea.Msg {
		content, readErr := os.ReadFile(file.Name())
		_ = os.Remove(file.Name())
		if err == nil {
			err = readErr
		}
		return editorDoneMsg{text: string(content), err: err}
	})
}

type jumpForm struct {
	query   textinput.Model
	matches []string
	index   int
}

func (model *Model) openJump() {
	query := textinput.New()
	query.Prompt = " / "
	query.Placeholder = "project/workspace"
	query.Focus()
	model.jumpForm = jumpForm{query: query}
	model.jumpForm.filter(model.state)
	model.overlay = overlayJump
}

func (form *jumpForm) filter(state snapshot) {
	needle := strings.ToLower(form.query.Value())
	form.matches = nil
	for _, row := range state.rows() {
		if strings.Contains(strings.ToLower(row.key()), needle) {
			form.matches = append(form.matches, row.key())
		}
	}
	form.index = min(form.index, max(len(form.matches)-1, 0))
}

func (form jumpForm) view() []string {
	lines := []string{" " + boldStyle.Render("Jump to a workspace"), "", form.query.View(), ""}
	for index, key := range form.matches {
		if index == form.index {
			lines = append(lines, accentStyle.Render(" ▸ "+key))
		} else {
			lines = append(lines, "   "+key)
		}
	}
	if len(form.matches) == 0 {
		lines = append(lines, mutedStyle.Render("   no match"))
	}
	return lines
}

func (model Model) updateJump(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	form := &model.jumpForm
	switch msg.String() {
	case "up":
		form.index = max(form.index-1, 0)
		return model, nil
	case "down":
		form.index = min(form.index+1, max(len(form.matches)-1, 0))
		return model, nil
	case "enter":
		model.overlay = overlayNone
		if len(form.matches) > 0 {
			model.zoomIntoWorkspace(form.matches[form.index])
		}
		return model, nil
	}
	var command tea.Cmd
	form.query, command = form.query.Update(msg)
	form.filter(model.state)
	return model, command
}

func (model *Model) openAddProject() {
	input := textinput.New()
	input.Prompt = "   Path  "
	input.Placeholder = "~/dev/my-project"
	input.Focus()
	model.pathInput = input
	model.overlay = overlayAddProject
}

func (model Model) addProjectView() []string {
	return []string{" " + boldStyle.Render("Add a project"), "", model.pathInput.View(), "", mutedStyle.Render("   The folder must be a git repository. The project name is the folder name.")}
}

func (model Model) updateAddProject(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "enter" {
		model.overlay = overlayNone
		return model, addProjectCmd(model.home, strings.TrimSpace(model.pathInput.Value()))
	}
	var command tea.Cmd
	model.pathInput, command = model.pathInput.Update(msg)
	return model, command
}
