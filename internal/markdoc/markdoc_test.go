package markdoc

import (
	"strings"
	"testing"
)

const workflowText = "---\ndescription: Plan and code.\n---\n\n# Title\n\n## Plan\n```yaml\nagent: claude\n```\nWrite a plan.\n\n{{task}}\n\n## Code\n\n```yaml\nagent: codex\n```\nUse this example:\n\n```markdown\n## Not a step\n```\n\n{{plan}}\n"

func TestParseSplitsFrontmatterPreambleAndSections(t *testing.T) {
	document := Parse(workflowText)

	if document.Frontmatter != "description: Plan and code." {
		t.Fatalf("frontmatter = %q", document.Frontmatter)
	}
	if document.Preamble != "# Title" {
		t.Fatalf("preamble = %q", document.Preamble)
	}
	if len(document.Sections) != 2 {
		t.Fatalf("got %d sections, want 2", len(document.Sections))
	}
	plan := document.Sections[0]
	if plan.Heading != "Plan" || plan.Config != "agent: claude" || plan.Body != "Write a plan.\n\n{{task}}" {
		t.Fatalf("plan section = %+v", plan)
	}
}

func TestParseIgnoresHeadingsInsideCodeFences(t *testing.T) {
	code := Parse(workflowText).Sections[1]

	if code.Config != "agent: codex" {
		t.Fatalf("config = %q", code.Config)
	}
	if !strings.Contains(code.Body, "## Not a step") || !strings.HasSuffix(code.Body, "{{plan}}") {
		t.Fatalf("body = %q", code.Body)
	}
}

func TestParseKeepsTextAsBodyWhenConfigBlockIsNotFirst(t *testing.T) {
	section := Parse("## Notes\nSome text.\n```yaml\nagent: claude\n```\n").Sections[0]

	if section.Config != "" {
		t.Fatalf("config = %q, want empty", section.Config)
	}
	if !strings.HasPrefix(section.Body, "Some text.") {
		t.Fatalf("body = %q", section.Body)
	}
}

func TestStringRoundTrip(t *testing.T) {
	document := Parse(workflowText)
	again := Parse(document.String())

	if len(again.Sections) != len(document.Sections) {
		t.Fatalf("round trip lost sections: %d != %d", len(again.Sections), len(document.Sections))
	}
	for index := range document.Sections {
		if again.Sections[index] != document.Sections[index] {
			t.Fatalf("section %d changed:\n%+v\n%+v", index, document.Sections[index], again.Sections[index])
		}
	}
	if again.Frontmatter != document.Frontmatter || again.Preamble != document.Preamble {
		t.Fatalf("frontmatter or preamble changed")
	}
}
