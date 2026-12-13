package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/anchietajunior/zimmer/internal/markdoc"
	"go.yaml.in/yaml/v3"
)

func CreateWorkflow(path string, description string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	frontmatter, err := yaml.Marshal(workflowFrontmatter{Description: description})
	if err != nil {
		return err
	}
	document := markdoc.Document{Frontmatter: string(frontmatter)}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(document.String()), 0o644)
}

func AddStep(path string, step Step, afterID string) error {
	document, err := readDocument(path)
	if err != nil {
		return err
	}
	config, err := yaml.Marshal(stepConfig{
		Agent:    step.Agent,
		Model:    step.Model,
		Artifact: step.Artifact,
		Run:      step.Run,
	})
	if err != nil {
		return err
	}
	section := markdoc.Section{Heading: step.Title, Config: string(config), Body: strings.Trim(step.Instructions, "\n")}

	insertAt := len(document.Sections)
	if afterID != "" {
		position := slices.IndexFunc(document.Sections, func(existing markdoc.Section) bool {
			return Slug(existing.Heading) == afterID
		})
		if position == -1 {
			return fmt.Errorf("no step with id %q", afterID)
		}
		insertAt = position + 1
	}
	document.Sections = slices.Insert(document.Sections, insertAt, section)
	return os.WriteFile(path, []byte(document.String()), 0o644)
}

func RemoveStep(path string, id string) error {
	document, err := readDocument(path)
	if err != nil {
		return err
	}
	position := slices.IndexFunc(document.Sections, func(existing markdoc.Section) bool {
		return Slug(existing.Heading) == id
	})
	if position == -1 {
		return fmt.Errorf("no step with id %q", id)
	}
	document.Sections = slices.Delete(document.Sections, position, position+1)
	return os.WriteFile(path, []byte(document.String()), 0o644)
}

func readDocument(path string) (markdoc.Document, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return markdoc.Document{}, err
	}
	return markdoc.Parse(string(content)), nil
}
