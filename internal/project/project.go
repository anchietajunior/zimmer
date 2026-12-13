package project

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/markdoc"
	"go.yaml.in/yaml/v3"
)

const projectFileName = "project.md"

var defaultCopyFiles = []string{".env"}

type Project struct {
	Name      string   `yaml:"-"`
	Path      string   `yaml:"path"`
	Copy      []string `yaml:"copy,omitempty"`
	Worktrees string   `yaml:"worktrees,omitempty"`
}

func (project Project) CopyFiles() []string {
	if project.Copy == nil {
		return defaultCopyFiles
	}
	return project.Copy
}

func (project Project) WorktreesDir() string {
	if project.Worktrees != "" {
		return config.ExpandTilde(project.Worktrees)
	}
	return project.Path + ".worktrees"
}

func Load(home config.Home, name string) (Project, error) {
	path := filepath.Join(home.ProjectDir(name), projectFileName)
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Project{}, fmt.Errorf("no project named %q (add it with: zimmer project add <path>)", name)
	}
	if err != nil {
		return Project{}, err
	}
	frontmatter, _ := markdoc.SplitFrontmatter(string(content))
	project := Project{}
	if err := yaml.Unmarshal([]byte(frontmatter), &project); err != nil {
		return Project{}, fmt.Errorf("%s: %w", path, err)
	}
	if project.Path == "" {
		return Project{}, fmt.Errorf("%s: path is empty", path)
	}
	project.Name = name
	project.Path = config.ExpandTilde(project.Path)
	return project, nil
}

func List(home config.Home) ([]Project, error) {
	entries, err := os.ReadDir(home.ProjectsDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var projects []Project
	for _, entry := range entries {
		projectFile := filepath.Join(home.ProjectDir(entry.Name()), projectFileName)
		if _, err := os.Stat(projectFile); err != nil {
			continue
		}
		project, err := Load(home, entry.Name())
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	sort.Slice(projects, func(left, right int) bool { return projects[left].Name < projects[right].Name })
	return projects, nil
}

func Add(home config.Home, path string, name string) (Project, error) {
	absolutePath, err := filepath.Abs(config.ExpandTilde(path))
	if err != nil {
		return Project{}, err
	}
	topLevel, err := runGit(absolutePath, "rev-parse", "--show-toplevel")
	if err != nil {
		return Project{}, fmt.Errorf("%s is not a git repository", absolutePath)
	}
	if name == "" {
		name = config.Slug(filepath.Base(topLevel))
	}
	if name == "" || name != config.Slug(name) {
		return Project{}, fmt.Errorf("project name %q must use lowercase letters, digits and -", name)
	}
	projectFile := filepath.Join(home.ProjectDir(name), projectFileName)
	if _, err := os.Stat(projectFile); err == nil {
		return Project{}, fmt.Errorf("a project named %q already exists", name)
	}

	project := Project{Name: name, Path: topLevel}
	frontmatter, err := yaml.Marshal(Project{Path: config.AbbreviateHome(topLevel)})
	if err != nil {
		return Project{}, err
	}
	document := markdoc.Document{Frontmatter: string(frontmatter)}
	if err := os.MkdirAll(home.ProjectDir(name), 0o755); err != nil {
		return Project{}, err
	}
	return project, os.WriteFile(projectFile, []byte(document.String()), 0o644)
}

func Remove(home config.Home, name string) error {
	projectFile := filepath.Join(home.ProjectDir(name), projectFileName)
	if _, err := os.Stat(projectFile); err != nil {
		return fmt.Errorf("no project named %q", name)
	}
	return os.Remove(projectFile)
}

func runGit(dir string, args ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", dir}, args...)...)
	output, err := command.CombinedOutput()
	trimmed := strings.TrimSpace(string(output))
	if err != nil {
		return trimmed, fmt.Errorf("git %s: %s", strings.Join(args, " "), trimmed)
	}
	return trimmed, nil
}
