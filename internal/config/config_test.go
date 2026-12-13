package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var testAgents = []Agent{
	{ID: "claude", Command: "claude", Args: []string{"-p", "--model", "{{model}}", "{{prompt}}"}, Model: "opus"},
	{ID: "codex", Command: "codex", Args: []string{"exec", "-m", "{{model}}", "{{prompt}}"}},
}

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"Code Review":            "code-review",
		"Revisão de código":      "revisao-de-codigo",
		"  Add a login page!  ":  "add-a-login-page",
		"Fix bug #42 (urgent)":   "fix-bug-42-urgent",
		"Formal   Verification ": "formal-verification",
	}
	for input, want := range cases {
		if got := Slug(input); got != want {
			t.Errorf("Slug(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestShortSlugCutsAtWordBoundary(t *testing.T) {
	if got := ShortSlug("Add a login page with email and password", 20); got != "add-a-login-page" {
		t.Fatalf("got %q", got)
	}
	if got := ShortSlug("Add a login page", 30); got != "add-a-login-page" {
		t.Fatalf("got %q", got)
	}
}

func TestFillPlaceholdersDoesNotExpandValues(t *testing.T) {
	values := map[string]string{"plan": "use {{task}} here", "task": "the task"}

	got := FillPlaceholders("Plan: {{plan}}. Task: {{ task }}. Other: {{other}}.", values)

	want := "Plan: use {{task}} here. Task: the task. Other: {{other}}."
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCheckWorkflowAcceptsValidWorkflow(t *testing.T) {
	workflow, err := ParseWorkflow("simple", "## Plan\n```yaml\nagent: claude\n```\n{{task}}\n\n## Code\n```yaml\nagent: codex\nmodel: gpt-6-astra\n```\n{{plan}}\n\n## Tests\n```yaml\nrun: make test\n```\n")
	if err != nil {
		t.Fatal(err)
	}

	if problems := CheckWorkflow(workflow, testAgents); len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
}

func TestCheckWorkflowReportsEachProblem(t *testing.T) {
	workflow, err := ParseWorkflow("broken", strings.Join([]string{
		"## Plan\n```yaml\nagent: claude\n```\n{{code}} {{plan}} {{nothing}}",
		"## Code\n```yaml\nagent: codex\n```\n",
		"## Review\n```yaml\nagent: gemini\n```\n",
		"## Both\n```yaml\nagent: claude\nrun: ls\n```\n",
		"## Typo\n```yaml\nagnet: claude\n```\n",
		"## Plan\n```yaml\nrun: ls\n```\n",
	}, "\n"))
	if err != nil {
		t.Fatal(err)
	}

	problems := CheckWorkflow(workflow, testAgents)

	wanted := []string{
		`step "Plan": {{code}} names a later step; its artifact does not exist yet`,
		`step "Plan": {{plan}} names this step; use an earlier step`,
		`step "Plan": {{nothing}} names no step`,
		`step "Code": set model, because agent "codex" has no default model`,
		`step "Review": agent "gemini" is not in agents.md`,
		`step "Both": set agent or run, not both`,
		`step "Plan": id "plan" is used by an earlier step`,
	}
	for _, want := range wanted {
		if !slices.Contains(problems, want) {
			t.Errorf("missing problem %q in %v", want, problems)
		}
	}
	if !slices.ContainsFunc(problems, func(problem string) bool { return strings.HasPrefix(problem, `step "Typo": config:`) }) {
		t.Errorf("missing config problem for unknown key in %v", problems)
	}
}

func TestCheckWorkflowExplainsUnquotedColon(t *testing.T) {
	workflow, err := ParseWorkflow("colon", "## Review\n```yaml\nagent: claude\nartifact: One line: ok\n```\nx\n")
	if err != nil {
		t.Fatal(err)
	}

	problems := CheckWorkflow(workflow, testAgents)

	if len(problems) != 1 || !strings.Contains(problems[0], "needs quotes") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestCheckAgentRequiresPromptPlaceholder(t *testing.T) {
	problems := CheckAgent(Agent{ID: "broken", Command: "x", Args: []string{"{{modle}}"}})

	if len(problems) != 2 {
		t.Fatalf("got %v, want missing prompt and unknown placeholder", problems)
	}
}

func TestAddAndRemoveStep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow.md")
	if err := CreateWorkflow(path, "Test flow."); err != nil {
		t.Fatal(err)
	}
	if err := AddStep(path, Step{Title: "Plan", Agent: "claude", Instructions: "{{task}}"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := AddStep(path, Step{Title: "Review", Agent: "claude", Instructions: "{{plan}}"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := AddStep(path, Step{Title: "Code", Agent: "codex", Model: "gpt-6-astra", Instructions: "{{plan}}"}, "plan"); err != nil {
		t.Fatal(err)
	}

	workflow, err := LoadWorkflow(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(workflow.StepTitles(), ","); got != "Plan,Code,Review" {
		t.Fatalf("steps = %s", got)
	}
	if workflow.Description != "Test flow." || workflow.Steps[1].Model != "gpt-6-astra" {
		t.Fatalf("workflow = %+v", workflow)
	}

	if err := RemoveStep(path, "code"); err != nil {
		t.Fatal(err)
	}
	workflow, _ = LoadWorkflow(path)
	if got := strings.Join(workflow.StepTitles(), ","); got != "Plan,Review" {
		t.Fatalf("steps after remove = %s", got)
	}
}

func TestFindWorkflowPrefersProjectWorkflow(t *testing.T) {
	home := Home{Dir: t.TempDir()}
	writeFile(t, filepath.Join(home.SharedWorkflowsDir(), "simple.md"), "---\ndescription: shared\n---\n")
	writeFile(t, filepath.Join(home.ProjectWorkflowsDir("shop"), "simple.md"), "---\ndescription: project\n---\n")

	inProject, err := home.FindWorkflow("shop", "simple")
	if err != nil || inProject.Description != "project" || !inProject.InProject {
		t.Fatalf("project lookup = %+v, %v", inProject, err)
	}
	shared, err := home.FindWorkflow("", "simple")
	if err != nil || shared.Description != "shared" {
		t.Fatalf("shared lookup = %+v, %v", shared, err)
	}
	listed, err := home.ListWorkflows("shop")
	if err != nil || len(listed) != 1 || listed[0].Description != "project" {
		t.Fatalf("list = %+v, %v", listed, err)
	}
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
