package ingestion

import (
	"strings"
	"testing"
)

func TestParseMarkdown_Headings(t *testing.T) {
	md := `# Introduction

Welcome to the guide.

## Getting Started

First steps here.

### Prerequisites

You need Go installed.

## Advanced Topics

Deep dive content.`

	sections := ParseMarkdown(md)

	tests := []struct {
		index   int
		level   int
		heading string
		bodyHas string
	}{
		{0, 1, "Introduction", "Welcome to the guide."},
		{1, 2, "Getting Started", "First steps here."},
		{2, 3, "Prerequisites", "You need Go installed."},
		{3, 2, "Advanced Topics", "Deep dive content."},
	}

	if len(sections) != len(tests) {
		t.Fatalf("got %d sections, want %d", len(sections), len(tests))
	}

	for _, tt := range tests {
		sec := sections[tt.index]
		if sec.Level != tt.level {
			t.Errorf("section[%d].Level = %d, want %d", tt.index, sec.Level, tt.level)
		}
		if sec.Heading != tt.heading {
			t.Errorf("section[%d].Heading = %q, want %q", tt.index, sec.Heading, tt.heading)
		}
		if !strings.Contains(sec.Body, tt.bodyHas) {
			t.Errorf("section[%d].Body missing %q", tt.index, tt.bodyHas)
		}
	}
}

func TestParseMarkdown_CodeBlocks(t *testing.T) {
	md := "# Config\n\nSome text.\n\n```yaml\n# This is not a heading\nkey: value\n```\n\nMore text."

	sections := ParseMarkdown(md)
	if len(sections) != 1 {
		t.Fatalf("got %d sections, want 1 (code block should not cause a split)", len(sections))
	}

	sec := sections[0]
	if sec.Heading != "Config" {
		t.Errorf("heading = %q, want %q", sec.Heading, "Config")
	}
	if !strings.Contains(sec.Body, "# This is not a heading") {
		t.Error("code block content was lost or caused a split")
	}
	if !strings.Contains(sec.Body, "More text.") {
		t.Error("text after code block was lost")
	}
}

func TestParseMarkdown_NoHeadings(t *testing.T) {
	md := "Just a paragraph.\n\nAnother paragraph."
	sections := ParseMarkdown(md)
	if len(sections) != 1 {
		t.Fatalf("got %d sections, want 1", len(sections))
	}
	if sections[0].Level != 0 {
		t.Errorf("level = %d, want 0", sections[0].Level)
	}
}

func TestParseMarkdown_NestedCodeFence(t *testing.T) {
	md := "# Title\n\n```go\nfunc main() {\n\t// ## not a heading\n}\n```"
	sections := ParseMarkdown(md)
	if len(sections) != 1 {
		t.Fatalf("got %d sections, want 1", len(sections))
	}
	if !strings.Contains(sections[0].Body, "## not a heading") {
		t.Error("content inside code fence was incorrectly treated as heading")
	}
}

func TestChunkSections_BasicSplit(t *testing.T) {
	sections := []Section{
		{Level: 1, Heading: "Security", Body: "Authentication is required."},
		{Level: 2, Heading: "OIDC", Body: "Use OIDC for SSO."},
	}

	cfg := DefaultChunkConfig()
	chunks, err := ChunkSections(sections, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}

	if chunks[0].HeadingPath != "Security" {
		t.Errorf("chunk[0].HeadingPath = %q, want %q", chunks[0].HeadingPath, "Security")
	}
	if chunks[1].HeadingPath != "Security > OIDC" {
		t.Errorf("chunk[1].HeadingPath = %q, want %q", chunks[1].HeadingPath, "Security > OIDC")
	}
	if chunks[0].Ordinal != 0 || chunks[1].Ordinal != 1 {
		t.Error("ordinals should start at 0 and increment")
	}
}

