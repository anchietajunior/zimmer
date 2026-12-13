package markdoc

import "strings"

type Document struct {
	Frontmatter string
	Preamble    string
	Sections    []Section
}

type Section struct {
	Heading string
	Config  string
	Body    string
}

func Parse(text string) Document {
	frontmatter, rest := SplitFrontmatter(text)
	preamble, sections := splitSections(rest)
	return Document{Frontmatter: frontmatter, Preamble: preamble, Sections: sections}
}

func SplitFrontmatter(text string) (frontmatter string, rest string) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return "", strings.Join(lines, "\n")
	}
	for index := 1; index < len(lines); index++ {
		if lines[index] == "---" {
			frontmatter = strings.Join(lines[1:index], "\n")
			rest = strings.Join(lines[index+1:], "\n")
			return frontmatter, rest
		}
	}
	return "", strings.Join(lines, "\n")
}

func splitSections(text string) (preamble string, sections []Section) {
	var preambleLines []string
	var current *sectionLines
	var collected []sectionLines
	insideFence := false

	for _, line := range strings.Split(text, "\n") {
		if isFenceLine(line) {
			insideFence = !insideFence
		}
		startsSection := !insideFence && strings.HasPrefix(line, "## ")
		if startsSection {
			collected = append(collected, sectionLines{heading: strings.TrimSpace(line[3:])})
			current = &collected[len(collected)-1]
			continue
		}
		if current == nil {
			preambleLines = append(preambleLines, line)
		} else {
			current.lines = append(current.lines, line)
		}
	}

	for _, raw := range collected {
		sections = append(sections, raw.toSection())
	}
	return strings.Trim(strings.Join(preambleLines, "\n"), "\n"), sections
}

type sectionLines struct {
	heading string
	lines   []string
}

func (raw sectionLines) toSection() Section {
	section := Section{Heading: raw.heading}
	firstContent := 0
	for firstContent < len(raw.lines) && strings.TrimSpace(raw.lines[firstContent]) == "" {
		firstContent++
	}
	if firstContent == len(raw.lines) || !isConfigFenceOpening(raw.lines[firstContent]) {
		section.Body = strings.Trim(strings.Join(raw.lines, "\n"), "\n")
		return section
	}
	for closing := firstContent + 1; closing < len(raw.lines); closing++ {
		if isFenceLine(raw.lines[closing]) {
			section.Config = strings.Join(raw.lines[firstContent+1:closing], "\n")
			section.Body = strings.Trim(strings.Join(raw.lines[closing+1:], "\n"), "\n")
			return section
		}
	}
	section.Body = strings.Trim(strings.Join(raw.lines, "\n"), "\n")
	return section
}

func isFenceLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "```")
}

func isConfigFenceOpening(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "```yaml" || trimmed == "```yml"
}

func (document Document) String() string {
	var builder strings.Builder
	if strings.TrimSpace(document.Frontmatter) != "" {
		builder.WriteString("---\n")
		builder.WriteString(strings.TrimRight(document.Frontmatter, "\n"))
		builder.WriteString("\n---\n")
	}
	if document.Preamble != "" {
		builder.WriteString("\n" + document.Preamble + "\n")
	}
	for _, section := range document.Sections {
		builder.WriteString("\n## " + section.Heading + "\n")
		if strings.TrimSpace(section.Config) != "" {
			builder.WriteString("```yaml\n")
			builder.WriteString(strings.TrimRight(section.Config, "\n"))
			builder.WriteString("\n```\n")
		}
		if section.Body != "" {
			builder.WriteString(section.Body + "\n")
		}
	}
	return builder.String()
}
