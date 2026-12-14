package runner

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anchietajunior/zimmer/internal/config"
)

const fakeAgentScript = `#!/bin/sh
echo "working in $(pwd)" >&2
echo "call" >> "$ZIMMER_RUN_DIR/calls.txt"
if [ "$1" = "--to-file" ]; then
  echo "artifact from file" > "$2"
  echo "stdout that is not the artifact"
  exit 0
fi
printf 'answer to: %s\n' "$(printf '%s' "$1" | head -n 1)"
`

type fixture struct {
	home    config.Home
	workDir string
	target  Target
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	home := config.Home{Dir: t.TempDir()}
	agentPath := filepath.Join(t.TempDir(), "fake-agent")
	writeTestFile(t, agentPath, fakeAgentScript, 0o755)
	agents := "## fake\n```yaml\ncommand: " + agentPath + "\nargs: [\"{{prompt}}\"]\n```\n\n" +
		"## fake-file\n```yaml\ncommand: " + agentPath + "\nargs: [--to-file, \"{{artifact_file}}\", \"{{prompt}}\"]\n```\n"
	writeTestFile(t, home.AgentsPath(), agents, 0o644)
	workDir := t.TempDir()
	return fixture{home: home, workDir: workDir, target: Target{Project: "shop", Workspace: "main", Dir: workDir}}
}

func (fixture fixture) createRun(t *testing.T, workflowText string) string {
	t.Helper()
	path := filepath.Join(fixture.home.SharedWorkflowsDir(), "flow.md")
	writeTestFile(t, path, workflowText, 0o644)
	workflow, err := config.LoadWorkflow(path)
	if err != nil {
		t.Fatal(err)
	}
	runDir, err := Create(fixture.home, fixture.target, workflow, "Add a login page", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return runDir
}

func TestExecutePassesArtifactsBetweenSteps(t *testing.T) {
	fixture := newFixture(t)
	runDir := fixture.createRun(t, "---\ndescription: test\n---\n"+
		"## Plan\n```yaml\nagent: fake\nartifact: The plan.\n```\nPlan this: {{task}}\n\n"+
		"## Code\n```yaml\nagent: fake\n```\nImplement: {{plan}}\n\n"+
		"## Notes\n```yaml\nagent: fake-file\n```\nAnything\n\n"+
		"## Tests\n```yaml\nrun: echo tests passed\n```\n")

	if err := Execute(context.Background(), fixture.home, runDir, io.Discard); err != nil {
		t.Fatal(err)
	}

	run, err := Load(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status() != StatusDone {
		t.Fatalf("run status = %s", run.Status())
	}
	wantArtifacts := []string{
		"answer to: Plan this: Add a login page",
		"answer to: Implement: answer to: Plan this: Add a login page",
		"artifact from file",
		"tests passed",
	}
	for index, want := range wantArtifacts {
		state := run.Steps[index]
		if state.Record.Status != StatusDone || state.Record.Artifact != want {
			t.Errorf("step %s: status %s, artifact %q, want %q", state.Step.ID, state.Record.Status, state.Record.Artifact, want)
		}
	}
	planPrompt := readTestFile(t, run.Steps[0].Files.Prompt)
	if !strings.Contains(planPrompt, "It must contain: The plan.") {
		t.Errorf("plan prompt has no artifact request:\n%s", planPrompt)
	}
	codeLog := readTestFile(t, run.Steps[1].Files.Log)
	if !strings.Contains(codeLog, "working in") || !strings.Contains(codeLog, "answer to:") {
		t.Errorf("log should hold stderr and stdout:\n%s", codeLog)
	}
}

func TestResumeSkipsDoneStepsAfterAFailure(t *testing.T) {
	fixture := newFixture(t)
	runDir := fixture.createRun(t, "## Plan\n```yaml\nagent: fake\n```\n{{task}}\n\n## Tests\n```yaml\nrun: exit 3\n```\n")

	err := Execute(context.Background(), fixture.home, runDir, io.Discard)

	if !errors.Is(err, ErrStepFailed) {
		t.Fatalf("err = %v, want ErrStepFailed", err)
	}
	run, _ := Load(runDir)
	if run.Status() != StatusFailed || *run.Steps[1].Record.ExitCode != 3 || !run.CanResume() {
		t.Fatalf("after failure: run %s, tests %+v", run.Status(), run.Steps[1].Record)
	}

	fixedWorkflow := strings.Replace(readTestFile(t, filepath.Join(runDir, workflowFileName)), "exit 3", "echo fixed", 1)
	writeTestFile(t, filepath.Join(runDir, workflowFileName), fixedWorkflow, 0o644)
	if err := Execute(context.Background(), fixture.home, runDir, io.Discard); err != nil {
		t.Fatal(err)
	}

	run, _ = Load(runDir)
	if run.Status() != StatusDone || run.Steps[1].Record.Artifact != "fixed" {
		t.Fatalf("after resume: run %s, tests %+v", run.Status(), run.Steps[1].Record)
	}
	if calls := strings.Count(readTestFile(t, filepath.Join(runDir, "calls.txt")), "call"); calls != 1 {
		t.Fatalf("plan ran %d times, want 1", calls)
	}
}

func TestCancelStopsTheRunningStep(t *testing.T) {
	fixture := newFixture(t)
	runDir := fixture.createRun(t, "## Wait\n```yaml\nrun: sleep 30\n```\n")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)

	started := time.Now()
	err := Execute(ctx, fixture.home, runDir, io.Discard)

	if !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("stop took %s", elapsed)
	}
	run, _ := Load(runDir)
	if run.Status() != StatusStopped || run.Steps[0].Record.Status != StatusStopped {
		t.Fatalf("run %s, step %s", run.Status(), run.Steps[0].Record.Status)
	}
}

