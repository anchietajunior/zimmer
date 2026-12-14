# zimmer

Conduct the AI agents on your machine from the terminal.

zimmer chains local agent CLIs (Claude Code, Codex, Gemini, or any command) into **workflows**. Each **step** sends instructions to one agent, and when the step finishes, its **artifact** feeds the next step. You start a task with one command: zimmer creates a git worktree for it and runs the workflow you chose. You watch every run in your terminal and zoom from all your projects into one workflow, and from there into one step. Every workflow is a plain Markdown file, so you can version and back up your workflows on GitHub.

```
 zimmer                                                                    2 running · 1 failed

 shop  ~/dev/shop
 ▸ feat-login   complex   ✓ Plan ── ⠋ Code ── ○ Review ── ○ Improve ── ○ Verify           3m02s
   fix-cart     simple    ✓ Plan ── ✓ Code ── ✓ Review                                     done
   main                   no run

 blog  ~/dev/blog
   seo-tags     simple    ✓ Plan ── ✗ Code ── ○ Review                                   failed

 enter open   n new task   r new run here   w new workspace   e workflows   / jump   p add project   q quit
```

> **Status:** v0.1. Runs on macOS and Linux (Windows through WSL). Built with Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).
> **Not built yet:** `zimmer new --from`, and `e` to edit a waiting step.

## If you are an agent

- **Location:** inside a project or workspace directory, zimmer finds them by itself. From anywhere else, add `-w <project>[/<workspace>]`.
- **Pick a workflow:** run `zimmer list` and choose by description.
- **Start a task in a new workspace:** `zimmer start <workflow> --plain --task-file <file>`. To run in the current workspace, use `zimmer run` with the same arguments. The first output line is `run <run-directory>`. Exit code 0 means every step finished.
- **Read the results:** each step's artifact is the body of `NN-<step-id>.md` in the run directory (see [Runs](#runs)).
- **Create or change a workflow:** edit the workflow file directly, using the format below. You are done when `zimmer check <name>` exits 0.

## Concepts

| Word | Meaning |
|------|---------|
| **project** | A folder with a git repository that you gave zimmer access to. |
| **workspace** | A git worktree of a project, on its own branch. One workspace per task keeps the changes of parallel tasks apart. `main` is the project folder itself. |
| **agent** | A CLI on your machine plus the arguments to call it without a human. Defined in `agents.md`. |
| **workflow** | An ordered list of steps. One `.md` file. The file name is the workflow name. |
| **step** | One agent call (or one shell command) with instructions. |
| **artifact** | What a finished step hands to the steps after it: the agent's final answer, saved as Markdown. |
| **run** | One execution of a workflow on one task, in one workspace. Stored on disk, so you can read it, edit it, and resume it. |

