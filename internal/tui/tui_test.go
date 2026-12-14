package tui

import (
	"os"
	"path/filepath"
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

func press(model Model, keys ...tea.KeyMsg) Model {
	for _, key := range keys {
		updated, _ := model.Update(key)
		model = updated.(Model)
	}
	return model
}

func typed(text string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}
}

func builderTestModel(t *testing.T) (Model, string) {
	t.Helper()
	model := testModel()
	model.home = config.Home{Dir: t.TempDir()}
	model.state.agents = []config.Agent{{ID: "claude", Command: "claude", Args: []string{"{{prompt}}"}}}
	path := filepath.Join(model.home.SharedWorkflowsDir(), "flow.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\ndescription: Test flow.\n---\n\n## Plan\n```yaml\nagent: claude\n```\n{{task}}\n\n## Code\n```yaml\nagent: claude\n```\n{{task}}\n\n## Review\n```yaml\nagent: claude\n```\n{{task}}\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return press(model, typed("e"), tea.KeyMsg{Type: tea.KeyEnter}), path
}

func stepOrder(t *testing.T, path string) string {
	t.Helper()
	workflow, err := config.LoadWorkflow(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(workflow.StepTitles(), ",")
}

func TestBuilderChangesTheNextStepOfAStep(t *testing.T) {
	model, path := builderTestModel(t)
	if model.level != levelBuilder || len(model.builder.workflow.Steps) != 3 {
		t.Fatalf("e then enter should open the builder on flow, level %d", model.level)
	}

	model = press(model, tea.KeyMsg{Type: tea.KeyRight}, tea.KeyMsg{Type: tea.KeyEnter})
	if model.overlay != overlayForm || model.form.stepID != "code" {
		t.Fatalf("enter should edit the selected step, got overlay %d step %q", model.overlay, model.form.stepID)
	}
	if model.form.value(fieldKeyNext) != "review" {
		t.Fatalf("the next step of Code should start as Review, got %q", model.form.value(fieldKeyNext))
	}
	model.form.focus(len(model.form.fields) - 1)
	model = press(model, tea.KeyMsg{Type: tea.KeyLeft}, tea.KeyMsg{Type: tea.KeyCtrlS})

	if model.overlay != overlayNone {
		t.Fatalf("ctrl+s should save and close the form, notice %q", model.notice)
	}
	if got := stepOrder(t, path); got != "Code,Plan,Review" {
		t.Fatalf("after choosing Plan as the next step of Code: %s", got)
	}
	if step, _ := model.selectedBuilderStep(); step.ID != "code" {
		t.Fatalf("the saved step should stay selected, got %q", step.ID)
	}
}

func TestBuilderAddsAndDeletesSteps(t *testing.T) {
	model, path := builderTestModel(t)

	model = press(model, typed("a"), typed("QA"), tea.KeyMsg{Type: tea.KeyCtrlS})
	if got := stepOrder(t, path); got != "Plan,QA,Code,Review" {
		t.Fatalf("a new step goes after the selected one: %s", got)
	}
	workflow, _ := config.LoadWorkflow(path)
	if workflow.Steps[1].Agent != "claude" {
		t.Fatalf("a new step should use the first agent, got %+v", workflow.Steps[1])
	}

	model = press(model, typed("x"))
	if got := stepOrder(t, path); got != "Plan,QA,Code,Review" {
		t.Fatalf("one x should only ask for confirmation: %s", got)
	}
	press(model, typed("x"))
	if got := stepOrder(t, path); got != "Plan,Code,Review" {
		t.Fatalf("x twice should delete the selected step: %s", got)
	}
}
