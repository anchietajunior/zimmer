package config

import (
	"os"
	"path/filepath"
	"strings"
)

type Home struct {
	Dir string
}

func DefaultHome() (Home, error) {
	if dir := os.Getenv("ZIMMER_HOME"); dir != "" {
		return Home{Dir: ExpandTilde(dir)}, nil
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return Home{}, err
	}
	return Home{Dir: filepath.Join(userHome, ".zimmer")}, nil
}

func (home Home) AgentsPath() string {
	return filepath.Join(home.Dir, "agents.md")
}

func (home Home) SharedWorkflowsDir() string {
	return filepath.Join(home.Dir, "workflows")
}

func (home Home) ProjectsDir() string {
	return filepath.Join(home.Dir, "projects")
}

func (home Home) ProjectDir(projectName string) string {
	return filepath.Join(home.ProjectsDir(), projectName)
}

func (home Home) ProjectWorkflowsDir(projectName string) string {
	return filepath.Join(home.ProjectDir(projectName), "workflows")
}

func (home Home) RunsDir() string {
	return filepath.Join(home.Dir, "runs")
}

func ExpandTilde(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(userHome, strings.TrimPrefix(path, "~"))
}

func AbbreviateHome(path string) string {
	userHome, err := os.UserHomeDir()
	if err != nil || userHome == "" {
		return path
	}
	if path == userHome {
		return "~"
	}
	if strings.HasPrefix(path, userHome+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(path, userHome)
	}
	return path
}
