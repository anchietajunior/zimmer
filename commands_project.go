package main

import (
	"fmt"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/anchietajunior/zimmer/internal/runner"
)

func commandProject(home config.Home, args []string) int {
	if len(args) == 0 {
		return usageError("project add <path> | list | rm <name>")
	}
	switch args[0] {
	case "add":
		return commandProjectAdd(home, args[1:])
	case "list":
		return commandProjectList(home)
	case "rm":
		if len(args) != 2 {
			return usageError("project rm <name>")
		}
		if err := project.Remove(home, args[1]); err != nil {
			return fail(err)
		}
		fmt.Println("forgot project " + args[1] + "; its folder, worktrees and runs stay on disk")
		return exitOK
	default:
		return usageError("project add <path> | list | rm <name>")
	}
}

func commandProjectAdd(home config.Home, args []string) int {
	flags := newFlags("project add")
	name := flags.String("name", "", "project name (default: the folder name)")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 1 {
		return usageError("project add <path> [--name <name>]")
	}
	added, err := project.Add(home, positionals[0], *name)
	if err != nil {
		return fail(err)
	}
	fmt.Printf("added project %s (%s)\n", added.Name, config.AbbreviateHome(added.Path))
	return exitOK
}

func commandProjectList(home config.Home) int {
	projects, err := project.List(home)
	if err != nil {
		return fail(err)
	}
	if len(projects) == 0 {
		fmt.Println("no projects yet; add one with: zimmer project add <path>")
		return exitOK
	}
	for _, item := range projects {
		fmt.Printf("%s  %s\n", item.Name, config.AbbreviateHome(item.Path))
		workspaces, err := item.Workspaces()
		if err != nil {
			fmt.Println("  " + err.Error())
			continue
		}
		for _, workspace := range workspaces {
			fmt.Printf("  %-24s %s\n", workspace.Name, latestRunSummary(home, item.Name, workspace.Name))
		}
	}
	return exitOK
}

func latestRunSummary(home config.Home, projectName string, workspaceName string) string {
	latest, err := runner.Latest(home, projectName, workspaceName)
	if err != nil || latest == nil {
		return "no run"
	}
	return fmt.Sprintf("%s %s (%s)", latest.Info.Workflow, latest.Status(), latest.ID)
}

func commandWorkspace(home config.Home, args []string) int {
	if len(args) == 0 {
		return usageError("workspace new <name> [--base <ref>] | rm <name> [--force]")
	}
	switch args[0] {
	case "new":
		return commandWorkspaceNew(home, args[1:])
	case "rm":
		return commandWorkspaceRemove(home, args[1:])
	default:
		return usageError("workspace new <name> [--base <ref>] | rm <name> [--force]")
	}
}

func commandWorkspaceNew(home config.Home, args []string) int {
	flags := newFlags("workspace new")
	location := flags.String("w", "", "project")
	base := flags.String("base", "", "git ref for the new branch (default: HEAD)")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 1 {
		return usageError("workspace new <name> [--base <ref>] [-w <project>]")
	}
	target, err := resolveProject(home, *location)
	if err != nil {
		return fail(err)
	}
	workspace, report, err := target.NewWorkspace(positionals[0], *base)
	if err != nil {
		return fail(err)
	}
	printWorkspaceCreated(target, workspace, report)
	return exitOK
}

func printWorkspaceCreated(target project.Project, workspace project.Workspace, report []string) {
	fmt.Printf("created workspace %s/%s at %s\n", target.Name, workspace.Name, config.AbbreviateHome(workspace.Path))
	for _, line := range report {
		fmt.Println("  " + line)
	}
}

func commandWorkspaceRemove(home config.Home, args []string) int {
	flags := newFlags("workspace rm")
	location := flags.String("w", "", "project")
	force := flags.Bool("force", false, "remove even with uncommitted changes")
	positionals, err := parseArgs(flags, args)
	if err != nil || len(positionals) != 1 {
		return usageError("workspace rm <name> [--force] [-w <project>]")
	}
	target, err := resolveProject(home, *location)
	if err != nil {
		return fail(err)
	}
	if err := target.RemoveWorkspace(positionals[0], *force); err != nil {
		return fail(err)
	}
	fmt.Printf("removed workspace %s/%s; its branch and runs stay\n", target.Name, positionals[0])
	return exitOK
}
