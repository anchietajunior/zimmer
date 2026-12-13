package tui

import (
	"strings"
	"testing"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/anchietajunior/zimmer/internal/runner"
	tea "github.com/charmbracelet/bubbletea"
)

func testModel() Model {
	steps := []runner.StepState{
		{Step: config.Step{ID: "plan", Title: "Plan", Agent: "claude"}, Record: runner.StepRecord{Status: runner.StatusDone}},
		{Step: config.Step{ID: "code", Title: "Code", Agent: "codex"}, Record: runner.StepRecord{Status: runner.StatusFailed}},
		{Step: config.Step{ID: "review", Title: "Review", Agent: "claude"}, Record: runner.StepRecord{Status: runner.StatusWaiting}},
	}
	run := &runner.Run{ID: "run-1", Info: runner.RunInfo{Workflow: "simple", Status: runner.StatusFailed}, Steps: steps}
	shop := project.Project{Name: "shop", Path: "/tmp/shop"}
	model := newModel(config.Home{Dir: "/tmp/zimmer-test"}, Focus{})
	model.width, model.height = 120, 30
	model.resizeViewport()
	model.applySnapshot(snapshot{groups: []projectGroup{{
		project: shop,
		rows: []workspaceRow{
			{project: shop, workspace: project.Workspace{Name: "main"}},
			{project: shop, workspace: project.Workspace{Name: "feat-login"}, run: run},
		},
	}}})
	return model
}

func click(model Model, x int, y int) Model {
	updated, _ := model.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	return updated.(Model)
}

func TestOverviewShowsEachWorkspaceWithItsSteps(t *testing.T) {
	view := testModel().View()

	for _, want := range []string{"shop", "main", "no run", "feat-login", "Plan", "Code", "Review", "1 failed"} {
		if !strings.Contains(view, want) {
			t.Errorf("overview is missing %q:\n%s", want, view)
		}
	}
}

func TestClicksZoomInAndOut(t *testing.T) {
	model := testModel()
	_, keyAtLine := model.overviewBody()
	rowLine := -1
	for line, key := range keyAtLine {
		if key == "shop/feat-login" {
			rowLine = line
		}
	}

	model = click(model, 10, rowLine)
	if model.level != levelWorkspace || model.selectedKey != "shop/feat-login" {
		t.Fatalf("after row click: level %d, key %s", model.level, model.selectedKey)
	}
	if model.selectedStep != 1 {
		t.Fatalf("zooming into a failed run should select the failed step, got %d", model.selectedStep)
	}

	_, areas := model.workspaceBody()
	model = click(model, areas[2].x+1, areas[2].y+1)
	if model.level != levelStep || model.selectedStep != 2 {
		t.Fatalf("after box click: level %d, step %d", model.level, model.selectedStep)
	}

	artifactTab := model.tabAreas()[tabArtifact]
	model = click(model, artifactTab.x, artifactTab.y)
	if model.tab != tabArtifact {
		t.Fatalf("after tab click: tab %d", model.tab)
	}

	model = click(model, 1, 0)
	if model.level != levelWorkspace {
		t.Fatalf("clicking ← in the step view should return to the workspace view")
	}
	model = click(model, 1, 0)
	if model.level != levelOverview {
		t.Fatalf("clicking ← in the workspace view should return to the overview")
	}
}

func TestBoxGridWrapsToTheTerminalWidth(t *testing.T) {
	items := []box{{lines: []string{"A"}}, {lines: []string{"B"}}, {lines: []string{"C"}}}

	lines, areas := renderBoxGrid(items, 60, 2)

	if len(areas) != 3 || areas[0].y != 2 || areas[1].y != 2 || areas[2].y != 2+3 || areas[2].x != boxLeadWidth {
		t.Fatalf("areas = %+v", areas)
	}
	if len(lines) != 6 {
		t.Fatalf("got %d lines, want two rows of 3", len(lines))
	}
}
