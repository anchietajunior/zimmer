# Agents

How zimmer calls each agent CLI. Each `## id` is an agent; steps name it with `agent: <id>`.
`{{prompt}}` is the step prompt, `{{model}}` the step model (or the default below),
`{{artifact_file}}` a file the agent writes its final answer to.

## claude
```yaml
command: claude
args: [-p, --model, "{{model}}", --permission-mode, auto, "{{prompt}}"]
model: opus
```

## codex
```yaml
command: codex
args: [exec, -m, "{{model}}", -s, workspace-write, -o, "{{artifact_file}}", "{{prompt}}"]
model: gpt-6-astra
```
The workspace-write sandbox lets Codex edit files in the workspace, but not reach the network.

## gemini
```yaml
command: gemini
args: [-m, "{{model}}", --approval-mode, auto_edit, -p, "{{prompt}}"]
```

## claude-browser
```yaml
command: claude
args: [-p, --chrome, --model, "{{model}}", --permission-mode, auto, "{{prompt}}"]
model: opus
```
Claude Code with Claude in Chrome turned on. Use it for browser QA steps.
