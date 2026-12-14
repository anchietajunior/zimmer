package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/anchietajunior/zimmer/internal/config"
)

var (
	ErrStepFailed      = errors.New("a step failed")
	ErrStopped         = errors.New("the run was stopped")
	ErrInvalidWorkflow = errors.New("the workflow is invalid")
)

const (
	defaultArtifact = "a self-contained summary of what you did and found"
	stopGracePeriod = 10 * time.Second
)

type stepExecution struct {
	runDir    string
	workDir   string
	index     int
	step      config.Step
	agent     config.Agent
	artifacts map[string]string
	progress  io.Writer
}

func Execute(ctx context.Context, home config.Home, runDir string, progress io.Writer) error {
	run, err := Load(runDir)
	if err != nil {
		return err
	}
	info := run.Info
	info.Status = StatusRunning
	info.PID = os.Getpid()
	info.Finished = time.Time{}
	if err := writeRunInfo(runDir, info, run.Task); err != nil {
		return err
	}
	finish := func(status Status, result error) error {
		info.Status = status
		info.Finished = time.Now()
		if err := writeRunInfo(runDir, info, run.Task); err != nil {
			return err
		}
		return result
	}

	agents, err := config.LoadAgents(home.AgentsPath())
	if err != nil {
		fmt.Fprintln(progress, err)
		return finish(StatusFailed, ErrInvalidWorkflow)
	}
	artifacts := map[string]string{config.PlaceholderTask: run.Task}

	for index := 0; ; index++ {
		workflow, err := loadRunWorkflow(runDir, info.Workflow)
		if err != nil {
			fmt.Fprintln(progress, err)
			return finish(StatusFailed, ErrInvalidWorkflow)
		}
		if problems := config.CheckWorkflow(workflow, agents); len(problems) > 0 {
			for _, problem := range problems {
				fmt.Fprintln(progress, "invalid workflow: "+problem)
			}
			return finish(StatusFailed, ErrInvalidWorkflow)
		}
		if index >= len(workflow.Steps) {
			return finish(StatusDone, nil)
		}

		step := workflow.Steps[index]
		files := stepFiles(runDir, index, step.ID)
		if record, found := readStepRecord(files.Record); found && record.Status == StatusDone {
			artifacts[step.ID] = record.Artifact
			continue
		}

		agent, _ := config.FindAgent(agents, step.Agent)
		record := executeStep(ctx, stepExecution{
			runDir:    runDir,
			workDir:   info.Dir,
			index:     index,
			step:      step,
			agent:     agent,
			artifacts: artifacts,
			progress:  progress,
		})
		artifacts[step.ID] = record.Artifact
		switch record.Status {
		case StatusStopped:
			return finish(StatusStopped, ErrStopped)
		case StatusFailed:
			return finish(StatusFailed, ErrStepFailed)
		}
	}
}

func executeStep(ctx context.Context, execution stepExecution) StepRecord {
	step := execution.step
	files := stepFiles(execution.runDir, execution.index, step.ID)
	prompt := buildPrompt(step, execution.artifacts)

	record := StepRecord{Step: step.ID, Title: step.Title, Status: StatusRunning, Started: time.Now()}
	if !step.IsShell() {
		record.Agent = step.Agent
		record.Model = resolvedModel(step, execution.agent)
	}
	if err := writeFileAtomically(files.Prompt, []byte(prompt+"\n")); err != nil {
		return failedRecord(record, err, execution.progress)
	}
	if err := writeFrontmatterFile(files.Record, record, ""); err != nil {
		return failedRecord(record, err, execution.progress)
	}
	reportProgress(execution.progress, step.ID, "running")

	outcome := runStepProcess(ctx, execution, prompt, files)

	record.Status = outcome.status
	record.Finished = time.Now()
	record.ExitCode = &outcome.exitCode
	record.Artifact = outcome.artifact
	if err := writeFrontmatterFile(files.Record, record, record.Artifact); err != nil {
		return failedRecord(record, err, execution.progress)
	}
	reportProgress(execution.progress, step.ID, describeOutcome(record))
	return record
}

type processOutcome struct {
	status   Status
	exitCode int
	artifact string
}

