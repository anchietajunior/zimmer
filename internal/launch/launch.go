package launch

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/anchietajunior/zimmer/internal/runner"
)

const workspaceNameMaxLength = 30

type RefusedError struct {
	Problems []string
}

func (refused RefusedError) Error() string {
	return strings.Join(refused.Problems, "\n")
}

func refuse(format string, args ...any) error {
	return RefusedError{Problems: []string{fmt.Sprintf(format, args...)}}
}

func LoadValidWorkflow(home config.Home, projectName string, workflowName string) (config.Workflow, error) {
	workflow, err := home.FindWorkflow(projectName, workflowName)
	if errors.Is(err, config.ErrWorkflowNotFound) {
		return config.Workflow{}, refuse("no workflow named %q (see: zimmer list)", workflowName)
	}
	if err != nil {
		return config.Workflow{}, err
	}
	agents, err := config.LoadAgents(home.AgentsPath())
	if err != nil {
		return config.Workflow{}, err
	}
	if problems := config.CheckWorkflow(workflow, agents); len(problems) > 0 {
		return config.Workflow{}, RefusedError{Problems: problems}
	}
	return workflow, nil
}

func CreateWorkspaceForTask(target project.Project, task string, name string) (project.Workspace, []string, error) {
	if name == "" {
		name = target.UniqueWorkspaceName(config.ShortSlug(task, workspaceNameMaxLength))
	}
	if name == "" {
		return project.Workspace{}, nil, refuse("cannot name a workspace from this task; choose one with --name")
	}
	return target.NewWorkspace(name, "")
}

func CreateRun(home config.Home, target project.Project, workspace project.Workspace, workflow config.Workflow, task string) (string, error) {
	if strings.TrimSpace(task) == "" {
		return "", refuse("the task is empty")
	}
	if err := ensureWorkspaceIsFree(home, target, workspace); err != nil {
		return "", err
	}
	runTarget := runner.Target{Project: target.Name, Workspace: workspace.Name, Dir: workspace.Path}
	return runner.Create(home, runTarget, workflow, task, time.Now())
}

func CheckResumable(home config.Home, target project.Project, workspace project.Workspace, run runner.Run) error {
	if !run.CanResume() {
		return refuse("run %s is %s; only failed, stopped or stale runs can resume", run.ID, run.Status())
	}
	return ensureWorkspaceIsFree(home, target, workspace)
}

func ensureWorkspaceIsFree(home config.Home, target project.Project, workspace project.Workspace) error {
	active, err := runner.Active(home, target.Name, workspace.Name)
	if err != nil {
		return err
	}
	if active != nil {
		return refuse("workspace %s/%s already has an active run: %s", target.Name, workspace.Name, active.ID)
	}
	return nil
}
