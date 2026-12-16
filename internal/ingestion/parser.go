package ingestion

import "strings"

// Section represents a structural unit extracted from a Markdown document.
type Section struct {
	Level   int
	Heading string
	Body    string
	RawText string
}

// ParseMarkdown splits Markdown content into sections by heading markers.
// It preserves heading hierarchy and does not split inside fenced code blocks.
func ParseMarkdown(content string) []Section {
	lines := strings.Split(content, "\n")
	var sections []Section
	var bodyLines []string
	currentLevel := 0
	currentHeading := ""
	inFence := false

	flush := func() {
		body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
		if currentHeading == "" && body == "" {
			bodyLines = nil
			return
		}
		raw := body
		if currentHeading != "" {
			prefix := strings.Repeat("#", currentLevel) + " " + currentHeading
			if body != "" {
				raw = prefix + "\n" + body
			} else {
				raw = prefix
			}
		}
		sections = append(sections, Section{
			Level:   currentLevel,
			Heading: currentHeading,
			Body:    body,
			RawText: raw,
		})
		bodyLines = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			bodyLines = append(bodyLines, line)
			continue
		}

		if inFence {
			bodyLines = append(bodyLines, line)
			continue
		}

		if level := headingLevel(trimmed); level > 0 {
			flush()
			currentLevel = level
			currentHeading = strings.TrimSpace(trimmed[level+1:])
			continue
		}

		bodyLines = append(bodyLines, line)
	}

	flush()
	return sections
}

func headingLevel(line string) int {
	if !strings.HasPrefix(line, "#") {
		return 0
	}
	level := 0
	for _, ch := range line {
		if ch == '#' {
			level++
		} else {
			break
		}
	}
	if level > 6 {
		return 0
	}
	if level >= len(line) || line[level] != ' ' {
		return 0
	}
	return level
}
