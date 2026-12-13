package runner

import (
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func ReadLogTail(path string, maxBytes int64) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	offset := max(info.Size()-maxBytes, 0)
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return ""
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return ""
	}
	return cleanTerminalOutput(string(content))
}

func LastOutputLine(path string) string {
	lines := strings.Split(ReadLogTail(path, 4096), "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		if line := strings.TrimSpace(lines[index]); line != "" {
			return line
		}
	}
	return ""
}

func cleanTerminalOutput(text string) string {
	text = ansi.Strip(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}
