package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
)

const MainWorkspace = "main"

type Workspace struct {
	Name   string
	Path   string
	Branch string
}

func (workspace Workspace) IsMain() bool {
	return workspace.Name == MainWorkspace
}

func (project Project) Workspaces() ([]Workspace, error) {
	output, err := runGit(project.Path, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var workspaces []Workspace
	for _, entry := range strings.Split(output, "\n\n") {
		workspace, usable := parseWorktreeEntry(entry)
		if !usable {
			continue
		}
		if len(workspaces) == 0 {
			workspace.Name = MainWorkspace
		}
		workspaces = append(workspaces, workspace)
	}
	return workspaces, nil
}

func parseWorktreeEntry(entry string) (Workspace, bool) {
	workspace := Workspace{}
	for _, line := range strings.Split(entry, "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			workspace.Path = value
			workspace.Name = filepath.Base(value)
		case "branch":
			workspace.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "bare", "prunable":
			return Workspace{}, false
		}
	}
	return workspace, workspace.Path != ""
}

func (project Project) Workspace(name string) (Workspace, error) {
	workspaces, err := project.Workspaces()
	if err != nil {
		return Workspace{}, err
	}
	for _, workspace := range workspaces {
		if workspace.Name == name {
			return workspace, nil
		}
	}
	return Workspace{}, fmt.Errorf("project %q has no workspace %q", project.Name, name)
}

func (project Project) UniqueWorkspaceName(base string) string {
	candidate := base
	for attempt := 2; project.workspaceNameTaken(candidate); attempt++ {
		candidate = fmt.Sprintf("%s-%d", base, attempt)
	}
	return candidate
}

func (project Project) workspaceNameTaken(name string) bool {
	if name == MainWorkspace {
		return true
	}
	if _, err := os.Stat(filepath.Join(project.WorktreesDir(), name)); err == nil {
		return true
	}
	_, err := runGit(project.Path, "rev-parse", "--verify", "--quiet", "refs/heads/"+name)
	return err == nil
}

func (project Project) NewWorkspace(name string, base string) (Workspace, []string, error) {
	if name == "" || name != config.Slug(name) {
		return Workspace{}, nil, fmt.Errorf("workspace name %q must use lowercase letters, digits and -", name)
	}
	if project.workspaceNameTaken(name) {
		return Workspace{}, nil, fmt.Errorf("workspace or branch %q already exists", name)
	}
	if base == "" {
		base = "HEAD"
	}
	path := filepath.Join(project.WorktreesDir(), name)
	if _, err := runGit(project.Path, "worktree", "add", "-b", name, path, base); err != nil {
		return Workspace{}, nil, err
	}
	report := project.copyFilesInto(path)
	return Workspace{Name: name, Path: path, Branch: name}, report, nil
}

func (project Project) copyFilesInto(workspacePath string) []string {
	var report []string
	for _, relativePath := range project.CopyFiles() {
		source := filepath.Join(project.Path, relativePath)
		err := copyFile(source, filepath.Join(workspacePath, relativePath))
		switch {
		case errors.Is(err, os.ErrNotExist):
			report = append(report, "not found "+relativePath)
		case err != nil:
			report = append(report, fmt.Sprintf("not copied %s: %v", relativePath, err))
		default:
			report = append(report, "copied "+relativePath)
		}
	}
	return report
}

func copyFile(source string, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("is a directory")
	}
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destination, content, info.Mode().Perm())
}

func (project Project) RemoveWorkspace(name string, force bool) error {
	if name == MainWorkspace {
		return errors.New("the main workspace is the project folder; it cannot be removed")
	}
	workspace, err := project.Workspace(name)
	if err != nil {
		return err
	}
	args := []string{"worktree", "remove", workspace.Path}
	if force {
		args = append(args, "--force")
	}
	_, err = runGit(project.Path, args...)
	return err
}

var ErrNotInWorkspace = errors.New("the current directory is not inside a zimmer project; use -w <project>[/<workspace>]")

func FindByDir(home config.Home, dir string) (Project, Workspace, error) {
	resolvedDir := resolvePath(dir)
	projects, err := List(home)
	if err != nil {
		return Project{}, Workspace{}, err
	}
	var bestProject Project
	var bestWorkspace Workspace
	bestLength := -1
	for _, project := range projects {
		workspaces, err := project.Workspaces()
		if err != nil {
			continue
		}
		for _, workspace := range workspaces {
			workspacePath := resolvePath(workspace.Path)
			contains := resolvedDir == workspacePath || strings.HasPrefix(resolvedDir, workspacePath+string(filepath.Separator))
			if contains && len(workspacePath) > bestLength {
				bestProject, bestWorkspace, bestLength = project, workspace, len(workspacePath)
			}
		}
	}
	if bestLength == -1 {
		return Project{}, Workspace{}, ErrNotInWorkspace
	}
	return bestProject, bestWorkspace, nil
}

func resolvePath(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return resolved
}
