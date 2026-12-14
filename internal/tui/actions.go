package tui

import (
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/launch"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/anchietajunior/zimmer/internal/runner"
	tea "github.com/charmbracelet/bubbletea"
)

func startTaskCmd(home config.Home, form taskForm) tea.Cmd {
	task := form.taskText()
	workflowName := form.workflows[form.workflowIndex].Name
	workspaceName := form.workspaceName.Value()
	return func() tea.Msg {
		workflow, err := launch.LoadValidWorkflow(home, form.project.Name, workflowName)
		if err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		var workspace project.Workspace
		if form.workspace != nil {
			workspace = *form.workspace
		} else {
			workspace, _, err = launch.CreateWorkspaceForTask(form.project, task, workspaceName)
			if err != nil {
				return actionDoneMsg{notice: err.Error()}
			}
		}
		runDir, err := launch.CreateRun(home, form.project, workspace, workflow, task)
		if err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		if err := runner.SpawnDetached(runDir); err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		return actionDoneMsg{
			notice:   "started " + workflowName + " in " + form.project.Name + "/" + workspace.Name,
			focusKey: form.project.Name + "/" + workspace.Name,
		}
	}
}

func (model Model) stopSelectedRun() tea.Cmd {
	run, found := model.selectedRun()
	if !found {
		return nil
	}
	stopped := *run
	return func() tea.Msg {
		if err := runner.Stop(stopped); err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		return actionDoneMsg{notice: "stopping " + stopped.ID}
	}
}

func (model Model) resumeSelectedRun() tea.Cmd {
	row, found := model.selectedRow()
	if !found || row.run == nil {
		return nil
	}
	return func() tea.Msg {
		if err := launch.CheckResumable(model.home, row.project, row.workspace, *row.run); err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		if err := runner.SpawnDetached(row.run.Dir); err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		return actionDoneMsg{notice: "resumed " + row.run.ID}
	}
}

func addProjectCmd(home config.Home, path string) tea.Cmd {
	return func() tea.Msg {
		added, err := project.Add(home, path, "")
		if err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		return actionDoneMsg{notice: "added project " + added.Name}
	}
}

func newWorkspaceCmd(target project.Project, name string) tea.Cmd {
	return func() tea.Msg {
		workspace, report, err := target.NewWorkspace(config.Slug(name), "")
		if err != nil {
			return actionDoneMsg{notice: err.Error()}
		}
		notice := "created workspace " + target.Name + "/" + workspace.Name
		if len(report) > 0 {
			notice += " · " + strings.Join(report, ", ")
		}
		return actionDoneMsg{notice: notice}
	}
}
