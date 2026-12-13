package tui

import (
	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/anchietajunior/zimmer/internal/runner"
)

type workspaceRow struct {
	project      project.Project
	workspace    project.Workspace
	run          *runner.Run
	lastLiveLine string
}

func (row workspaceRow) key() string {
	return row.project.Name + "/" + row.workspace.Name
}

type projectGroup struct {
	project project.Project
	rows    []workspaceRow
	err     string
}

type snapshot struct {
	groups []projectGroup
	agents []config.Agent
	err    string
}

func (state snapshot) rows() []workspaceRow {
	var rows []workspaceRow
	for _, group := range state.groups {
		rows = append(rows, group.rows...)
	}
	return rows
}

func (state snapshot) row(key string) (workspaceRow, bool) {
	for _, row := range state.rows() {
		if row.key() == key {
			return row, true
		}
	}
	return workspaceRow{}, false
}

func loadSnapshot(home config.Home) snapshot {
	projects, err := project.List(home)
	if err != nil {
		return snapshot{err: err.Error()}
	}
	agents, _ := config.LoadAgents(home.AgentsPath())
	state := snapshot{agents: agents}
	for _, item := range projects {
		group := projectGroup{project: item}
		workspaces, err := item.Workspaces()
		if err != nil {
			group.err = err.Error()
		}
		for _, workspace := range workspaces {
			group.rows = append(group.rows, loadRow(home, item, workspace))
		}
		state.groups = append(state.groups, group)
	}
	return state
}

func loadRow(home config.Home, item project.Project, workspace project.Workspace) workspaceRow {
	row := workspaceRow{project: item, workspace: workspace}
	latest, err := runner.Latest(home, item.Name, workspace.Name)
	if err != nil || latest == nil {
		return row
	}
	row.run = latest
	if current := latest.CurrentStepIndex(); current >= 0 && latest.Steps[current].Record.Status == runner.StatusRunning {
		row.lastLiveLine = runner.LastOutputLine(latest.Steps[current].Files.Log)
	}
	return row
}
