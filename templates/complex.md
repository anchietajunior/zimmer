---
description: Plan, code, review, improve, verify. For large or risky changes.
---

## Plan
```yaml
agent: claude
model: opus
artifact: Implementation plan, the files to change, and numbered acceptance criteria.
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

## Code Review
```yaml
agent: claude
model: fable
artifact: Findings ranked by severity, each with file, line and a suggested fix. Write "no findings" when the change is clean.
```
Review the uncommitted changes in the current directory: run git status and git diff, and read new files. Change no code.

The plan:
{{plan}}

What the coder reported:
{{code}}

## Improve
```yaml
agent: claude
model: opus
artifact: Each finding with what you changed, or why you left it.
```
Apply these review findings to the uncommitted changes in the current directory. Leave the changes uncommitted.

{{code-review}}

## Verify
```yaml
agent: claude
model: opus
artifact: Each acceptance criterion with pass or fail and its evidence.
```
Use the formal-verification skill to verify the uncommitted changes in the current directory against the acceptance criteria in this plan:

{{plan}}
