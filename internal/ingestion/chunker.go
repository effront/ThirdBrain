package ingestion

import (
	"fmt"
	"math"
	"strings"

	"github.com/effront/ThirdBrain/internal/knowledge"
)

// ChunkConfig controls structural chunking behavior.
type ChunkConfig struct {
	MaxTokens     int
	OverlapTokens int
	HeadingMargin int
}

// DefaultChunkConfig returns the PRD-mandated defaults for e5-small
// (512 max_seq_length - 62 heading margin = 450 max tokens).
func DefaultChunkConfig() ChunkConfig {
	return ChunkConfig{
		MaxTokens:     450,
		OverlapTokens: 50,
		HeadingMargin: 62,
	}
}

// EstimateTokens approximates token count for xlm-roberta: words * 1.3.
func EstimateTokens(text string) int {
	words := len(strings.Fields(text))
	return int(math.Ceil(float64(words) * 1.3))
}

// ChunkSections converts parsed sections into Chunk values, splitting large
// sections at paragraph boundaries and applying overlap. It returns an error
// if any chunk would exceed MaxTokens (silent truncation is prohibited).
func ChunkSections(sections []Section, cfg ChunkConfig) ([]knowledge.Chunk, error) {
	var chunks []knowledge.Chunk
	ordinal := 0
	headingStack := buildHeadingStack(sections)

	for i, sec := range sections {
		path := headingStack[i]
		paragraphs := sectionParagraphs(sec)
		if len(paragraphs) == 0 {
			continue
		}

		groups, err := groupParagraphs(paragraphs, cfg.MaxTokens)
		if err != nil {
			return nil, fmt.Errorf("section %q: %w", sec.Heading, err)
		}

		newChunks, err := buildChunksFromGroups(groups, path, cfg, ordinal)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, newChunks...)
		ordinal += len(newChunks)
	}
	return chunks, nil
}

func sectionParagraphs(sec Section) []string {
	paragraphs := splitParagraphs(sec.Body)
	if len(paragraphs) == 0 && sec.Heading != "" {
		return []string{sec.Heading}
	}
	return paragraphs
}

func buildChunksFromGroups(groups [][]string, path string, cfg ChunkConfig, startOrdinal int) ([]knowledge.Chunk, error) {
	var chunks []knowledge.Chunk
	for gi, group := range groups {
		body := strings.Join(group, "\n\n")
		if gi > 0 && cfg.OverlapTokens > 0 {
			candidate := applyOverlap(groups[gi-1], body, cfg.OverlapTokens)
			if EstimateTokens(candidate) <= cfg.MaxTokens {
				body = candidate
			}
		}

		tokens := EstimateTokens(body)
		if tokens > cfg.MaxTokens {
			return nil, fmt.Errorf(
				"chunk at ordinal %d exceeds max tokens (%d > %d)",
				startOrdinal+len(chunks), tokens, cfg.MaxTokens,
			)
		}

		lang := DetectLanguage(body)
		chunks = append(chunks, knowledge.Chunk{
			Ordinal:     startOrdinal + len(chunks),
			HeadingPath: path,
			Body:        body,
			TokenCount:  tokens,
			Language:    lang,
			TsConfig:    LanguageToTsConfig(lang),
		})
	}
	return chunks, nil
}

func buildHeadingStack(sections []Section) []string {
	paths := make([]string, len(sections))
	var stack []string
	var levels []int

	for i, sec := range sections {
		if sec.Level > 0 && sec.Heading != "" {
			for len(levels) > 0 && levels[len(levels)-1] >= sec.Level {
				stack = stack[:len(stack)-1]
				levels = levels[:len(levels)-1]
			}
			stack = append(stack, sec.Heading)
			levels = append(levels, sec.Level)
		}
		paths[i] = strings.Join(stack, " > ")
	}
	return paths
}

func splitParagraphs(body string) []string {
	if strings.TrimSpace(body) == "" {
		return nil
	}
	raw := strings.Split(body, "\n\n")
	var result []string
	for _, p := range raw {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func groupParagraphs(paragraphs []string, limit int) ([][]string, error) {
	var groups [][]string
	var current []string
	currentTokens := 0

	for _, p := range paragraphs {
		pt := EstimateTokens(p)
		if pt > limit {
			if len(current) > 0 {
				groups = append(groups, current)
				current = nil
				currentTokens = 0
			}
			sub := splitOversizedBlock(p, limit)
			groups = append(groups, sub...)
			continue
		}

		joined := currentTokens + pt
		if len(current) > 0 {
			joined += EstimateTokens("\n\n")
		}

		if joined > limit && len(current) > 0 {
			groups = append(groups, current)
			current = []string{p}
			currentTokens = pt
		} else {
			current = append(current, p)
			currentTokens = joined
		}
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}
	return groups, nil
}

func splitOversizedBlock(block string, limit int) [][]string {
	lines := strings.Split(block, "\n")
	var groups [][]string
	var current []string
	currentTokens := 0

	for _, line := range lines {
		lt := EstimateTokens(line)
		joined := currentTokens + lt
		if len(current) > 0 {
			joined += EstimateTokens("\n")
		}
		if joined > limit && len(current) > 0 {
			groups = append(groups, []string{strings.Join(current, "\n")})
			current = []string{line}
			currentTokens = lt
		} else {
			current = append(current, line)
			currentTokens = joined
		}
	}
	if len(current) > 0 {
		groups = append(groups, []string{strings.Join(current, "\n")})
	}
	return groups
}

func applyOverlap(prevGroup []string, body string, overlapTokens int) string {
	var tail []string
	tokens := 0
	for i := len(prevGroup) - 1; i >= 0; i-- {
		pt := EstimateTokens(prevGroup[i])
		if tokens+pt > overlapTokens {
			break
		}
		tail = append([]string{prevGroup[i]}, tail...)
		tokens += pt
	}
	if len(tail) == 0 {
		return body
	}
	return strings.Join(tail, "\n\n") + "\n\n" + body
}
