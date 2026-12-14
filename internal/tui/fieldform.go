package tui

import (
	"slices"
	"strings"

	"github.com/anchietajunior/zimmer/internal/project"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	formLabelWidth  = 14
	formValueColumn = 3 + formLabelWidth
	longTextHeight  = 6
)

type fieldKind int

const (
	fieldKindText fieldKind = iota
	fieldKindChoice
	fieldKindLongText
)

type choiceOption struct {
	value string
	label string
}

type formField struct {
	key     string
	label   string
	kind    fieldKind
	text    textinput.Model
	area    textarea.Model
	options []choiceOption
	picked  int
}

type formPurpose int

const (
	purposeNewWorkspace formPurpose = iota
	purposeNewWorkflow
	purposeStep
)

type fieldForm struct {
	purpose formPurpose
	title   string
	note    string
	fields  []formField
	focused int
	project project.Project
	stepID  string
	afterID string
}

func newTextField(key string, label string, value string, placeholder string) formField {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = placeholder
	input.SetValue(value)
	return formField{key: key, label: label, kind: fieldKindText, text: input}
}

func newChoiceField(key string, label string, options []choiceOption, value string) formField {
	picked := slices.IndexFunc(options, func(option choiceOption) bool { return option.value == value })
	if picked == -1 {
		options = append(options, choiceOption{value: value, label: value})
		picked = len(options) - 1
	}
	return formField{key: key, label: label, kind: fieldKindChoice, options: options, picked: picked}
}

func newLongTextField(key string, label string, value string, width int) formField {
	area := textarea.New()
	area.ShowLineNumbers = false
	area.FocusedStyle.CursorLine = lipgloss.NewStyle()
	area.SetWidth(width)
	area.SetHeight(longTextHeight)
	area.SetValue(value)
	return formField{key: key, label: label, kind: fieldKindLongText, area: area}
}

func (form *fieldForm) focus(index int) {
	form.focused = index
	for position := range form.fields {
		field := &form.fields[position]
		switch field.kind {
		case fieldKindText:
			field.text.Blur()
			if position == index {
				field.text.Focus()
			}
		case fieldKindLongText:
			field.area.Blur()
			if position == index {
				field.area.Focus()
			}
		}
	}
}

func (form fieldForm) has(key string) bool {
	return slices.ContainsFunc(form.fields, func(field formField) bool { return field.key == key })
}

func (form fieldForm) value(key string) string {
	for _, field := range form.fields {
		if field.key != key {
			continue
		}
		switch field.kind {
		case fieldKindChoice:
			return field.options[field.picked].value
		case fieldKindLongText:
			return strings.TrimSpace(field.area.Value())
		default:
			return strings.TrimSpace(field.text.Value())
		}
	}
	return ""
}

func (form *fieldForm) applyEditorResult(msg editorDoneMsg) {
	if msg.err != nil {
		return
	}
	for index := range form.fields {
		if form.fields[index].kind == fieldKindLongText {
			form.fields[index].area.SetValue(strings.TrimSpace(msg.text))
		}
	}
}

func (form fieldForm) hints() string {
	if form.has(fieldKeyInstructions) {
		return "ctrl+s save   tab next field   ←/→ choose   ctrl+e instructions in $EDITOR   esc cancel"
	}
	return "enter save   tab next field   esc cancel"
}

func (form fieldForm) view() []string {
	lines := []string{" " + boldStyle.Render(form.title), ""}
	for index, field := range form.fields {
		focused := index == form.focused
		labelStyle := mutedStyle
		if focused {
			labelStyle = accentStyle
		}
		label := labelStyle.Render("   " + padRight(field.label, formLabelWidth))
		switch field.kind {
		case fieldKindChoice:
			lines = append(lines, label+field.choiceView(focused))
		case fieldKindLongText:
			for position, line := range strings.Split(field.area.View(), "\n") {
				if position == 0 {
					lines = append(lines, label+line)
				} else {
					lines = append(lines, strings.Repeat(" ", formValueColumn)+line)
				}
			}
		default:
			lines = append(lines, label+field.text.View())
		}
	}
	if form.note != "" {
		lines = append(lines, "", mutedStyle.Render("   "+form.note))
	}
	return lines
}

func (field formField) choiceView(focused bool) string {
	text := "‹ " + field.options[field.picked].label + " ›"
	if focused {
		return accentStyle.Render(text)
	}
	return text
}

func (model Model) updateFieldForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	form := &model.form
	field := &form.fields[form.focused]
	key := msg.String()
	isLongText := field.kind == fieldKindLongText
	fieldCount := len(form.fields)
	switch {
	case key == "tab" || (key == "down" && !isLongText):
		form.focus((form.focused + 1) % fieldCount)
		return model, nil
	case key == "shift+tab" || (key == "up" && !isLongText):
		form.focus((form.focused + fieldCount - 1) % fieldCount)
		return model, nil
	case key == "ctrl+s" || (key == "enter" && !isLongText):
		return model.submitFieldForm()
	case key == "ctrl+e" && form.has(fieldKeyInstructions):
		return model, openEditorCmd(form.value(fieldKeyInstructions))
	}

	var command tea.Cmd
	switch field.kind {
	case fieldKindChoice:
		optionCount := len(field.options)
		switch key {
		case "left", "h":
			field.picked = (field.picked + optionCount - 1) % optionCount
		case "right", "l", " ":
			field.picked = (field.picked + 1) % optionCount
		}
	case fieldKindLongText:
		field.area, command = field.area.Update(msg)
	default:
		field.text, command = field.text.Update(msg)
	}
	return model, command
}

func (model Model) forwardToFieldForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	field := &model.form.fields[model.form.focused]
	var command tea.Cmd
	switch field.kind {
	case fieldKindText:
		field.text, command = field.text.Update(msg)
	case fieldKindLongText:
		field.area, command = field.area.Update(msg)
	}
	return model, command
}

func (model Model) submitFieldForm() (tea.Model, tea.Cmd) {
	switch model.form.purpose {
	case purposeNewWorkspace:
		model.overlay = overlayNone
		return model, newWorkspaceCmd(model.form.project, model.form.value(fieldKeyName))
	case purposeNewWorkflow:
		model.createWorkflowFromForm()
	default:
		model.saveStepForm()
	}
	return model, nil
}
