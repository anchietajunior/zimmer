package config

import (
	"fmt"
	"slices"
)

const PlaceholderTask = "task"

func CheckWorkflow(workflow Workflow, agents []Agent) []string {
	var problems []string
	if len(workflow.Steps) == 0 {
		problems = append(problems, "workflow has no steps")
	}
	checkedAgents := map[string]bool{}
	firstIndexByID := map[string]int{}

	for index, step := range workflow.Steps {
		if _, duplicate := firstIndexByID[step.ID]; duplicate {
			problems = append(problems, fmt.Sprintf("step %q: id %q is used by an earlier step", step.Title, step.ID))
		} else {
			firstIndexByID[step.ID] = index
		}
		if step.ID == PlaceholderTask {
			problems = append(problems, fmt.Sprintf("step %q: the id %q is reserved for the task", step.Title, step.ID))
		}
		if step.ConfigError != "" {
			problems = append(problems, fmt.Sprintf("step %q: config: %s", step.Title, step.ConfigError))
			continue
		}
		problems = append(problems, checkStepExecutor(step, agents, checkedAgents)...)
		problems = append(problems, checkStepPlaceholders(step, index, workflow.Steps)...)
	}
	return problems
}

func checkStepExecutor(step Step, agents []Agent, checkedAgents map[string]bool) []string {
	switch {
	case step.Agent == "" && step.Run == "":
		return []string{fmt.Sprintf("step %q: set agent or run", step.Title)}
	case step.Agent != "" && step.Run != "":
		return []string{fmt.Sprintf("step %q: set agent or run, not both", step.Title)}
	case step.IsShell():
		return nil
	}

	agent, found := FindAgent(agents, step.Agent)
	if !found {
		return []string{fmt.Sprintf("step %q: agent %q is not in agents.md", step.Title, step.Agent)}
	}
	var problems []string
	if !checkedAgents[agent.ID] {
		checkedAgents[agent.ID] = true
		problems = append(problems, CheckAgent(agent)...)
	}
	if agent.Uses(PlaceholderModel) && step.Model == "" && agent.Model == "" {
		problems = append(problems, fmt.Sprintf("step %q: set model, because agent %q has no default model", step.Title, agent.ID))
	}
	if agent.Uses(PlaceholderEffort) && step.Effort == "" && agent.Effort == "" {
		problems = append(problems, fmt.Sprintf("step %q: set effort, because agent %q has no default effort", step.Title, agent.ID))
	}
	if step.Effort != "" && !agent.Uses(PlaceholderEffort) {
		problems = append(problems, fmt.Sprintf("step %q: effort is set, but agent %q has no {{effort}} in its args", step.Title, agent.ID))
	}
	return problems
}

func checkStepPlaceholders(step Step, index int, steps []Step) []string {
	var problems []string
	for _, name := range Placeholders(step.Instructions) {
		if name == PlaceholderTask {
			continue
		}
		position := slices.IndexFunc(steps, func(other Step) bool { return other.ID == name })
		switch {
		case position == -1:
			problems = append(problems, fmt.Sprintf("step %q: {{%s}} names no step", step.Title, name))
		case position == index:
			problems = append(problems, fmt.Sprintf("step %q: {{%s}} names this step; use an earlier step", step.Title, name))
		case position > index:
			problems = append(problems, fmt.Sprintf("step %q: {{%s}} names a later step; its artifact does not exist yet", step.Title, name))
		}
	}
	return problems
}
