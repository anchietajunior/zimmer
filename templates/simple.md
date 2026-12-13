---
description: Plan, code, review. For small changes.
---

## Plan
```yaml
agent: claude
model: opus
artifact: Implementation plan, the files to change, and acceptance criteria.
```
Write an implementation plan for the task below. Read the code you need. Write no code.

Task:
{{task}}

## Code
```yaml
agent: codex
artifact: Summary of the changes, the files changed, and the tests that ran.
```
Implement this plan in the current directory. Leave the changes uncommitted.

{{plan}}

## Review
```yaml
agent: claude
model: fable
artifact: Findings ranked by severity, each with file, line and a suggested fix. Write "no findings" when the change is clean.
```
Review the uncommitted changes in the current directory: run git status and git diff, and read new files. Change no code.

The task:
{{task}}

What the coder reported:
{{code}}
