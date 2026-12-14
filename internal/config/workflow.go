package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/anchietajunior/zimmer/internal/markdoc"
)

type Workflow struct {
	Name        string
	Path        string
	Description string
	InProject   bool
	Steps       []Step
}

type Step struct {
	ID           string
	Title        string
	Description  string
	Agent        string
	Model        string
	Effort       string
	Artifact     string
	Run          string
	Timeout      time.Duration
	Instructions string
	ConfigError  string
}

type stepConfig struct {
	Description string `yaml:"description,omitempty"`
	Agent       string `yaml:"agent,omitempty"`
	Model       string `yaml:"model,omitempty"`
	Effort      string `yaml:"effort,omitempty"`
	Artifact    string `yaml:"artifact,omitempty"`
	Run         string `yaml:"run,omitempty"`
	Timeout     string `yaml:"timeout,omitempty"`
}

type workflowFrontmatter struct {
	Description string `yaml:"description"`
}

func (step Step) IsShell() bool {
	return step.Run != ""
}

func (workflow Workflow) StepTitles() []string {
	titles := make([]string, len(workflow.Steps))
	for index, step := range workflow.Steps {
		titles[index] = step.Title
	}
	return titles
}

func ParseWorkflow(name string, text string) (Workflow, error) {
	document := markdoc.Parse(text)
	frontmatter := workflowFrontmatter{}
	if err := decodeStrict(document.Frontmatter, &frontmatter); err != nil {
		return Workflow{}, fmt.Errorf("workflow %q frontmatter: %w", name, err)
	}
	workflow := Workflow{Name: name, Description: frontmatter.Description}
	for _, section := range document.Sections {
		workflow.Steps = append(workflow.Steps, parseStep(section))
	}
	return workflow, nil
}

func parseStep(section markdoc.Section) Step {
	step := Step{ID: Slug(section.Heading), Title: section.Heading, Instructions: section.Body}
	config := stepConfig{}
	if err := decodeStrict(section.Config, &config); err != nil {
		step.ConfigError = explainYAMLError(err)
		return step
	}
	step.Description = config.Description
	step.Agent = config.Agent
	step.Model = config.Model
	step.Effort = config.Effort
	step.Artifact = config.Artifact
	step.Run = config.Run
	if config.Timeout != "" {
		timeout, err := time.ParseDuration(config.Timeout)
		if err != nil {
			step.ConfigError = fmt.Sprintf("timeout %q is not a duration like 30m or 2h", config.Timeout)
		}
		step.Timeout = timeout
	}
	return step
}

func explainYAMLError(err error) string {
	message := err.Error()
	if strings.Contains(message, "mapping values are not allowed") {
		message += ` (a value that contains ": " needs quotes, for example artifact: "Status: ok or failed")`
	}
	return message
}

func LoadWorkflow(path string) (Workflow, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Workflow{}, err
	}
	name := strings.TrimSuffix(filepath.Base(path), ".md")
	workflow, err := ParseWorkflow(name, string(content))
	workflow.Path = path
	return workflow, err
}

var ErrWorkflowNotFound = errors.New("workflow not found")

func (home Home) FindWorkflow(projectName string, name string) (Workflow, error) {
	var candidates []string
	if projectName != "" {
		candidates = append(candidates, filepath.Join(home.ProjectWorkflowsDir(projectName), name+".md"))
	}
	candidates = append(candidates, filepath.Join(home.SharedWorkflowsDir(), name+".md"))
	for index, path := range candidates {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		workflow, err := LoadWorkflow(path)
		workflow.InProject = projectName != "" && index == 0
		return workflow, err
	}
	return Workflow{}, fmt.Errorf("%w: %s", ErrWorkflowNotFound, name)
}

func (home Home) ListWorkflows(projectName string) ([]Workflow, error) {
	byName := map[string]Workflow{}
	shared, err := loadWorkflowsIn(home.SharedWorkflowsDir())
	if err != nil {
		return nil, err
	}
	for _, workflow := range shared {
		byName[workflow.Name] = workflow
	}
	if projectName != "" {
		projectWorkflows, err := loadWorkflowsIn(home.ProjectWorkflowsDir(projectName))
		if err != nil {
			return nil, err
		}
		for _, workflow := range projectWorkflows {
			workflow.InProject = true
			byName[workflow.Name] = workflow
		}
	}
	workflows := make([]Workflow, 0, len(byName))
	for _, workflow := range byName {
		workflows = append(workflows, workflow)
	}
	sort.Slice(workflows, func(left, right int) bool { return workflows[left].Name < workflows[right].Name })
	return workflows, nil
}

func loadWorkflowsIn(dir string) ([]Workflow, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	var workflows []Workflow
	for _, path := range paths {
		workflow, err := LoadWorkflow(path)
		if err != nil {
			return nil, err
		}
		workflows = append(workflows, workflow)
	}
	return workflows, nil
}