func TestChunkSections_LargeSection(t *testing.T) {
	var paragraphs []string
	for i := 0; i < 50; i++ {
		paragraphs = append(paragraphs, "This is a paragraph with enough words to consume tokens in the budget for testing purposes and verification of the splitting logic.")
	}
	body := strings.Join(paragraphs, "\n\n")

	sections := []Section{
		{Level: 1, Heading: "Large", Body: body},
	}

	cfg := DefaultChunkConfig()
	chunks, err := ChunkSections(sections, cfg)
	if err != nil {
		t.Fatal(err)
	}

	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks for large section, got %d", len(chunks))
	}

	for i, c := range chunks {
		if c.TokenCount > cfg.MaxTokens {
			t.Errorf("chunk[%d] token count %d exceeds max %d", i, c.TokenCount, cfg.MaxTokens)
		}
		if c.Ordinal != i {
			t.Errorf("chunk[%d].Ordinal = %d, want %d", i, c.Ordinal, i)
		}
	}
}

func TestChunkSections_ExceedsMax(t *testing.T) {
	longWord := strings.Repeat("word ", 500)
	sections := []Section{
		{Level: 1, Heading: "Huge", Body: longWord},
	}

	cfg := ChunkConfig{MaxTokens: 10, OverlapTokens: 0, HeadingMargin: 0}
	_, err := ChunkSections(sections, cfg)
	if err == nil {
		t.Fatal("expected error for unsplittable content exceeding max tokens")
	}
}

func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		text string
		want int
	}{
		{"", 0},
		{"hello", 2},
		{"one two three four five", 7},
	}

	for _, tt := range tests {
		got := EstimateTokens(tt.text)
		if got != tt.want {
			t.Errorf("EstimateTokens(%q) = %d, want %d", tt.text, got, tt.want)
		}
	}
}

func TestDetectLanguage_Portuguese(t *testing.T) {
	text := "Esta vulnerabilidade de seguranca pode ser explorada para obter acesso nao autorizado ao sistema."
	lang := DetectLanguage(text)
	if lang != "pt" {
		t.Errorf("DetectLanguage(pt text) = %q, want %q", lang, "pt")
	}
}

func TestDetectLanguage_English(t *testing.T) {
	text := "This vulnerability could be exploited through the authentication bypass which was discovered during the security audit."
	lang := DetectLanguage(text)
	if lang != "en" {
		t.Errorf("DetectLanguage(en text) = %q, want %q", lang, "en")
	}
}

func TestDetectLanguage_Mixed(t *testing.T) {
	text := "CVE-2024-1234 buffer overflow 0x41414141"
	lang := DetectLanguage(text)
	if lang != "und" && lang != "en" {
		t.Errorf("DetectLanguage(mixed) = %q, want 'und' or 'en'", lang)
	}
}

func TestLanguageToTsConfig(t *testing.T) {
	tests := []struct {
		lang string
		want string
	}{
		{"pt", "portuguese"},
		{"en", "english"},
		{"und", "simple_unaccent"},
		{"", "simple_unaccent"},
	}

	for _, tt := range tests {
		got := LanguageToTsConfig(tt.lang)
		if got != tt.want {
			t.Errorf("LanguageToTsConfig(%q) = %q, want %q", tt.lang, got, tt.want)
		}
	}
}

func TestExtractIdentifiers_CVE(t *testing.T) {
	text := "Found CVE-2024-12345 in the scan results."
	matches := ExtractIdentifiers(text)

	var found bool
	for _, m := range matches {
		if m.Type == "CVE" && m.Value == "CVE-2024-12345" {
			found = true
		}
	}
	if !found {
		t.Error("expected CVE-2024-12345 to be extracted")
	}
}

func TestExtractIdentifiers_Multiple(t *testing.T) {
	text := "Advisory GHSA-abcd-efgh-ijkl affects CWE-79 and CVE-2023-99999. See pkg:golang/github.com/example/lib@v1.2.3 for fix."
	matches := ExtractIdentifiers(text)

	types := map[string]bool{}
	for _, m := range matches {
		types[m.Type] = true
	}

	for _, expected := range []string{"CVE", "CWE", "GHSA", "PURL"} {
		if !types[expected] {
			t.Errorf("missing identifier type %q", expected)
		}
	}
}

func TestExtractIdentifiers_Empty(t *testing.T) {
	matches := ExtractIdentifiers("No identifiers here.")
	if len(matches) != 0 {
		t.Errorf("expected 0 matches, got %d", len(matches))
	}
}
