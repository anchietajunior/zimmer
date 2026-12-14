package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

func (model Model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	model.notice = ""
	switch msg.String() {
	case "q":
		return model, tea.Quit
	case "/":
		model.openJump()
		return model, nil
	}
	switch model.level {
	case levelOverview:
		return model.updateOverviewKey(msg)
	case levelWorkspace:
		return model.updateWorkspaceKey(msg)
	case levelWorkflows:
		return model.updateWorkflowsKey(msg)
	case levelBuilder:
		return model.updateBuilderKey(msg)
	default:
		return model.updateStepKey(msg)
	}
}

func (model Model) updateOverviewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		model.moveRowSelection(-1)
	case "down", "j":
		model.moveRowSelection(1)
	case "enter", "right", "l":
		if _, found := model.selectedRow(); found {
			model.zoomIntoWorkspace(model.selectedKey)
		}
	case "n":
		model.openTaskForm(true)
	case "r":
		model.openTaskForm(false)
	case "p":
		model.openAddProject()
	case "w":
		model.openNewWorkspaceForm()
	case "e":
		model.openWorkflows()
	}
	return model, nil
}

func (model Model) updateWorkspaceKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "backspace":
		model.level = levelOverview
	case "left", "h":
		model.moveStepSelection(-1)
	case "right", "l":
		model.moveStepSelection(1)
	case "enter":
		if run, found := model.selectedRun(); found && len(run.Steps) > 0 {
			model.zoomIntoStep(model.selectedStep)
		}
	case "s":
		return model, model.stopSelectedRun()
	case "r":
		if run, found := model.selectedRun(); found && run.CanResume() {
			return model, model.resumeSelectedRun()
		}
		model.openTaskForm(false)
	}
	return model, nil
}

func (model Model) updateStepKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "backspace":
		model.level = levelWorkspace
	case "tab":
		model.switchTab((model.tab + 1) % stepTab(len(tabNames)))
	case "shift+tab":
		model.switchTab((model.tab + stepTab(len(tabNames)) - 1) % stepTab(len(tabNames)))
	case "left", "h":
		model.moveStepSelection(-1)
		model.follow = true
		model.refreshStepContent()
	case "right", "l":
		model.moveStepSelection(1)
		model.follow = true
		model.refreshStepContent()
	case "up", "k":
		model.viewport.ScrollUp(1)
		model.follow = model.viewport.AtBottom()
	case "down", "j":
		model.viewport.ScrollDown(1)
		model.follow = model.viewport.AtBottom()
	case "pgup":
		model.viewport.PageUp()
		model.follow = model.viewport.AtBottom()
	case "pgdown", " ":
		model.viewport.PageDown()
		model.follow = model.viewport.AtBottom()
	case "home", "g":
		model.viewport.GotoTop()
		model.follow = false
	case "end", "G":
		model.viewport.GotoBottom()
		model.follow = true
	case "s":
		return model, model.stopSelectedRun()
	case "r":
		return model, model.resumeSelectedRun()
	}
	return model, nil
}

func (model *Model) switchTab(tab stepTab) {
	model.tab = tab
	model.follow = tab == tabLive
	model.viewport.GotoTop()
	model.refreshStepContent()
}

func (model Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if tea.MouseEvent(msg).IsWheel() && model.level == levelStep {
		if msg.Button == tea.MouseButtonWheelUp {
			model.viewport.ScrollUp(3)
		} else if msg.Button == tea.MouseButtonWheelDown {
			model.viewport.ScrollDown(3)
		}
		model.follow = model.viewport.AtBottom()
		return model, nil
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return model, nil
	}
	model.notice = ""
	clickedBack := msg.Y == 0 && msg.X <= 3
	switch model.level {
	case levelOverview:
		_, keyAtLine := model.overviewBody()
		if key, found := keyAtLine[msg.Y]; found {
			model.zoomIntoWorkspace(key)
		}
	case levelWorkspace:
		if clickedBack {
			model.level = levelOverview
			return model, nil
		}
		_, areas := model.workspaceBody()
		for index, area := range areas {
			if area.contains(msg.X, msg.Y) {
				model.zoomIntoStep(index)
			}
		}
	case levelWorkflows:
		if clickedBack {
			model.level = levelOverview
			return model, nil
		}
		_, indexAtLine := model.workflowsBody()
		if index, found := indexAtLine[msg.Y]; found {
			model.openBuilder(model.workflows[index])
		}
	case levelBuilder:
		if clickedBack {
			model.reloadWorkflows()
			model.level = levelWorkflows
			return model, nil
		}
		_, areas := model.builderBody()
		for index, area := range areas {
			if area.contains(msg.X, msg.Y) {
				model.builder.selected = index
				model.openStepForm(false)
			}
		}
	case levelStep:
		if clickedBack {
			model.level = levelWorkspace
			return model, nil
		}
		if msg.Y == 1 {
			for tab, area := range model.tabAreas() {
				if area.contains(msg.X, msg.Y) {
					model.switchTab(stepTab(tab))
				}
			}
		}
	}
	return model, nil
}
