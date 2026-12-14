package config

import (
	"bytes"
	"fmt"
	"os"
	"slices"

	"github.com/anchietajunior/zimmer/internal/markdoc"
	"go.yaml.in/yaml/v3"
)

const (
	PlaceholderPrompt       = "prompt"
	PlaceholderModel        = "model"
	PlaceholderEffort       = "effort"
	PlaceholderArtifactFile = "artifact_file"
)

var agentPlaceholders = []string{PlaceholderPrompt, PlaceholderModel, PlaceholderEffort, PlaceholderArtifactFile}

type Agent struct {
	ID      string   `yaml:"-"`
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
	Model   string   `yaml:"model"`
	Effort  string   `yaml:"effort"`
}

func LoadAgents(path string) ([]Agent, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read agents: %w", err)
	}
	var agents []Agent
	for _, section := range markdoc.Parse(string(content)).Sections {
		agent := Agent{}
		if err := decodeStrict(section.Config, &agent); err != nil {
			return nil, fmt.Errorf("agent %q in %s: %w", section.Heading, path, err)
		}
		agent.ID = Slug(section.Heading)
		agents = append(agents, agent)
	}
	return agents, nil
}

func FindAgent(agents []Agent, id string) (Agent, bool) {
	for _, agent := range agents {
		if agent.ID == id {
			return agent, true
		}
	}
	return Agent{}, false
}

func (agent Agent) Uses(placeholder string) bool {
	for _, arg := range agent.Args {
		if slices.Contains(Placeholders(arg), placeholder) {
			return true
		}
	}
	return false
}

func CheckAgent(agent Agent) []string {
	var problems []string
	if agent.Command == "" {
		problems = append(problems, fmt.Sprintf("agent %q: command is empty", agent.ID))
	}
	if !agent.Uses(PlaceholderPrompt) {
		problems = append(problems, fmt.Sprintf("agent %q: args have no {{prompt}}, so the agent never gets the step instructions", agent.ID))
	}
	for _, arg := range agent.Args {
		for _, name := range Placeholders(arg) {
			if !slices.Contains(agentPlaceholders, name) {
				problems = append(problems, fmt.Sprintf("agent %q: unknown placeholder {{%s}} in args", agent.ID, name))
			}
		}
	}
	return problems
}

func decodeStrict(text string, target any) error {
	if text == "" {
		return nil
	}
	decoder := yaml.NewDecoder(bytes.NewBufferString(text))
	decoder.KnownFields(true)
	return decoder.Decode(target)
}
