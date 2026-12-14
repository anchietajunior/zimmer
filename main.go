package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/launch"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/anchietajunior/zimmer/internal/runner"
	"github.com/anchietajunior/zimmer/internal/tui"
)

const (
	exitOK      = 0
	exitFailed  = 1
	exitRefused = 2
)

//go:embed templates
var templates embed.FS

// The Homebrew formula sets it: -ldflags "-X main.version=<version>".
var version = ""

const usage = `zimmer: conduct the AI agents on your machine from the terminal.

Usage:
  zimmer                                   open the TUI
  zimmer version                           print the zimmer version
  zimmer init                              create ~/.zimmer with example agents and workflows
  zimmer project add <path> [--name <n>]   give zimmer access to a git repository
  zimmer project list | rm <name>
  zimmer workspace new <name> [--base <ref>]
  zimmer workspace rm <name> [--force]
  zimmer start <workflow> "<task>" [--name <workspace>]
  zimmer run <workflow> "<task>"
  zimmer runs | resume <run-id> | stop <run-id>
  zimmer list | show <workflow> | check <workflow> | edit <workflow>
  zimmer new <workflow> --description "..." [--project]
  zimmer step add <workflow> "<Title>" --agent <id> [--model <m>] [--effort <e>] [--description "..."]
                  [--artifact "..."] [--after <id>] [--prompt "..."]
  zimmer step add <workflow> "<Title>" --run "<command>" [--after <id>]
  zimmer step rm <workflow> <step-id>

Flags for start, run and resume: --task-file <file>, --plain.
Commands that need a project or workspace take -w <project>[/<workspace>];
without it, zimmer uses the workspace that contains the current directory.
See README.md for the file formats.
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	home, err := config.DefaultHome()
	if err != nil {
		return fail(err)
	}
	if len(args) == 0 {
		return openTUI(home, tui.Focus{})
	}
	command, rest := args[0], args[1:]
	switch command {
	case "init":
		return commandInit(home)
	case "project":
		return commandProject(home, rest)
	case "workspace":
		return commandWorkspace(home, rest)
	case "start":
		return commandStart(home, rest)
	case "run":
		return commandRun(home, rest)
	case "runs":
		return commandRuns(home, rest)
	case "resume":
		return commandResume(home, rest)
	case "stop":
		return commandStop(home, rest)
	case "list":
		return commandList(home, rest)
	case "show":
		return commandShow(home, rest)
	case "check":
		return commandCheck(home, rest)
	case "new":
		return commandNew(home, rest)
	case "step":
		return commandStep(home, rest)
	case "edit":
		return commandEdit(home, rest)
	case "runner":
		return commandRunner(home, rest)
	case "version", "--version":
		fmt.Println("zimmer " + versionText())
		return exitOK
	case "help", "-h", "--help":
		fmt.Print(usage)
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "zimmer: unknown command %q\n\n%s", command, usage)
		return exitRefused
	}
}

func commandInit(home config.Home) int {
	files := []struct{ destination, template string }{
		{home.AgentsPath(), "templates/agents.md"},
		{filepath.Join(home.SharedWorkflowsDir(), "simple.md"), "templates/simple.md"},
		{filepath.Join(home.SharedWorkflowsDir(), "complex.md"), "templates/complex.md"},
		{filepath.Join(home.Dir, ".gitignore"), "templates/gitignore"},
	}
	if err := os.MkdirAll(home.ProjectsDir(), 0o755); err != nil {
		return fail(err)
	}
	for _, file := range files {
		if _, err := os.Stat(file.destination); err == nil {
			fmt.Println("kept    " + config.AbbreviateHome(file.destination))
			continue
		}
		content, err := templates.ReadFile(file.template)
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(file.destination), 0o755); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(file.destination, content, 0o644); err != nil {
			return fail(err)
		}
		fmt.Println("created " + config.AbbreviateHome(file.destination))
	}
	fmt.Println("\nNext: zimmer project add <path-to-a-git-repository>")
	return exitOK
}

func versionText() string {
	if version != "" {
		return version
	}
	info, found := debug.ReadBuildInfo()
	if !found {
		return "(devel)"
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}

func commandRunner(home config.Home, args []string) int {
	if len(args) != 1 {
		return usageError("runner <run-dir>")
	}
	return executeInForeground(home, args[0], os.Stdout)
}

func openTUI(home config.Home, focus tui.Focus) int {
	if err := tui.Run(home, focus); err != nil {
		return fail(err)
	}
	return exitOK
}

func executeInForeground(home config.Home, runDir string, progress io.Writer) int {
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()
	err := runner.Execute(ctx, home, runDir, progress)
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, runner.ErrInvalidWorkflow):
		return exitRefused
	case errors.Is(err, runner.ErrStepFailed), errors.Is(err, runner.ErrStopped):
		return exitFailed
	default:
		return fail(err)
	}
}

func parseArgs(flags *flag.FlagSet, args []string) ([]string, error) {
	var positionals []string
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		args = flags.Args()
		if len(args) == 0 {
			return positionals, nil
		}
		positionals = append(positionals, args[0])
		args = args[1:]
	}
}

func newFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet("zimmer "+name, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	return flags
}

func resolveWorkspace(home config.Home, location string) (project.Project, project.Workspace, error) {
	if location == "" {
		currentDir, err := os.Getwd()
		if err != nil {
			return project.Project{}, project.Workspace{}, err
		}
		return project.FindByDir(home, currentDir)
	}
	projectName, workspaceName, _ := strings.Cut(location, "/")
	if workspaceName == "" {
		workspaceName = project.MainWorkspace
	}
	target, err := project.Load(home, projectName)
	if err != nil {
		return project.Project{}, project.Workspace{}, err
	}
	workspace, err := target.Workspace(workspaceName)
	return target, workspace, err
}

func resolveProject(home config.Home, location string) (project.Project, error) {
	if location != "" {
		projectName, _, _ := strings.Cut(location, "/")
		return project.Load(home, projectName)
	}
	target, _, err := resolveWorkspace(home, "")
	return target, err
}

func optionalProjectName(home config.Home, location string) string {
	target, err := resolveProject(home, location)
	if err != nil {
		return ""
	}
	return target.Name
}

func openEditor(path string) error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	command := exec.Command("sh", "-c", editor+` "$1"`, "sh", path)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	return command.Run()
}

func stdoutIsTerminal() bool {
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func fail(err error) int {
	var refused launch.RefusedError
	if errors.As(err, &refused) {
		for _, problem := range refused.Problems {
			fmt.Fprintln(os.Stderr, "zimmer: "+problem)
		}
		return exitRefused
	}
	fmt.Fprintln(os.Stderr, "zimmer: "+err.Error())
	return exitFailed
}

func usageError(correctUsage string) int {
	fmt.Fprintln(os.Stderr, "usage: zimmer "+correctUsage)
	return exitRefused
}
