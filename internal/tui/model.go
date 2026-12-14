package tui

import (
	"time"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/runner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

type level int

const (
	levelOverview level = iota
	levelWorkspace
	levelStep
	levelWorkflows
	levelBuilder
)

type stepTab int

const (
	tabLive stepTab = iota
	tabPrompt
	tabArtifact
)

var tabNames = []string{"Live", "Prompt", "Artifact"}

type overlay int

const (
	overlayNone overlay = iota
	overlayTask
	overlayJump
	overlayAddProject
	overlayForm
)

const (
	snapshotInterval = time.Second
	frameInterval    = 120 * time.Millisecond
	liveLogMaxBytes  = 256 * 1024
	headerLines      = 3
	footerLines      = 2
)

type Focus struct {
	Project   string
	Workspace string
}

type Model struct {
	home         config.Home
	width        int
	height       int
	frame        int
	now          time.Time
	state        snapshot
	loaded       bool
	level        level
	selectedKey  string
	selectedStep int
	tab          stepTab
	viewport     viewport.Model
	follow       bool
	overlay      overlay
	taskForm     taskForm
	jumpForm     jumpForm
	pathInput    textinput.Model
	notice       string

	workflowsProject string
	workflows        []config.Workflow
	selectedWorkflow int
	builder          builderState
	form             fieldForm
	pendingDeleteID  string
}

type snapshotTickMsg struct{}
type snapshotLoadedMsg snapshot
type frameTickMsg time.Time

type actionDoneMsg struct {
	notice   string
	focusKey string
}

func Run(home config.Home, focus Focus) error {
	model := newModel(home, focus)
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := program.Run()
	return err
}

func newModel(home config.Home, focus Focus) Model {
	model := Model{home: home, viewport: viewport.New(0, 0), follow: true, now: time.Now()}
	if focus.Project != "" {
		model.selectedKey = focus.Project + "/" + focus.Workspace
		model.level = levelWorkspace
	}
	return model
}

func (model Model) Init() tea.Cmd {
	return tea.Batch(loadSnapshotCmd(model.home), frameTick())
}

func loadSnapshotCmd(home config.Home) tea.Cmd {
	return func() tea.Msg { return snapshotLoadedMsg(loadSnapshot(home)) }
}

func frameTick() tea.Cmd {
	return tea.Tick(frameInterval, func(now time.Time) tea.Msg { return frameTickMsg(now) })
}

func (model Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		model.width = msg.Width
		model.height = msg.Height
		model.resizeViewport()
		model.refreshStepContent()
		return model, nil
	case frameTickMsg:
		model.frame++
		model.now = time.Time(msg)
		return model, frameTick()
	case snapshotTickMsg:
		return model, loadSnapshotCmd(model.home)
	case snapshotLoadedMsg:
		model.applySnapshot(snapshot(msg))
		return model, tea.Tick(snapshotInterval, func(time.Time) tea.Msg { return snapshotTickMsg{} })
	case actionDoneMsg:
		model.notice = msg.notice
		if msg.focusKey != "" {
			model.selectedKey = msg.focusKey
			model.level = levelWorkspace
			model.selectedStep = 0
		}
		return model, loadSnapshotCmd(model.home)
	case editorDoneMsg:
		if model.overlay == overlayForm {
			model.form.applyEditorResult(msg)
		} else {
			model.taskForm.applyEditorResult(msg)
		}
		return model, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return model, tea.Quit
		}
		if model.overlay != overlayNone {
			return model.updateOverlay(msg)
		}
		return model.updateKey(msg)
	case tea.MouseMsg:
		if model.overlay != overlayNone {
			return model, nil
		}
		return model.updateMouse(msg)
	}
	if model.overlay != overlayNone {
		return model.forwardToOverlay(msg)
	}
	return model, nil
}

func (model *Model) applySnapshot(state snapshot) {
	model.state = state
	model.loaded = true
	if _, found := state.row(model.selectedKey); !found {
		rows := state.rows()
		if len(rows) > 0 && model.level == levelOverview {
			model.selectedKey = rows[0].key()
		}
	}
	if model.level == levelStep {
		model.refreshStepContent()
	}
}

func (model Model) selectedRow() (workspaceRow, bool) {
	return model.state.row(model.selectedKey)
}

func (model Model) selectedRun() (*runner.Run, bool) {
	row, found := model.selectedRow()
	if !found || row.run == nil {
		return nil, false
	}
	return row.run, true
}

func (model *Model) moveRowSelection(delta int) {
	rows := model.state.rows()
	if len(rows) == 0 {
		return
	}
	current := 0
	for index, row := range rows {
		if row.key() == model.selectedKey {
			current = index
		}
	}
	next := min(max(current+delta, 0), len(rows)-1)
	model.selectedKey = rows[next].key()
}

func (model *Model) zoomIntoWorkspace(key string) {
	model.selectedKey = key
	model.level = levelWorkspace
	model.selectedStep = 0
	if run, found := model.selectedRun(); found {
		if current := run.CurrentStepIndex(); current >= 0 {
			model.selectedStep = current
		}
	}
}

func (model *Model) zoomIntoStep(index int) {
	model.selectedStep = index
	model.level = levelStep
	model.tab = tabLive
	model.follow = true
	model.viewport.GotoTop()
	model.refreshStepContent()
}

func (model *Model) moveStepSelection(delta int) {
	run, found := model.selectedRun()
	if !found || len(run.Steps) == 0 {
		return
	}
	model.selectedStep = min(max(model.selectedStep+delta, 0), len(run.Steps)-1)
}

func (model *Model) resizeViewport() {
	model.viewport.Width = model.width
	model.viewport.Height = max(model.height-headerLines-footerLines-1, 1)
}
