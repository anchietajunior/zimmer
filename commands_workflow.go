package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/tui"
	"github.com/charmbracelet/x/term"
)

const defaultShowWidth = 100

func commandList(home config.Home, args []string) int {
	flags := newFlags("list")
	location := flags.String("w", "", "project")
	if _, err := parseArgs(flags, args); err != nil {
		return usageError("list [-w <project>]")
	}
	workflows, err := home.ListWorkflows(optionalProjectName(home, *location))
	if err != nil {
		return fail(err)
	}
	if len(workflows) == 0 {
		fmt.Println("no workflows yet; run: zimmer init")
		return exitOK
	}
	for _, workflow := range workflows {
		scope := ""
		if workflow.InProject {
			scope = " (project)"
		}
		fmt.Printf("%s%s  %s\n", workflow.Name, scope, workflow.Description)
		fmt.Printf("  %s\n", strings.Join(workflow.StepTitles(), " → "))
	}
	return exitOK
}

func commandShow(home config.Home, args []string) int {
	workflow, agents, code := loadWorkflowFromArgs(home, "show", args)
	if code != exitOK {
		return code
	}
	width := defaultShowWidth
	if terminalWidth, _, err := term.GetSize(os.Stdout.Fd()); err == nil && terminalWidth > 0 {
		width = terminalWidth
	}
	fmt.Println(workflow.Name + "  " + workflow.Description)
	fmt.Println(tui.RenderWorkflow(workflow, agents, width))
	return printProblems(config.CheckWorkflow(workflow, agents))
}

func commandCheck(home config.Home, args []string) int {
	workflow, agents, code := loadWorkflowFromArgs(home, "check", args)
	if code != exitOK {
		return code
	}
	if code := printProblems(config.CheckWorkflow(workflow, agents)); code != exitOK {
		return code
	}
	fmt.Println("valid: " + config.AbbreviateHome(workflow.Path))
	return exitOK
}

func commandEdit(home config.Home, args []string) int {
	workflow, _, code := loadWorkflowFromArgs(home, "edit", args)
	if code != exitOK {
		return code
	}
	if err := openEditor(workflow.Path); err != nil {
		return fail(err)
	}
	return commandCheck(home, args)
}

func loadWorkflowFromArgs(home config.Home, command string, args []string) (config.Workflow, []config.Agent, int) {
	flags := newFlags(command)
	location := flags.String("w", "", "project")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 1 {
		return config.Workflow{}, nil, usageError(command + " <workflow> [-w <project>]")
	}
	workflow, err := home.FindWorkflow(optionalProjectName(home, *location), positionals[0])
	if err != nil {
		return config.Workflow{}, nil, fail(err)
	}
	agents, err := config.LoadAgents(home.AgentsPath())
	if err != nil {
		return config.Workflow{}, nil, fail(err)
	}
	return workflow, agents, exitOK
}

func printProblems(problems []string) int {
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, problem)
	}
	if len(problems) > 0 {
		return exitRefused
	}
	return exitOK
}

func commandNew(home config.Home, args []string) int {
	flags := newFlags("new")
	location := flags.String("w", "", "project")
	description := flags.String("description", "", "one line that says when to use this workflow")
	inProject := flags.Bool("project", false, "create the workflow in the current project")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 1 {
		return usageError(`new <workflow> --description "..." [--project] [-w <project>]`)
	}
	name := positionals[0]
	dir := home.SharedWorkflowsDir()
	if *inProject {
		target, err := resolveProject(home, *location)
		if err != nil {
			return fail(err)
		}
		dir = home.ProjectWorkflowsDir(target.Name)
	}
	path := filepath.Join(dir, name+".md")
	if err := config.CreateWorkflow(path, *description); err != nil {
		return fail(err)
	}
	fmt.Println("created " + config.AbbreviateHome(path))
	fmt.Printf("add steps with: zimmer step add %s \"<Title>\" --agent <id>\n", name)
	return exitOK
}

func commandStep(home config.Home, args []string) int {
	if len(args) == 0 {
		return usageError(`step add <workflow> "<Title>" --agent <id> | step rm <workflow> <step-id>`)
	}
	switch args[0] {
	case "add":
		return commandStepAdd(home, args[1:])
	case "rm":
		return commandStepRemove(home, args[1:])
	default:
		return usageError(`step add <workflow> "<Title>" --agent <id> | step rm <workflow> <step-id>`)
	}
}

func commandStepAdd(home config.Home, args []string) int {
	flags := newFlags("step add")
	location := flags.String("w", "", "project")
	step := config.Step{}
	flags.StringVar(&step.Agent, "agent", "", "agent id from agents.md")
	flags.StringVar(&step.Model, "model", "", "model passed to the agent")
	flags.StringVar(&step.Effort, "effort", "", "effort passed to the agent")
	flags.StringVar(&step.Description, "description", "", "one line for humans about the step")
	flags.StringVar(&step.Artifact, "artifact", "", "what the step must hand to later steps")
	flags.StringVar(&step.Run, "run", "", "shell command, in place of an agent")
	flags.StringVar(&step.Instructions, "prompt", "", "step instructions (default: open $EDITOR)")
	after := flags.String("after", "", "insert after this step id")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 2 {
		return usageError(`step add <workflow> "<Title>" --agent <id> [--model <m>] [--effort <e>] [--description "..."] [--artifact "..."] [--after <step-id>] [--prompt "..."]`)
	}
	step.Title = positionals[1]
	workflow, err := home.FindWorkflow(optionalProjectName(home, *location), positionals[0])
	if err != nil {
		return fail(err)
	}
	if step.Instructions == "" && step.Run == "" && stdoutIsTerminal() {
		step.Instructions, err = instructionsFromEditor(step.Title)
		if err != nil {
			return fail(err)
		}
	}
	if err := config.AddStep(workflow.Path, step, *after); err != nil {
		return fail(err)
	}
	fmt.Printf("added step %q (id %s) to %s\n", step.Title, config.Slug(step.Title), workflow.Name)
	return reportCheck(home, workflow.Path)
}

func commandStepRemove(home config.Home, args []string) int {
	flags := newFlags("step rm")
	location := flags.String("w", "", "project")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 2 {
		return usageError("step rm <workflow> <step-id> [-w <project>]")
	}
	workflow, err := home.FindWorkflow(optionalProjectName(home, *location), positionals[0])
	if err != nil {
		return fail(err)
	}
	if err := config.RemoveStep(workflow.Path, positionals[1]); err != nil {
		return fail(err)
	}
	fmt.Printf("removed step %s from %s\n", positionals[1], workflow.Name)
	return reportCheck(home, workflow.Path)
}

func reportCheck(home config.Home, path string) int {
	workflow, err := config.LoadWorkflow(path)
	if err != nil {
		return fail(err)
	}
	agents, err := config.LoadAgents(home.AgentsPath())
	if err != nil {
		return fail(err)
	}
	problems := config.CheckWorkflow(workflow, agents)
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, "warning: "+problem)
	}
	return exitOK
}

func instructionsFromEditor(title string) (string, error) {
	file, err := os.CreateTemp("", "zimmer-step-*.md")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	if err := file.Close(); err != nil {
		return "", err
	}
	fmt.Printf("write the instructions for %q in your editor; use {{task}} or {{<step-id>}} for inputs\n", title)
	if err := openEditor(file.Name()); err != nil {
		return "", err
	}
	content, err := os.ReadFile(file.Name())
	return strings.TrimSpace(string(content)), err
}
