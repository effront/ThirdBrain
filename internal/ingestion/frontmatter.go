package ingestion

import (
	"strings"

	"gopkg.in/yaml.v3"
)

// Frontmatter holds structured metadata parsed from YAML frontmatter
// in markdown files (e.g. AnarCry knowledge-base).
type Frontmatter struct {
	ID       string `yaml:"id"`
	Title    string `yaml:"title"`
	Module   string `yaml:"module"`
	Severity string `yaml:"severity"`
	CWEID    string `yaml:"cwe_id"`
	CWETitle string `yaml:"cwe_title"`
	CVSS     string `yaml:"cvss_vector"`
	VRTID    string `yaml:"vrt_id"`
}

// ParseFrontmatter splits markdown content into optional YAML frontmatter
// and the remaining body. Returns nil Frontmatter if no valid frontmatter
// is present. The body is always returned (the full content if no frontmatter).
func ParseFrontmatter(content string) (*Frontmatter, string) {
	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "---") {
		return nil, content
	}

	// Find the closing --- delimiter after the opening one.
	rest := trimmed[3:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return nil, content
	}

	yamlBlock := rest[:idx]
	body := strings.TrimSpace(rest[idx+4:])

	var fm Frontmatter
	if err := yaml.Unmarshal([]byte(yamlBlock), &fm); err != nil {
		return nil, content
	}

	if fm.ID == "" && fm.Title == "" && fm.CWEID == "" {
		return nil, content
	}

	return &fm, body
}
