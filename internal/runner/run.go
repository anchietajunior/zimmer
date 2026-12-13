package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/anchietajunior/zimmer/internal/markdoc"
	"go.yaml.in/yaml/v3"
)

type Status string

const (
	StatusWaiting Status = "waiting"
	StatusRunning Status = "running"
	StatusDone    Status = "done"
	StatusFailed  Status = "failed"
	StatusStopped Status = "stopped"
	StatusStale   Status = "stale"
)

const (
	runFileName      = "run.md"
	workflowFileName = "workflow.md"
	runnerLogName    = "runner.log"
)

type Target struct {
	Project   string
	Workspace string
	Dir       string
}

type RunInfo struct {
	Workflow  string    `yaml:"workflow"`
	Project   string    `yaml:"project"`
	Workspace string    `yaml:"workspace"`
	Dir       string    `yaml:"dir"`
	Status    Status    `yaml:"status"`
	PID       int       `yaml:"pid,omitempty"`
	Started   time.Time `yaml:"started"`
	Finished  time.Time `yaml:"finished,omitempty"`
}

type StepRecord struct {
	Step     string    `yaml:"step"`
	Title    string    `yaml:"title"`
	Agent    string    `yaml:"agent,omitempty"`
	Model    string    `yaml:"model,omitempty"`
	Status   Status    `yaml:"status"`
	Started  time.Time `yaml:"started,omitempty"`
	Finished time.Time `yaml:"finished,omitempty"`
	ExitCode *int      `yaml:"exit_code,omitempty"`
	Artifact string    `yaml:"-"`
}

type Run struct {
	ID       string
	Dir      string
	Info     RunInfo
	Task     string
	Workflow config.Workflow
	Steps    []StepState
}

type StepState struct {
	Step   config.Step
	Record StepRecord
	Files  StepFiles
}

type StepFiles struct {
	Record       string
	Prompt       string
	Log          string
	ArtifactFile string
}

func stepFiles(runDir string, index int, stepID string) StepFiles {
	prefix := filepath.Join(runDir, fmt.Sprintf("%02d-%s", index+1, stepID))
	return StepFiles{
		Record:       prefix + ".md",
		Prompt:       prefix + ".prompt.md",
		Log:          prefix + ".log",
		ArtifactFile: prefix + ".final.md",
	}
}

func RunsDir(home config.Home, projectName string, workspaceName string) string {
	return filepath.Join(home.RunsDir(), projectName, workspaceName)
}

func Create(home config.Home, target Target, workflow config.Workflow, task string, now time.Time) (string, error) {
	workflowContent, err := os.ReadFile(workflow.Path)
	if err != nil {
		return "", err
	}
	parent := RunsDir(home, target.Project, target.Workspace)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	runDir, err := makeUniqueRunDir(parent, now.Format("2006-01-02-150405")+"-"+workflow.Name)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(runDir, workflowFileName), workflowContent, 0o644); err != nil {
		return "", err
	}
	info := RunInfo{
		Workflow:  workflow.Name,
		Project:   target.Project,
		Workspace: target.Workspace,
		Dir:       target.Dir,
		Status:    StatusWaiting,
		Started:   now,
	}
	return runDir, writeRunInfo(runDir, info, task)
}

