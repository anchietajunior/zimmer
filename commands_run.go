package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/launch"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/anchietajunior/zimmer/internal/runner"
	"github.com/anchietajunior/zimmer/internal/tui"
)

type runFlags struct {
	location string
	taskFile string
	plain    bool
}

func (options *runFlags) addTo(flags *flag.FlagSet) {
	flags.StringVar(&options.location, "w", "", "project[/workspace]")
	flags.StringVar(&options.taskFile, "task-file", "", "read the task from this file")
	flags.BoolVar(&options.plain, "plain", false, "run in the foreground and print one line per state change")
}

func (options runFlags) task(positionals []string) (string, error) {
	if options.taskFile != "" {
		content, err := os.ReadFile(options.taskFile)
		return string(content), err
	}
	return strings.Join(positionals, " "), nil
}

func commandStart(home config.Home, args []string) int {
	options := runFlags{}
	flags := newFlags("start")
	options.addTo(flags)
	name := flags.String("name", "", "workspace name (default: from the task)")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) == 0 {
		return usageError(`start <workflow> "<task>" [--task-file <file>] [--name <workspace>] [--plain] [-w <project>]`)
	}
	task, err := options.task(positionals[1:])
	if err != nil {
		return fail(err)
	}
	target, err := resolveProject(home, options.location)
	if err != nil {
		return fail(err)
	}
	workflow, err := launch.LoadValidWorkflow(home, target.Name, positionals[0])
	if err != nil {
		return fail(err)
	}
	if strings.TrimSpace(task) == "" {
		return fail(launch.RefusedError{Problems: []string{"the task is empty"}})
	}
	workspace, report, err := launch.CreateWorkspaceForTask(target, task, *name)
	if err != nil {
		return fail(err)
	}
	printWorkspaceCreated(target, workspace, report)
	runDir, err := launch.CreateRun(home, target, workspace, workflow, task)
	if err != nil {
		return fail(err)
	}
	return executeRun(home, runDir, target, workspace, options.plain)
}

func commandRun(home config.Home, args []string) int {
	options := runFlags{}
	flags := newFlags("run")
	options.addTo(flags)
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) == 0 {
		return usageError(`run <workflow> "<task>" [--task-file <file>] [--plain] [-w <project>[/<workspace>]]`)
	}
	task, err := options.task(positionals[1:])
	if err != nil {
		return fail(err)
	}
	target, workspace, err := resolveWorkspace(home, options.location)
	if err != nil {
		return fail(err)
	}
	workflow, err := launch.LoadValidWorkflow(home, target.Name, positionals[0])
	if err != nil {
		return fail(err)
	}
	runDir, err := launch.CreateRun(home, target, workspace, workflow, task)
	if err != nil {
		return fail(err)
	}
	return executeRun(home, runDir, target, workspace, options.plain)
}

func commandResume(home config.Home, args []string) int {
	options := runFlags{}
	flags := newFlags("resume")
	options.addTo(flags)
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 1 {
		return usageError("resume <run-id> [--plain] [-w <project>[/<workspace>]]")
	}
	target, workspace, err := resolveWorkspace(home, options.location)
	if err != nil {
		return fail(err)
	}
	run, err := runner.Find(home, target.Name, workspace.Name, positionals[0])
	if err != nil {
		return fail(err)
	}
	if err := launch.CheckResumable(home, target, workspace, run); err != nil {
		return fail(err)
	}
	return executeRun(home, run.Dir, target, workspace, options.plain)
}

func executeRun(home config.Home, runDir string, target project.Project, workspace project.Workspace, plain bool) int {
	if plain || !stdoutIsTerminal() {
		fmt.Println("run " + runDir)
		return executeInForeground(home, runDir, os.Stdout)
	}
	if err := runner.SpawnDetached(runDir); err != nil {
		return fail(err)
	}
	return openTUI(home, tui.Focus{Project: target.Name, Workspace: workspace.Name})
}

func commandRuns(home config.Home, args []string) int {
	flags := newFlags("runs")
	location := flags.String("w", "", "project[/workspace]")
	if _, err := parseArgs(flags, args); err != nil {
		return usageError("runs [-w <project>[/<workspace>]]")
	}
	target, workspace, err := resolveWorkspace(home, *location)
	if err != nil {
		return fail(err)
	}
	runs, err := runner.List(home, target.Name, workspace.Name)
	if err != nil {
		return fail(err)
	}
	if len(runs) == 0 {
		fmt.Printf("no runs in %s/%s\n", target.Name, workspace.Name)
		return exitOK
	}
	for _, run := range runs {
		fmt.Printf("%-36s %-8s %s\n", run.ID, run.Status(), currentStepTitle(run))
	}
	return exitOK
}

func currentStepTitle(run runner.Run) string {
	current := run.CurrentStepIndex()
	if current < 0 {
		return ""
	}
	return run.Steps[current].Step.Title
}

func commandStop(home config.Home, args []string) int {
	flags := newFlags("stop")
	location := flags.String("w", "", "project[/workspace]")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 1 {
		return usageError("stop <run-id> [-w <project>[/<workspace>]]")
	}
	target, workspace, err := resolveWorkspace(home, *location)
	if err != nil {
		return fail(err)
	}
	run, err := runner.Find(home, target.Name, workspace.Name, positionals[0])
	if err != nil {
		return fail(err)
	}
	if err := runner.Stop(run); err != nil {
		return fail(err)
	}
	fmt.Println("stopping " + run.ID)
	return exitOK
}
