package tui

import (
	"strconv"
	"strings"
	"time"

	"github.com/anchietajunior/zimmer/internal/runner"
	"github.com/charmbracelet/lipgloss"
)

var (
	accentStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	mutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	boldStyle    = lipgloss.NewStyle().Bold(true)
	doneStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	failedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	runningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	activeTab    = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("6"))
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func statusIcon(status runner.Status, frame int) string {
	switch status {
	case runner.StatusDone:
		return doneStyle.Render("✓")
	case runner.StatusFailed:
		return failedStyle.Render("✗")
	case runner.StatusRunning:
		return runningStyle.Render(spinnerFrames[frame%len(spinnerFrames)])
	case runner.StatusStopped:
		return mutedStyle.Render("■")
	case runner.StatusStale:
		return runningStyle.Render("?")
	default:
		return mutedStyle.Render("○")
	}
}

func stepStatus(run runner.Run, state runner.StepState) runner.Status {
	if state.Record.Status == runner.StatusRunning && run.Status() == runner.StatusStale {
		return runner.StatusStale
	}
	return state.Record.Status
}

func stepStatusText(run runner.Run, index int, frame int, now time.Time) string {
	state := run.Steps[index]
	status := stepStatus(run, state)
	icon := statusIcon(status, frame)
	switch status {
	case runner.StatusRunning:
		return icon + " " + runningStyle.Render("running "+runner.FormatDuration(now.Sub(state.Record.Started)))
	case runner.StatusDone:
		return icon + " " + doneStyle.Render("done "+runner.FormatDuration(state.Record.Finished.Sub(state.Record.Started)))
	case runner.StatusFailed:
		text := "failed"
		if state.Record.ExitCode != nil {
			text += " (exit " + strconv.Itoa(*state.Record.ExitCode) + ")"
		}
		return icon + " " + failedStyle.Render(text)
	case runner.StatusWaiting:
		if index > 0 && run.Status() == runner.StatusRunning {
			return icon + " " + mutedStyle.Render("waiting for "+run.Steps[index-1].Step.Title)
		}
		return icon + " " + mutedStyle.Render("waiting")
	default:
		return icon + " " + mutedStyle.Render(string(status))
	}
}

func runStatusText(run runner.Run, frame int, now time.Time) string {
	status := run.Status()
	switch status {
	case runner.StatusRunning:
		return statusIcon(status, frame) + " " + runningStyle.Render("running "+runner.FormatDuration(now.Sub(run.Info.Started)))
	case runner.StatusDone:
		return doneStyle.Render("done")
	case runner.StatusFailed:
		return failedStyle.Render("failed")
	case runner.StatusWaiting:
		return mutedStyle.Render("starting")
	default:
		return mutedStyle.Render(string(status))
	}
}

func spread(left string, right string, width int) string {
	space := width - lipgloss.Width(left) - lipgloss.Width(right)
	if space < 1 {
		space = 1
	}
	return left + strings.Repeat(" ", space) + right
}

func padRight(text string, width int) string {
	return text + strings.Repeat(" ", max(width-lipgloss.Width(text), 0))
}
