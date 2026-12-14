package config

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var placeholderPattern = regexp.MustCompile(`\{\{\s*([a-z0-9_-]+)\s*\}\}`)

func Placeholders(text string) []string {
	var names []string
	for _, match := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	return names
}

func FillPlaceholders(text string, values map[string]string) string {
	return placeholderPattern.ReplaceAllStringFunc(text, func(placeholder string) string {
		name := placeholderPattern.FindStringSubmatch(placeholder)[1]
		value, known := values[name]
		if !known {
			return placeholder
		}
		return value
	})
}

func renamePlaceholder(text string, from string, to string) string {
	return placeholderPattern.ReplaceAllStringFunc(text, func(placeholder string) string {
		if placeholderPattern.FindStringSubmatch(placeholder)[1] != from {
			return placeholder
		}
		return "{{" + to + "}}"
	})
}

func Slug(text string) string {
	var builder strings.Builder
	separatorPending := false
	for _, character := range norm.NFD.String(strings.ToLower(text)) {
		if unicode.Is(unicode.Mn, character) {
			continue
		}
		isAllowed := (character >= 'a' && character <= 'z') || (character >= '0' && character <= '9')
		if !isAllowed {
			separatorPending = builder.Len() > 0
			continue
		}
		if separatorPending {
			builder.WriteByte('-')
			separatorPending = false
		}
		builder.WriteRune(character)
	}
	return builder.String()
}

func ShortSlug(text string, maxLength int) string {
	slug := Slug(text)
	if len(slug) <= maxLength {
		return slug
	}
	cut := slug[:maxLength]
	cutsInsideWord := slug[maxLength] != '-'
	if lastSeparator := strings.LastIndex(cut, "-"); cutsInsideWord && lastSeparator > 0 {
		cut = cut[:lastSeparator]
	}
	return strings.TrimSuffix(cut, "-")
}
