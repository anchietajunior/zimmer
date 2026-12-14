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
	name := strings.TrimSuffix(filepath.Base(path), ".md")
	if name == "" || name != Slug(name) {
		return fmt.Errorf("workflow name %q must use lowercase letters, digits and -", name)
	}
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
	if findSection(document.Sections, Slug(step.Title)) != -1 {
		return fmt.Errorf("a step with id %q already exists", Slug(step.Title))
	}
	config := stepConfig{}
	applyEditableFields(&config, step)
	section, err := buildSection(step, config)
	if err != nil {
		return err
	}

	insertAt := len(document.Sections)
	if afterID != "" {
		position := findSection(document.Sections, afterID)
		if position == -1 {
			return fmt.Errorf("no step with id %q", afterID)
		}
		insertAt = position + 1
	}
	document.Sections = slices.Insert(document.Sections, insertAt, section)
	return writeDocument(path, document)
}

func UpdateStep(path string, id string, step Step) error {
	document, err := readDocument(path)
	if err != nil {
		return err
	}
	position := findSection(document.Sections, id)
	if position == -1 {
		return fmt.Errorf("no step with id %q", id)
	}
	newID := Slug(step.Title)
	if newID != id && findSection(document.Sections, newID) != -1 {
		return fmt.Errorf("a step with id %q already exists", newID)
	}
	config := stepConfig{}
	if err := decodeStrict(document.Sections[position].Config, &config); err != nil {
		return fmt.Errorf("step %q: fix its config in the file first: %s", id, explainYAMLError(err))
	}
	applyEditableFields(&config, step)
	section, err := buildSection(step, config)
	if err != nil {
		return err
	}
	document.Sections[position] = section
	if newID != id {
		for index := range document.Sections {
			document.Sections[index].Body = renamePlaceholder(document.Sections[index].Body, id, newID)
		}
	}
	return writeDocument(path, document)
}

// SetNextStep moves the step nextID to run right after the step id.
// An empty nextID moves the step id to the end of the workflow.
func SetNextStep(path string, id string, nextID string) error {
	document, err := readDocument(path)
	if err != nil {
		return err
	}
	sections := document.Sections
	position := findSection(sections, id)
	if position == -1 {
		return fmt.Errorf("no step with id %q", id)
	}
	if nextID == "" {
		moved := sections[position]
		sections = append(slices.Delete(sections, position, position+1), moved)
	} else {
		nextPosition := findSection(sections, nextID)
		if nextPosition == -1 || nextPosition == position {
			return fmt.Errorf("step %q cannot be the next step of %q", nextID, id)
		}
		moved := sections[nextPosition]
		sections = slices.Delete(sections, nextPosition, nextPosition+1)
		sections = slices.Insert(sections, findSection(sections, id)+1, moved)
	}
	document.Sections = sections
	return writeDocument(path, document)
}

func RemoveStep(path string, id string) error {
	document, err := readDocument(path)
	if err != nil {
		return err
	}
	position := findSection(document.Sections, id)
	if position == -1 {
		return fmt.Errorf("no step with id %q", id)
	}
	document.Sections = slices.Delete(document.Sections, position, position+1)
	return writeDocument(path, document)
}

func applyEditableFields(config *stepConfig, step Step) {
	config.Description = step.Description
	config.Agent = step.Agent
	config.Model = step.Model
	config.Effort = step.Effort
	config.Artifact = step.Artifact
	config.Run = step.Run
}

func buildSection(step Step, config stepConfig) (markdoc.Section, error) {
	encoded, err := yaml.Marshal(config)
	if err != nil {
		return markdoc.Section{}, err
	}
	return markdoc.Section{Heading: step.Title, Config: string(encoded), Body: strings.Trim(step.Instructions, "\n")}, nil
}

func findSection(sections []markdoc.Section, id string) int {
	return slices.IndexFunc(sections, func(section markdoc.Section) bool {
		return Slug(section.Heading) == id
	})
}

func readDocument(path string) (markdoc.Document, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return markdoc.Document{}, err
	}
	return markdoc.Parse(string(content)), nil
}

func writeDocument(path string, document markdoc.Document) error {
	return os.WriteFile(path, []byte(document.String()), 0o644)
}