func runStepProcess(ctx context.Context, execution stepExecution, prompt string, files StepFiles) processOutcome {
	stepContext, cancel := context.WithCancel(ctx)
	if execution.step.Timeout > 0 {
		stepContext, cancel = context.WithTimeout(ctx, execution.step.Timeout)
	}
	defer cancel()

	logFile, err := os.Create(files.Log)
	if err != nil {
		return processOutcome{status: StatusFailed, exitCode: -1}
	}
	defer logFile.Close()
	_ = os.Remove(files.ArtifactFile)

	var stdout bytes.Buffer
	command := buildCommand(stepContext, execution, prompt, files.ArtifactFile)
	command.Dir = execution.workDir
	command.Env = append(os.Environ(), "ZIMMER_RUN_DIR="+execution.runDir)
	command.Stdout = io.MultiWriter(logFile, &stdout)
	command.Stderr = logFile
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGTERM) }
	command.WaitDelay = stopGracePeriod

	runError := command.Run()
	cancelled := stepContext.Err() != nil
	if cancelled && command.Process != nil {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}

	outcome := processOutcome{exitCode: exitCodeOf(runError)}
	switch {
	case ctx.Err() != nil:
		outcome.status = StatusStopped
	case errors.Is(stepContext.Err(), context.DeadlineExceeded):
		outcome.status = StatusFailed
		fmt.Fprintf(logFile, "\nzimmer: step timed out after %s\n", execution.step.Timeout)
	case runError != nil:
		outcome.status = StatusFailed
		fmt.Fprintf(logFile, "\nzimmer: %v\n", runError)
	default:
		outcome.status = StatusDone
	}
	outcome.artifact = readArtifact(execution, files.ArtifactFile, stdout.String())
	return outcome
}

func buildCommand(ctx context.Context, execution stepExecution, prompt string, artifactFile string) *exec.Cmd {
	if execution.step.IsShell() {
		return exec.CommandContext(ctx, "sh", "-c", execution.step.Run)
	}
	values := map[string]string{
		config.PlaceholderPrompt:       prompt,
		config.PlaceholderModel:        resolvedModel(execution.step, execution.agent),
		config.PlaceholderEffort:       resolvedEffort(execution.step, execution.agent),
		config.PlaceholderArtifactFile: artifactFile,
	}
	args := make([]string, len(execution.agent.Args))
	for index, arg := range execution.agent.Args {
		args[index] = config.FillPlaceholders(arg, values)
	}
	return exec.CommandContext(ctx, config.ExpandTilde(execution.agent.Command), args...)
}

func readArtifact(execution stepExecution, artifactFile string, stdout string) string {
	if !execution.step.IsShell() && execution.agent.Uses(config.PlaceholderArtifactFile) {
		content, err := os.ReadFile(artifactFile)
		if err == nil {
			_ = os.Remove(artifactFile)
			return strings.TrimSpace(string(content))
		}
	}
	return strings.TrimSpace(stdout)
}

func buildPrompt(step config.Step, artifacts map[string]string) string {
	if step.IsShell() {
		return step.Run
	}
	artifact := strings.TrimSpace(step.Artifact)
	if artifact == "" {
		artifact = defaultArtifact
	}
	artifactRequest := "Your final answer is the artifact of this step. Later steps receive it as their input. It must contain: " + strings.TrimSuffix(artifact, ".") + "."

	instructions := strings.TrimSpace(config.FillPlaceholders(step.Instructions, artifacts))
	if instructions == "" {
		return artifactRequest
	}
	return instructions + "\n\n---\n\n" + artifactRequest
}

func resolvedModel(step config.Step, agent config.Agent) string {
	if step.Model != "" {
		return step.Model
	}
	return agent.Model
}

func resolvedEffort(step config.Step, agent config.Agent) string {
	if step.Effort != "" {
		return step.Effort
	}
	return agent.Effort
}

func exitCodeOf(runError error) int {
	if runError == nil {
		return 0
	}
	var exitError *exec.ExitError
	if errors.As(runError, &exitError) {
		return exitError.ExitCode()
	}
	return -1
}

func failedRecord(record StepRecord, err error, progress io.Writer) StepRecord {
	fmt.Fprintf(progress, "zimmer: step %s: %v\n", record.Step, err)
	record.Status = StatusFailed
	record.Finished = time.Now()
	return record
}

func describeOutcome(record StepRecord) string {
	duration := FormatDuration(record.Finished.Sub(record.Started))
	switch record.Status {
	case StatusDone:
		return "done " + duration
	case StatusFailed:
		return fmt.Sprintf("failed (exit %d) %s", *record.ExitCode, duration)
	default:
		return string(record.Status) + " " + duration
	}
}

func reportProgress(progress io.Writer, stepID string, text string) {
	fmt.Fprintf(progress, "%s %s %s\n", time.Now().Format("15:04:05"), stepID, text)
}

func FormatDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	totalSeconds := int(duration.Round(time.Second).Seconds())
	hours := totalSeconds / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60
	if hours > 0 {
		return fmt.Sprintf("%dh%02dm", hours, minutes)
	}
	return fmt.Sprintf("%dm%02ds", minutes, seconds)
}
