package tui

import (
	"strings"

	"github.com/anchietajunior/zimmer/internal/config"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	boxInnerWidth = 22
	boxWidth      = boxInnerWidth + 2
	boxGapWidth   = 5
	boxLeadWidth  = 5
)

type box struct {
	lines    []string
	selected bool
}

type rect struct {
	x, y, width, height int
}

func (area rect) contains(x int, y int) bool {
	return x >= area.x && x < area.x+area.width && y >= area.y && y < area.y+area.height
}

type borderSet struct {
	topLeft, topRight, bottomLeft, bottomRight, horizontal, vertical string
}

var (
	roundedBorder = borderSet{"╭", "╮", "╰", "╯", "─", "│"}
	heavyBorder   = borderSet{"┏", "┓", "┗", "┛", "━", "┃"}
)

func renderBox(item box) []string {
	border := roundedBorder
	borderStyle := mutedStyle
	if item.selected {
		border = heavyBorder
		borderStyle = accentStyle
	}
	contentWidth := boxInnerWidth - 1
	lines := []string{borderStyle.Render(border.topLeft + strings.Repeat(border.horizontal, boxInnerWidth) + border.topRight)}
	for _, line := range item.lines {
		fitted := ansi.Truncate(line, contentWidth, "…")
		padding := strings.Repeat(" ", max(contentWidth-lipgloss.Width(fitted), 0))
		lines = append(lines, borderStyle.Render(border.vertical)+" "+fitted+padding+borderStyle.Render(border.vertical))
	}
	lines = append(lines, borderStyle.Render(border.bottomLeft+strings.Repeat(border.horizontal, boxInnerWidth)+border.bottomRight))
	return lines
}

func renderBoxGrid(items []box, width int, top int) ([]string, []rect) {
	if len(items) == 0 {
		return nil, nil
	}
	perRow := max((width-boxLeadWidth+boxGapWidth)/(boxWidth+boxGapWidth), 1)
	arrow := mutedStyle.Render(" ──▶ ")
	blank := strings.Repeat(" ", boxGapWidth)

	var lines []string
	var areas []rect
	for rowStart := 0; rowStart < len(items); rowStart += perRow {
		rowItems := items[rowStart:min(rowStart+perRow, len(items))]
		rendered := make([][]string, len(rowItems))
		for index, item := range rowItems {
			rendered[index] = renderBox(item)
		}
		height := len(rendered[0])
		arrowLine := (height - 1) / 2
		rowTop := top + len(lines)

		for lineIndex := 0; lineIndex < height; lineIndex++ {
			var builder strings.Builder
			if rowStart > 0 && lineIndex == arrowLine {
				builder.WriteString(arrow)
			} else {
				builder.WriteString(blank)
			}
			for index, boxLines := range rendered {
				if index > 0 && lineIndex == arrowLine {
					builder.WriteString(arrow)
				} else if index > 0 {
					builder.WriteString(blank)
				}
				builder.WriteString(boxLines[lineIndex])
			}
			lines = append(lines, builder.String())
		}
		for index := range rowItems {
			areas = append(areas, rect{
				x:      boxLeadWidth + index*(boxWidth+boxGapWidth),
				y:      rowTop,
				width:  boxWidth,
				height: height,
			})
		}
	}
	return lines, areas
}

func agentLabel(step config.Step, model string) string {
	if step.IsShell() {
		return "shell · " + step.Run
	}
	if model == "" {
		return step.Agent
	}
	return step.Agent + " · " + model
}

func RenderWorkflow(workflow config.Workflow, agents []config.Agent, width int) string {
	items := make([]box, len(workflow.Steps))
	for index, step := range workflow.Steps {
		model := step.Model
		if agent, found := config.FindAgent(agents, step.Agent); found && model == "" {
			model = agent.Model
		}
		items[index] = box{lines: []string{boldStyle.Render(step.Title), mutedStyle.Render(agentLabel(step, model))}}
	}
	lines, _ := renderBoxGrid(items, width, 0)
	return strings.Join(lines, "\n")
}