func makeUniqueRunDir(parent string, baseName string) (string, error) {
	candidate := filepath.Join(parent, baseName)
	for attempt := 2; ; attempt++ {
		err := os.Mkdir(candidate, 0o755)
		if err == nil {
			return candidate, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		candidate = filepath.Join(parent, fmt.Sprintf("%s-%d", baseName, attempt))
	}
}

func Load(runDir string) (Run, error) {
	info := RunInfo{}
	task, err := readFrontmatterFile(filepath.Join(runDir, runFileName), &info)
	if err != nil {
		return Run{}, err
	}
	workflow, err := loadRunWorkflow(runDir, info.Workflow)
	if err != nil {
		return Run{}, err
	}
	run := Run{ID: filepath.Base(runDir), Dir: runDir, Info: info, Task: task, Workflow: workflow}
	for index, step := range workflow.Steps {
		files := stepFiles(runDir, index, step.ID)
		record, found := readStepRecord(files.Record)
		if !found {
			record = StepRecord{Step: step.ID, Title: step.Title, Agent: step.Agent, Model: step.Model, Status: StatusWaiting}
		}
		run.Steps = append(run.Steps, StepState{Step: step, Record: record, Files: files})
	}
	return run, nil
}

func loadRunWorkflow(runDir string, name string) (config.Workflow, error) {
	content, err := os.ReadFile(filepath.Join(runDir, workflowFileName))
	if err != nil {
		return config.Workflow{}, err
	}
	workflow, err := config.ParseWorkflow(name, string(content))
	workflow.Path = filepath.Join(runDir, workflowFileName)
	return workflow, err
}

func readStepRecord(path string) (StepRecord, bool) {
	record := StepRecord{}
	body, err := readFrontmatterFile(path, &record)
	if err != nil {
		return StepRecord{}, false
	}
	record.Artifact = body
	return record, true
}

func List(home config.Home, projectName string, workspaceName string) ([]Run, error) {
	parent := RunsDir(home, projectName, workspaceName)
	runIDs, err := runIDsNewestFirst(parent)
	if err != nil {
		return nil, err
	}
	var runs []Run
	for _, runID := range runIDs {
		run, err := Load(filepath.Join(parent, runID))
		if err != nil {
			continue
		}
		runs = append(runs, run)
	}
	return runs, nil
}

func Latest(home config.Home, projectName string, workspaceName string) (*Run, error) {
	parent := RunsDir(home, projectName, workspaceName)
	runIDs, err := runIDsNewestFirst(parent)
	if err != nil {
		return nil, err
	}
	for _, runID := range runIDs {
		run, err := Load(filepath.Join(parent, runID))
		if err == nil {
			return &run, nil
		}
	}
	return nil, nil
}

func runIDsNewestFirst(parent string) ([]string, error) {
	entries, err := os.ReadDir(parent)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var runIDs []string
	for _, entry := range entries {
		if entry.IsDir() {
			runIDs = append(runIDs, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(runIDs)))
	return runIDs, nil
}

func Find(home config.Home, projectName string, workspaceName string, runID string) (Run, error) {
	runDir := filepath.Join(RunsDir(home, projectName, workspaceName), runID)
	if _, err := os.Stat(runDir); err != nil {
		return Run{}, fmt.Errorf("workspace %s/%s has no run %q", projectName, workspaceName, runID)
	}
	return Load(runDir)
}

func Active(home config.Home, projectName string, workspaceName string) (*Run, error) {
	latest, err := Latest(home, projectName, workspaceName)
	if err != nil || latest == nil || latest.Status() != StatusRunning {
		return nil, err
	}
	return latest, nil
}

func (run Run) Status() Status {
	if run.Info.Status == StatusRunning && !processAlive(run.Info.PID) {
		return StatusStale
	}
	return run.Info.Status
}

func (run Run) CurrentStepIndex() int {
	for index, state := range run.Steps {
		if state.Record.Status != StatusDone {
			return index
		}
	}
	return -1
}

func (run Run) CanResume() bool {
	status := run.Status()
	return status == StatusFailed || status == StatusStopped || status == StatusStale
}

func writeRunInfo(runDir string, info RunInfo, task string) error {
	return writeFrontmatterFile(filepath.Join(runDir, runFileName), info, task)
}

func readFrontmatterFile(path string, meta any) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	frontmatter, body := markdoc.SplitFrontmatter(string(content))
	if err := yaml.Unmarshal([]byte(frontmatter), meta); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return strings.Trim(body, "\n"), nil
}

func writeFrontmatterFile(path string, meta any, body string) error {
	frontmatter, err := yaml.Marshal(meta)
	if err != nil {
		return err
	}
	content := "---\n" + string(frontmatter) + "---\n" + body
	if body != "" && !strings.HasSuffix(body, "\n") {
		content += "\n"
	}
	return writeFileAtomically(path, []byte(content))
}

func writeFileAtomically(path string, content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".zimmer-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(content); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temporary.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}