func TestTimeoutFailsTheStep(t *testing.T) {
	fixture := newFixture(t)
	runDir := fixture.createRun(t, "## Wait\n```yaml\nrun: sleep 30\ntimeout: 200ms\n```\n")

	err := Execute(context.Background(), fixture.home, runDir, io.Discard)

	if !errors.Is(err, ErrStepFailed) {
		t.Fatalf("err = %v, want ErrStepFailed", err)
	}
	run, _ := Load(runDir)
	if !strings.Contains(readTestFile(t, run.Steps[0].Files.Log), "timed out after 200ms") {
		t.Fatal("log does not mention the timeout")
	}
}

func TestRunWithDeadRunnerIsStale(t *testing.T) {
	fixture := newFixture(t)
	runDir := fixture.createRun(t, "## Plan\n```yaml\nagent: fake\n```\nx\n")
	run, _ := Load(runDir)
	info := run.Info
	info.Status = StatusRunning
	info.PID = 999999
	if err := writeRunInfo(runDir, info, run.Task); err != nil {
		t.Fatal(err)
	}

	run, _ = Load(runDir)

	if run.Status() != StatusStale || !run.CanResume() {
		t.Fatalf("status = %s", run.Status())
	}
	if active, _ := Active(fixture.home, "shop", "main"); active != nil {
		t.Fatalf("a stale run must not block the workspace")
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{
		48 * time.Second:                        "0m48s",
		2*time.Minute + 14*time.Second:          "2m14s",
		time.Hour + 5*time.Minute + time.Second: "1h05m",
	}
	for duration, want := range cases {
		if got := FormatDuration(duration); got != want {
			t.Errorf("FormatDuration(%s) = %s, want %s", duration, got, want)
		}
	}
}

func writeTestFile(t *testing.T, path string, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestBuildCommandPassesStepEffortOrAgentDefault(t *testing.T) {
	agent := config.Agent{Command: "claude", Args: []string{"--effort", "{{effort}}", "{{prompt}}"}, Effort: "high"}
	cases := map[string]string{"": "high", "max": "max"}
	for stepEffort, want := range cases {
		execution := stepExecution{step: config.Step{Agent: "claude", Effort: stepEffort}, agent: agent}

		command := buildCommand(context.Background(), execution, "the prompt", "")

		if got := strings.Join(command.Args[1:], " "); got != "--effort "+want+" the prompt" {
			t.Errorf("step effort %q: args = %q", stepEffort, got)
		}
	}
}