Steps run in the order of the file, one at a time, in the workspace directory. The step after a step is its **next step**; the [Builder](#builder) changes it by moving steps. Many workspaces can run at the same time; each workspace runs one workflow at a time.

## Quick start

```sh
zimmer init                                  # creates ~/.zimmer with example agents and workflows
zimmer project add ~/dev/shop                # give zimmer access to a repository
cd ~/dev/shop
zimmer start complex "Add a login page"      # new workspace add-login-page, run starts, TUI opens
zimmer                                       # later: open the TUI on all projects
```

## Install

```sh
brew install anchietajunior/tap/zimmer               # macOS and Linux; builds from source with Go
go install github.com/anchietajunior/zimmer@latest
go build -o ~/.local/bin/zimmer .                    # from a clone
```

`zimmer version` prints the installed version. To upgrade: `brew update && brew upgrade zimmer`.

## Files

```
~/.zimmer/                       # override with ZIMMER_HOME
├── agents.md                    # how to call each agent CLI
├── workflows/                   # shared by all projects
│   ├── simple.md
│   └── complex.md
├── projects/
│   └── shop/
│       ├── project.md           # where the folder is, files to copy into new workspaces
│       └── workflows/           # only for this project
├── runs/                        # run history, in .gitignore
│   └── shop/add-login-page/2026-12-13-151204-complex/
└── .gitignore
```

`~/.zimmer` holds only configuration and run history. Worktrees live next to their project folder. To back up your configuration: `cd ~/.zimmer && git init && git remote add origin <repo>`.

zimmer looks for a workflow in the project's `workflows/` first, then in the shared `workflows/`. A project workflow with the same name as a shared one replaces it in that project.

## Projects and workspaces

`projects/<name>/project.md`:

```markdown
---
path: ~/dev/shop
copy: [.env, .env.local]
---
Free notes for humans.
```

| Key | Required | Meaning |
|-----|----------|---------|
| `path` | yes | The project folder. Must be a git repository. |
| `copy` | no | Files copied from `path` into each new workspace. Default: `[.env]`. git does not track these files, so a new worktree does not have them. |
| `worktrees` | no | Folder for new worktrees. Default: `<path>.worktrees` (for example `~/dev/shop.worktrees/add-login-page`). |

Workspace rules:

- zimmer reads the workspace list from `git worktree list`, so worktrees that other tools made (Herdr, Orca, plain git) show up too. The workspace name is the worktree folder name.
- A new workspace is `git worktree add` on a new branch with the workspace name, plus a copy of each `copy` file. zimmer reports each file it copied or did not find.
- `zimmer start` names the workspace from the start of the task, up to 30 characters (`Add a login page` → `add-a-login-page`). Use `--name` to choose. Names use lowercase letters, digits and `-`. When the name is taken, zimmer adds `-2`, `-3`.
- Worktrees share ports, databases and other services. Two workspaces that start the same dev server on the same port conflict.

## Workflow format

````markdown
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
````

This is the `complex` workflow that `zimmer init` writes. Its steps leave the changes uncommitted, because the Codex sandbox has no network access; you commit and open the pull request when the run is done.

Rules:

- The frontmatter holds `description`: one line that says when to use this workflow.
- Each `## Heading` starts a step. The heading is the box title.
- The **step id** is the heading in lowercase, without accents, with each run of other characters replaced by `-` (`Code Review` → `code-review`, `Revisão` → `revisao`). Ids are unique in a workflow, and `task` is reserved.
- The first ` ```yaml ` block under the heading is the step config. All text after it, up to the next `##`, is the step instructions.
- A config value that contains `: ` needs quotes: `artifact: "Status: ok or failed"`.

Step config:

| Key | Required | Meaning |
|-----|----------|---------|
| `description` | no | One line for humans about the step. The agent does not receive it. |
| `agent` | yes, unless `run` is set | Agent id from `agents.md`. |
| `model` | when the agent has no default | Passed as is to the agent CLI. zimmer does not check model names. |
| `effort` | when the agent uses `{{effort}}` and has no default | Passed as is to the agent CLI, for example `low`, `medium`, `high`, `xhigh`, `max`. A step with `effort` needs an agent whose args use `{{effort}}`. |
| `artifact` | no | What the step must hand to later steps. |
| `run` | no | Shell command run with `sh -c` in place of an agent. Makes it a shell step. |
| `timeout` | no | Stop the step after this time (`30m`, `2h`). No limit when absent. |

Placeholders in the instructions:

| Placeholder | Becomes |
|-------------|---------|
| `{{task}}` | The task text given to the run. |
| `{{<step-id>}}` | The artifact of an earlier step, for example `{{plan}}`. |

A placeholder that names the current step, a later step, or an unknown step fails `zimmer check`.

### Artifacts

zimmer adds this paragraph to the end of every agent prompt:

> Your final answer is the artifact of this step. Later steps receive it as their input. It must contain: `<artifact>`.

When the step has no `artifact`, the paragraph asks for a self-contained summary of what the agent did and found. The Prompt tab of the step view shows the full prompt, with this paragraph.

When the step finishes, zimmer saves the agent's final answer as the body of `NN-<step-id>.md` in the run directory. That file is the artifact. You can read it in the Artifact tab, or edit it before a resume (see [Runs](#runs)).

### Shell steps

A shell step runs a command, for example your test suite, and fails the run when the command fails. Its artifact is its stdout.

````markdown
## Tests
```yaml
run: make test
```
````

zimmer does not expand placeholders inside `run`, so an artifact never reaches a shell. A script that needs an earlier artifact reads it from the run directory, given in the `ZIMMER_RUN_DIR` environment variable.

## Creating workflows

Three ways, all writing the same `.md` file:

1. **Builder:** press `e` in the TUI overview, pick a workflow (or `n` for a new one), and edit it as boxes. See [Builder](#builder).
2. **Describe it to an agent** (not built yet): `zimmer new review-heavy --from "Plan with Opus, code with Codex, two reviews with Fable, then apply the reviews"`. zimmer gives the first agent in `agents.md` (or `--agent <id>`) the workflow format and your agent list, saves the draft, runs `check`, and opens the builder on it.
3. **Commands or an editor:** `zimmer step add`, `zimmer step rm`, `zimmer edit`. See [Commands](#commands).

## Agents format

`agents.md` uses the same layout: one `## id` heading and one ` ```yaml ` block per agent. Text after the block is a free note for humans.

````markdown
## claude
```yaml
command: claude
args: [-p, --model, "{{model}}", --effort, "{{effort}}", --permission-mode, auto, "{{prompt}}"]
model: opus
effort: high
```

## codex
```yaml
command: codex
args: [exec, -m, "{{model}}", -c, "model_reasoning_effort={{effort}}", -s, workspace-write, -o, "{{artifact_file}}", "{{prompt}}"]
model: gpt-6-astra
effort: medium
```

## gemini
```yaml
command: gemini
args: [-m, "{{model}}", --approval-mode, auto_edit, -p, "{{prompt}}"]
```

## claude-browser
```yaml
command: claude
args: [-p, --chrome, --model, "{{model}}", --effort, "{{effort}}", --permission-mode, auto, "{{prompt}}"]
model: opus
effort: high
```
Claude Code with Claude in Chrome turned on. Use it for browser QA steps.
````

- `{{prompt}}` becomes the full step prompt, as one argument. zimmer calls the command directly, with no shell, so the prompt needs no quoting.
- `{{model}}` becomes the step `model`, or the agent `model` when the step sets none.
- `{{effort}}` becomes the step `effort`, or the agent `effort` when the step sets none. An agent without `{{effort}}` in its args (Gemini above) takes no effort.
- **Final answer:** when the args use `{{artifact_file}}`, the agent writes its final answer to that file (Codex `-o`). Otherwise the final answer is the agent's stdout. Codex prints progress next to its answer, so use `-o` for Codex.
- zimmer records stdout and stderr together, in order, for the Live tab.
- Exit code 0 means the step is done. Any other code fails the step and stops the run.

An agent runs unattended, so its permission flags decide what it may do. A step that runs `git push` or `gh pr create` needs an agent whose flags allow shell and network access. Set those flags in `agents.md`.

### Browser QA steps

A browser step is an agent step whose agent has browser tools:

````markdown
## QA
```yaml
agent: claude-browser
artifact: Each broken behaviour with the steps to reproduce it.
```
Start the app with `bin/dev`. Open http://localhost:3000 and test the sign-up flow
from this pull request.

{{code}}
````

## The TUI

Run `zimmer` with no arguments. The TUI is a viewer: it reads the run directories and never owns a run, so quitting it leaves every run going.

The TUI has three zoom levels: **overview** → **workspace** → **step**. Enter or a click zooms in. Esc or a click on `←` zooms out. `/` jumps to any workspace from any level.

### Overview

The first screen (shown at the top of this README). Each project is a group, and each workspace is one row with its latest run drawn as a line of steps. When the terminal is narrow, the line shows only the icons and the title of the current step (`✓ ⠋ ○ ○ ○ Code`).

### Workspace

The latest run of one workspace, as boxes. A box shows the step title, `agent · model`, the status and, while the step runs, its last output line. Boxes wrap to a new row when the terminal is narrow.

```
 ← shop › feat-login · complex                                                  ⠋ running 3m02s

╭──────────────────────╮     ┏━━━━━━━━━━━━━━━━━━━━━━┓     ╭──────────────────────╮
│ Plan                 │     ┃ Code                 ┃     │ Code Review          │
│ claude · opus        │ ──▶ ┃ codex · gpt-6-astra  ┃ ──▶ │ claude · fable       │
│ ✓ done 2m14s         │     ┃ ⠋ running 0m48s      ┃     │ ○ waiting            │
│                      │     ┃ › editing root.go    ┃     │                      │
╰──────────────────────╯     ┗━━━━━━━━━━━━━━━━━━━━━━┛     ╰──────────────────────╯
     ╭──────────────────────╮     ╭──────────────────────╮
     │ Improve              │     │ Verify               │
 ──▶ │ claude · opus        │ ──▶ │ claude · opus        │
     │ ○ waiting            │     │ ○ waiting            │
     │                      │     │                      │
     ╰──────────────────────╯     ╰──────────────────────╯

 enter or click: open step   ←/→ step   e edit waiting step   s stop   esc back   q quit
```

`e` on a waiting step edits its instructions for this run only. The runner reads the run's `workflow.md` before each step, so the change applies when the step starts. To keep a change for later runs, edit the workflow itself.

### Step

The details of one step, on the same screen:

```
 ← feat-login › Code                                                            ⠋ running 3m02s
 codex · gpt-6-astra                                                [ Live ]  Prompt   Artifact
────────────────────────────────────────────────────────────────────────────────────────────────
 Created branch feat-login
 Editing app/controllers/sessions_controller.rb
 Editing app/views/sessions/new.html.erb
 Running bin/rails test
 ...
────────────────────────────────────────────────────────────────────────────────────────────────
 esc back   tab Live/Prompt/Artifact   ↑/↓ scroll   ←/→ previous/next step   r retry   q quit
```

- **Live:** stdout and stderr in order, as the agent prints them. While the step runs, the view follows the end. Scroll up to pause; press End to follow again.
- **Prompt:** the full prompt the step received.
- **Artifact:** what the step handed to later steps. Empty until the step is done.

### New task

`n` in the overview opens this form for the selected project. Enter creates the workspace, starts the run, and zooms into the workspace. It does the same as `zimmer start`.

```
 New task in shop

   Task        Add a login page with email and password█
   Workflow  ▸ complex   Plan, code, review, improve, verify. For large or risky changes.
               simple    Plan, code, review. For small changes.
   Workspace   add-login-page

 enter start   tab next field   ctrl+e task in $EDITOR   esc cancel
```

`r` on a workspace row opens the same form without the Workspace field, and runs in that workspace.

### Builder

`e` in the overview lists the workflows of the selected project, with their step chains. `n` creates a new workflow: a name and a description, saved in `~/.zimmer/workflows/`. Enter or a click opens a workflow in the builder:

```
 ← Workflows › simple                                                           ✓ valid
 Plan, code, review. For small changes.

     ╭──────────────────────╮     ┏━━━━━━━━━━━━━━━━━━━━━━┓     ╭──────────────────────╮
     │ Plan                 │ ──▶ ┃ Code                 ┃ ──▶ │ Review               │
     │ claude · opus        │     ┃ codex · gpt-6-astra  ┃     │ claude · fable       │
     ╰──────────────────────╯     ┗━━━━━━━━━━━━━━━━━━━━━━┛     ╰──────────────────────╯

 Code  id code
   Agent         codex · gpt-6-astra
   Effort        medium (agent default)
   Artifact      Summary of the changes, the files changed, and the tests that ran.
   Instructions  Implement this plan in the current directory. Leave the changes uncommitted.
                 {{plan}}
   Next step     Review

 enter or click: edit step   a add step after the selected one   x delete   ←/→ step   esc back
```

The panel under the boxes shows the selected step. Enter or a click on a box opens the step form:

```
 Edit step Code

   Title         Code
   Description   one line for humans
   Agent         ‹ codex ›
   Model         agent default
   Effort        ‹ agent default ›
   Instructions  ┃ Implement this plan in the current directory. Leave the changes uncommitted.
                 ┃
                 ┃ {{plan}}
   Artifact      Summary of the changes, the files changed, and the tests that ran.
   Next step     ‹ Review ›

   Inputs for the instructions: {{task}} {{plan}}

 ctrl+s save   tab next field   ←/→ choose   ctrl+e instructions in $EDITOR   esc cancel
```

- **Agent** and **Effort** are choices: ←/→ changes them. The agents come from `agents.md`.
- **Instructions** take several lines; ctrl+e opens them in `$EDITOR`.
- **Artifact** is what the step hands to the next steps (see [Artifacts](#artifacts)).
- **Next step** lists the other steps of the workflow and `end of the workflow`. Picking a step moves it to run right after the step you edit; `end of the workflow` moves the step you edit to the end. The field shows only when the workflow has other steps.
- A shell step shows **Command** in place of Agent, Model, Effort, Instructions and Artifact.
- Renaming a step changes its id, and zimmer rewrites the `{{<old-id>}}` placeholders of the other steps.
- Each save writes the file and runs `check`. A box with an error turns red, and the panel lists the errors.

### New workspace

`w` in the overview asks for a name and creates a workspace in the selected project, as `zimmer workspace new` does. zimmer reports the copy files it copied or did not find.

### Keys and mouse

| View | Key | Mouse | Does |
|------|-----|-------|------|
| all | enter | click | Zoom in. |
| all | esc | click `←` | Zoom out. |
| all | / | | Jump to a workspace: type to filter. |
| all | q | | Quit the TUI. Runs keep going. |
| overview | ↑/↓ | click a row | Select a workspace. |
| overview | n | | New task: new workspace and run in the selected project. |
| overview | r | | New run in the selected workspace. |
| overview | e | | Workflows of the selected project. |
| overview | p | | Add a project: type its path. |
| overview | w | | New workspace in the selected project. |
| workspace | ←/→ | | Select a step. |
| workspace | e | | Edit the selected waiting step, for this run only. |
| workspace | s | | Stop the run. |
| workspace | r | | Resume a failed, stopped or stale run; otherwise start a new run here. |
| step | tab | click a tab | Switch Live, Prompt, Artifact. |
| step | ↑/↓, PgUp/PgDn | wheel | Scroll. |
| step | ←/→ | | Previous or next step. |
| step | r | | Resume the run from this failed step. |
| workflows | ↑/↓, enter | click a row | Select a workflow, open it in the builder. |
| workflows | n | | New workflow. |
| builder | ←/→, enter | click a box | Select a step, edit it. |
| builder | a | | Add a step after the selected one. |
| builder | x, x | | Delete the selected step (x twice). |
| form | tab / shift+tab | | Next / previous field. |
| form | ctrl+s | | Save. Enter also saves, except inside Instructions. |

Every mouse action also has a key. The TUI uses UTF-8 box characters and the 16 basic ANSI colors, so it works in any modern terminal: Ghostty, iTerm2, Terminal.app, kitty, WezTerm, Alacritty, Windows Terminal. Mouse clicks work where the terminal reports them; inside tmux, set `set -g mouse on`. `NO_COLOR=1` turns colors off.

## Commands

Commands that need a project or workspace take `-w <project>[/<workspace>]`. Without `-w`, zimmer uses the workspace that contains the current directory. `-w shop` means the `main` workspace of `shop`.

| Command | Does |
|---------|------|
| `zimmer` | Open the TUI. |
| `zimmer version` | Print the zimmer version. |
| `zimmer init` | Create `~/.zimmer` with example agents, workflows and `.gitignore`. |
| `zimmer project add <path> [--name <name>]` | Give zimmer access to a git repository. The name defaults to the folder name. |
| `zimmer project list` | Show projects, their workspaces and the status of each latest run. |
| `zimmer project rm <name>` | Forget a project. The folder, worktrees and runs stay on disk. |
| `zimmer workspace new <name> [--base <ref>]` | Create a worktree on a new branch `<name>` from `<ref>` (default: `HEAD` of the project folder), then copy the `copy` files. |
| `zimmer workspace rm <name> [--force]` | Remove the worktree with `git worktree remove`; git refuses when it has uncommitted changes or untracked files, unless `--force`. The branch and runs stay. |
| `zimmer start <workflow> "<task>" [--name <workspace>]` | Create a workspace for the task and start the run in it. |
| `zimmer run <workflow> "<task>"` | Start a run in the current workspace. |
| `zimmer runs` | List the runs of the current workspace with their status. |
| `zimmer resume <run-id>` | Continue a run from its first step that is not done. |
| `zimmer stop <run-id>` | Stop a run. The current step becomes `stopped`. |
| `zimmer list` | Show the workflows of the current project with descriptions and step chains. |
| `zimmer show <workflow>` | Draw the workflow boxes without running it. |
| `zimmer check <workflow>` | Validate the workflow and the agents it uses. Exit 0 = valid, 2 = invalid, with one line per error. |
| `zimmer new <workflow> --description "..." [--project] [--from "..."]` | Create a workflow: shared, or in the current project with `--project`. `--from` asks an agent to draft it from your description. |
| `zimmer step add <workflow> "<Title>" --agent <id> [--model <m>] [--effort <e>] [--description "..."] [--artifact "..."] [--after <step-id>] [--prompt "..."]` | Add a step at the end, or after `--after`. Without `--prompt`, opens `$EDITOR` for the instructions. |
| `zimmer step rm <workflow> <step-id>` | Remove a step. |
| `zimmer edit <workflow>` | Open the file in `$EDITOR`, then run `check`. |

`start`, `run` and `resume` take `--task-file <file>` in place of the task text. In a terminal, they start the run in the background and open the TUI on it. With `--plain`, or when stdout is not a terminal, the run stays in the foreground and prints one line per state change:

```
15:12:04 plan running
15:14:18 plan done 2m14s
15:14:18 code running
```

Exit codes: 0 every step done, 1 a step failed or was stopped, 2 zimmer refused to start (invalid workflow, or the workspace already has an active run).

## Runs

Each run is a directory under `runs/<project>/<workspace>/` that you can read with any editor:

```
runs/shop/add-login-page/2026-12-13-151204-complex/
├── run.md                 # frontmatter: workflow, status, runner pid, started. Body: the task.
├── workflow.md            # copy of the workflow at start; the runner reads it before each step
├── 01-plan.prompt.md      # the full prompt sent to the agent
├── 01-plan.md             # frontmatter: agent, model, status, duration, exit code. Body: the artifact.
├── 01-plan.log            # stdout and stderr together, in order (the Live tab)
├── 02-code.prompt.md
├── ...
└── runner.log             # runner output when the run started in the background
```

A run executes in its own process, the **runner**. The run directory is the only state: the runner writes it, and the TUI, `zimmer runs` and other windows read it.

- Step status: `waiting`, `running`, `done`, `failed`, `stopped`.
- `zimmer stop` sends SIGTERM to the runner, which stops the agent and its child processes.
- When `run.md` says `running` but its runner pid is gone (crash, reboot), zimmer shows the run as `stale`. `zimmer resume` continues it.
- `zimmer resume` skips steps with `status: done` and reads their artifacts from `NN-<step-id>.md`. To steer a failed run, edit a finished step's artifact, then resume: the steps that run again get your edited text.

## Releasing

Maintainers publish a version from a clean, pushed `main`:

```sh
scripts/release.sh 0.2.0
```

The script runs `go vet` and `go test`, creates and pushes the tag `v0.2.0`, creates the GitHub release with generated notes, and writes `Formula/zimmer.rb` in [anchietajunior/homebrew-tap](https://github.com/anchietajunior/homebrew-tap) with the sha256 of the tag archive. The formula builds zimmer from source and sets `zimmer version` with `-ldflags "-X main.version=<version>"`. When a step fails, run the same command again: it skips the steps that are done. It needs `gh` logged in with write access to both repositories.

## Not in v0.1

Parallel steps inside a workflow, loops (review → improve until the review is clean), human approval gates between steps, conditional steps, and browsing older runs in the TUI (use `zimmer runs`).
