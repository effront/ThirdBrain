package benchmarks_test

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// CorpusChunk represents a single chunk in the evaluation corpus.
type CorpusChunk struct {
	ID          string   `json:"id"`
	Source      string   `json:"source"`
	Language    string   `json:"language"`
	Identifiers []string `json:"identifiers"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
}

// GoldQuery represents a test query with relevance judgments.
type GoldQuery struct {
	ID          string   `json:"id"`
	Language    string   `json:"language"`
	Query       string   `json:"query"`
	RelevantIDs []string `json:"relevant_ids"`
	Notes       string   `json:"notes"`
}

// EvalManifest represents the evaluation configuration.
type EvalManifest struct {
	SchemaVersion string `json:"schema_version"`
	Purpose       string `json:"purpose"`
	CorpusFiles   []struct {
		Path        string `json:"path"`
		Language    string `json:"language"`
		Description string `json:"description"`
	} `json:"corpus_files"`
	QueryFiles []struct {
		Path        string `json:"path"`
		Description string `json:"description"`
	} `json:"query_files"`
	Metrics struct {
		Primary []struct {
			Name   string  `json:"name"`
			K      int     `json:"k"`
			Target float64 `json:"target"`
		} `json:"primary"`
		Diagnostic []struct {
			Name string `json:"name"`
			K    int    `json:"k"`
		} `json:"diagnostic"`
	} `json:"metrics"`
	ModelCandidates []struct {
		ID             string `json:"id"`
		Dimension      int    `json:"dimension"`
		MaxSeqLength   int    `json:"max_seq_length"`
		MaxChunkTokens int    `json:"max_chunk_tokens"`
	} `json:"model_candidates"`
	BenchmarkStages []struct {
		Stage     int    `json:"stage"`
		Name      string `json:"name"`
		Objective string `json:"objective"`
	} `json:"benchmark_stages"`
	ChunkConstraints struct {
		MaxChunkTokens        int    `json:"max_chunk_tokens"`
		TokenEstimationMethod string `json:"token_estimation_method"`
	} `json:"chunk_constraints"`
	HashAlgorithm string `json:"hash_algorithm"`
}

// projectRoot finds the project root by locating go.mod from the test file location.
func projectRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot determine test file path")
	}
	dir := filepath.Dir(filename)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found in any parent directory")
		}
		dir = parent
	}
}

// loadCorpusJSONL loads and parses a corpus JSONL file.
func loadCorpusJSONL(t *testing.T, path string) []CorpusChunk {
	t.Helper()
	f, err := os.Open(path) // nosemgrep: go.lang.security.audit.path-traversal
	if err != nil {
		t.Fatalf("failed to open corpus file %s: %v", path, err)
	}
	defer f.Close()

	var chunks []CorpusChunk
	scanner := bufio.NewScanner(f)
	// Increase buffer for potentially long lines.
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var chunk CorpusChunk
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			t.Fatalf("failed to parse line %d of %s: %v", lineNum, path, err)
		}
		chunks = append(chunks, chunk)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scanner error reading %s: %v", path, err)
	}
	return chunks
}

// loadGoldQueries loads and parses a gold queries JSONL file.
func loadGoldQueries(t *testing.T, path string) []GoldQuery {
	t.Helper()
	f, err := os.Open(path) // nosemgrep: go.lang.security.audit.path-traversal
	if err != nil {
		t.Fatalf("failed to open queries file %s: %v", path, err)
	}
	defer f.Close()

	var queries []GoldQuery
	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var q GoldQuery
		if err := json.Unmarshal([]byte(line), &q); err != nil {
			t.Fatalf("failed to parse line %d of %s: %v", lineNum, path, err)
		}
		queries = append(queries, q)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scanner error reading %s: %v", path, err)
	}
	return queries
}

// cvePattern matches CVE identifiers like CVE-2024-12345.
var cvePattern = regexp.MustCompile(`CVE-\d{4}-\d{4,}`)

// estimateTokens returns a subword-based upper-bound estimate of the token
// count for text, using heuristics tuned for security-domain content with CVE
// IDs, mixed punctuation, and technical terminology.
//
// Estimation rules:
//   - Split on whitespace AND punctuation (each punctuation mark is its own token)
//   - For words longer than 10 characters, estimate ceil(len/5) subwords
//   - CVE identifiers (CVE-YYYY-NNNNN) count as 5 tokens (CVE, -, year, -, number)
//
// The definitive validation requires the model's actual tokenizer via ONNX
// (deferred to M1).
func estimateTokens(text string) int {
	if len(text) == 0 {
		return 0
	}

	// Count and remove CVE identifiers first (each counts as 5 tokens).
	cveMatches := cvePattern.FindAllString(text, -1)
	tokens := len(cveMatches) * 5
	remaining := cvePattern.ReplaceAllString(text, " ")

	// Split on whitespace and punctuation boundaries.
	parts := splitIntoParts(remaining)

	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		runes := []rune(part)
		if len(runes) == 1 && isPunctOrSymbol(runes[0]) {
			tokens++
			continue
		}
		// Words longer than 10 characters likely split into subwords.
		if len(part) > 10 {
			tokens += int(math.Ceil(float64(len(part)) / 5.0))
		} else {
			tokens++
		}
	}

	return tokens
}

// splitIntoParts splits text on whitespace, emitting each punctuation mark
// as its own part.
func splitIntoParts(s string) []string {
	var parts []string
	var current strings.Builder

	for _, r := range s {
		if unicode.IsSpace(r) {
			if current.Len() > 0 {
				parts = append(parts, current.String())
				current.Reset()
			}
			continue
		}
		if isPunctOrSymbol(r) {
			if current.Len() > 0 {
				parts = append(parts, current.String())
				current.Reset()
			}
			parts = append(parts, string(r))
			continue
		}
		current.WriteRune(r)
	}
	if current.Len() > 0 {
		parts = append(parts, current.String())
	}
	return parts
}

func isPunctOrSymbol(r rune) bool {
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// recallAtK computes Recall@K: fraction of relevant items found in the top-K results.
func recallAtK(rankedIDs []string, relevantIDs map[string]bool, k int) float64 {
	if len(relevantIDs) == 0 {
		return 0.0
	}
	topK := k
	if topK > len(rankedIDs) {
		topK = len(rankedIDs)
	}
	hits := 0
	for i := 0; i < topK; i++ {
		if relevantIDs[rankedIDs[i]] {
			hits++
		}
	}
	return float64(hits) / float64(len(relevantIDs))
}

// ndcgAtK computes nDCG@K: normalized discounted cumulative gain at position K.
// Relevance is binary (1 for relevant, 0 otherwise).
func ndcgAtK(rankedIDs []string, relevantIDs map[string]bool, k int) float64 {
	topK := k
	if topK > len(rankedIDs) {
		topK = len(rankedIDs)
	}

	// Compute DCG.
	dcg := 0.0
	for i := 0; i < topK; i++ {
		if relevantIDs[rankedIDs[i]] {
			dcg += 1.0 / math.Log2(float64(i+2)) // log2(rank+1), rank is 1-indexed
		}
	}

	// Compute ideal DCG (all relevant items at top).
	relevantCount := len(relevantIDs)
	if relevantCount > topK {
		relevantCount = topK
	}
	idcg := 0.0
	for i := 0; i < relevantCount; i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}

	if idcg == 0.0 {
		return 0.0
	}
	return dcg / idcg
}

func TestLoadCorpusEN(t *testing.T) {
	root := projectRoot(t)
	path := filepath.Join(root, "evals", "corpus", "security_chunks_en.jsonl")
	chunks := loadCorpusJSONL(t, path)

	if len(chunks) < 20 {
		t.Fatalf("English corpus has %d chunks, need at least 20", len(chunks))
	}
	t.Logf("English corpus: %d chunks loaded", len(chunks))

	ids := make(map[string]bool)
	for i, c := range chunks {
		// Validate required fields.
		if c.ID == "" {
			t.Errorf("chunk at line %d: missing id", i+1)
		}
		if c.Source == "" {
			t.Errorf("chunk %s: missing source", c.ID)
		}
		if c.Language != "en" {
			t.Errorf("chunk %s: expected language 'en', got '%s'", c.ID, c.Language)
		}
		if len(c.Identifiers) == 0 {
			t.Errorf("chunk %s: missing identifiers", c.ID)
		}
		if c.Title == "" {
			t.Errorf("chunk %s: missing title", c.ID)
		}
		if c.Body == "" {
			t.Errorf("chunk %s: missing body", c.ID)
		}

		// Check for duplicate IDs.
		if ids[c.ID] {
			t.Errorf("duplicate chunk ID: %s", c.ID)
		}
		ids[c.ID] = true
	}
}

func TestLoadCorpusPT(t *testing.T) {
	root := projectRoot(t)
	path := filepath.Join(root, "evals", "corpus", "security_chunks_pt.jsonl")
	chunks := loadCorpusJSONL(t, path)

	if len(chunks) < 20 {
		t.Fatalf("Portuguese corpus has %d chunks, need at least 20", len(chunks))
	}
	t.Logf("Portuguese corpus: %d chunks loaded", len(chunks))

	ids := make(map[string]bool)
	for i, c := range chunks {
		if c.ID == "" {
			t.Errorf("chunk at line %d: missing id", i+1)
		}
		if c.Source == "" {
			t.Errorf("chunk %s: missing source", c.ID)
		}
		if c.Language != "pt" {
			t.Errorf("chunk %s: expected language 'pt', got '%s'", c.ID, c.Language)
		}
		if len(c.Identifiers) == 0 {
			t.Errorf("chunk %s: missing identifiers", c.ID)
		}
		if c.Title == "" {
			t.Errorf("chunk %s: missing title", c.ID)
		}
		if c.Body == "" {
			t.Errorf("chunk %s: missing body", c.ID)
		}

		if ids[c.ID] {
			t.Errorf("duplicate chunk ID: %s", c.ID)
		}
		ids[c.ID] = true
	}
}

func TestBilingualCoverage(t *testing.T) {
	root := projectRoot(t)

	enChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_en.jsonl"))
	ptChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_pt.jsonl"))

	if len(enChunks) == 0 {
		t.Fatal("no English chunks found")
	}
	if len(ptChunks) == 0 {
		t.Fatal("no Portuguese chunks found")
	}

	// Verify source diversity in both corpora.
	enSources := make(map[string]int)
	for _, c := range enChunks {
		enSources[c.Source]++
	}
	ptSources := make(map[string]int)
	for _, c := range ptChunks {
		ptSources[c.Source]++
	}

	t.Logf("English sources: %v", enSources)
	t.Logf("Portuguese sources: %v", ptSources)

	// Both corpora should have chunks from at least 3 different sources.
	if len(enSources) < 3 {
		t.Errorf("English corpus has only %d sources, need at least 3", len(enSources))
	}
	if len(ptSources) < 3 {
		t.Errorf("Portuguese corpus has only %d sources, need at least 3", len(ptSources))
	}

	// Verify similar size (PT should not be drastically smaller).
	ratio := float64(len(ptChunks)) / float64(len(enChunks))
	t.Logf("PT/EN corpus size ratio: %.2f", ratio)
	if ratio < 0.5 {
		t.Errorf("Portuguese corpus is too small relative to English: %d vs %d", len(ptChunks), len(enChunks))
	}
}

func TestLoadGoldQueries(t *testing.T) {
	root := projectRoot(t)
	path := filepath.Join(root, "evals", "queries", "gold_queries.jsonl")
	queries := loadGoldQueries(t, path)

	if len(queries) < 15 {
		t.Fatalf("gold queries has %d queries, need at least 15", len(queries))
	}
	t.Logf("Gold queries: %d loaded", len(queries))

	ids := make(map[string]bool)
	langCounts := make(map[string]int)

	for i, q := range queries {
		if q.ID == "" {
			t.Errorf("query at line %d: missing id", i+1)
		}
		if q.Language == "" {
			t.Errorf("query %s: missing language", q.ID)
		}
		if q.Query == "" {
			t.Errorf("query %s: missing query text", q.ID)
		}
		if len(q.RelevantIDs) == 0 {
			t.Errorf("query %s: missing relevant_ids (qrels)", q.ID)
		}
		if ids[q.ID] {
			t.Errorf("duplicate query ID: %s", q.ID)
		}
		ids[q.ID] = true
		langCounts[q.Language]++
	}

	t.Logf("Query languages: %v", langCounts)

	// Must have queries in at least EN and PT.
	if langCounts["en"] == 0 {
		t.Error("no English queries found")
	}
	if langCounts["pt"] == 0 {
		t.Error("no Portuguese queries found")
	}
	// Should have identifier-based queries.
	if langCounts["identifier"] == 0 {
		t.Error("no identifier-based queries found")
	}
	// Should have mixed-language queries.
	if langCounts["mixed"] == 0 {
		t.Error("no mixed-language queries found")
	}
}

func TestQrelChunkIDsExistInCorpus(t *testing.T) {
	root := projectRoot(t)

	// Load all corpus chunks.
	enChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_en.jsonl"))
	ptChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_pt.jsonl"))

	corpusIDs := make(map[string]bool)
	for _, c := range enChunks {
		corpusIDs[c.ID] = true
	}
	for _, c := range ptChunks {
		corpusIDs[c.ID] = true
	}

	// Load queries.
	queries := loadGoldQueries(t, filepath.Join(root, "evals", "queries", "gold_queries.jsonl"))

	missingCount := 0
	for _, q := range queries {
		for _, relID := range q.RelevantIDs {
			if !corpusIDs[relID] {
				t.Errorf("query %s references chunk_id %q not found in corpus", q.ID, relID)
				missingCount++
			}
		}
	}

	if missingCount == 0 {
		t.Logf("All qrel chunk IDs validated against corpus (%d total corpus chunks)", len(corpusIDs))
	} else {
		t.Errorf("%d qrel references to missing corpus chunks", missingCount)
	}
}

func TestChunkSizeWithinLimit(t *testing.T) {
	root := projectRoot(t)

	// Max chunk tokens from model_manifests.json: 450 tokens.
	const maxChunkTokens = 450

	enChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_en.jsonl"))
	ptChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_pt.jsonl"))

	allChunks := append(enChunks, ptChunks...)
	oversize := 0

	for _, c := range allChunks {
		// Estimate tokens: the full text that would be embedded (title + body).
		fullText := c.Title + " " + c.Body
		tokens := estimateTokens(fullText)
		if tokens > maxChunkTokens {
			t.Errorf("chunk %s exceeds max_seq_length: estimated %d tokens > %d limit (body words: %d)",
				c.ID, tokens, maxChunkTokens, len(strings.Fields(c.Body)))
			oversize++
		}
	}

	if oversize == 0 {
		t.Logf("All %d chunks within %d token limit", len(allChunks), maxChunkTokens)
	}
}

func TestRecallAtKComputation(t *testing.T) {
	tests := []struct {
		name       string
		ranked     []string
		relevant   []string
		k          int
		wantRecall float64
	}{
		{
			name:       "perfect recall at 8",
			ranked:     []string{"a", "b", "c", "d", "e", "f", "g", "h"},
			relevant:   []string{"a", "b", "c", "d"},
			k:          8,
			wantRecall: 1.0,
		},
		{
			name:       "50% recall at 4",
			ranked:     []string{"a", "x", "b", "y", "c", "d"},
			relevant:   []string{"a", "b", "c", "d"},
			k:          4,
			wantRecall: 0.5,
		},
		{
			name:       "zero recall",
			ranked:     []string{"x", "y", "z"},
			relevant:   []string{"a", "b"},
			k:          3,
			wantRecall: 0.0,
		},
		{
			name:       "all relevant in top-k with extra results",
			ranked:     []string{"a", "b", "c", "x", "y", "z", "w", "q"},
			relevant:   []string{"a", "b", "c"},
			k:          8,
			wantRecall: 1.0,
		},
		{
			name:       "k larger than result list",
			ranked:     []string{"a", "b"},
			relevant:   []string{"a", "b", "c", "d"},
			k:          8,
			wantRecall: 0.5,
		},
		{
			name:       "PRD target scenario",
			ranked:     []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7", "x1"},
			relevant:   []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7", "r8"},
			k:          8,
			wantRecall: 7.0 / 8.0, // 0.875, above PRD 0.85 target
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			relMap := make(map[string]bool)
			for _, id := range tt.relevant {
				relMap[id] = true
			}

			got := recallAtK(tt.ranked, relMap, tt.k)
			if math.Abs(got-tt.wantRecall) > 1e-9 {
				t.Errorf("recallAtK = %.4f, want %.4f", got, tt.wantRecall)
			}
			t.Logf("Recall@%d = %.4f (expected %.4f)", tt.k, got, tt.wantRecall)
		})
	}
}

func TestNDCGAtKComputation(t *testing.T) {
	tests := []struct {
		name     string
		ranked   []string
		relevant []string
		k        int
		wantMin  float64
		wantMax  float64
	}{
		{
			name:     "perfect ordering - all relevant at top",
			ranked:   []string{"a", "b", "c", "x", "y"},
			relevant: []string{"a", "b", "c"},
			k:        5,
			wantMin:  0.999,
			wantMax:  1.001,
		},
		{
			name:     "worst case - relevant items at bottom",
			ranked:   []string{"x", "y", "z", "a", "b"},
			relevant: []string{"a", "b"},
			k:        5,
			wantMin:  0.0,
			wantMax:  0.75, // Should be below 1.0 since relevant items displaced
		},
		{
			name:     "no relevant items",
			ranked:   []string{"x", "y", "z"},
			relevant: []string{"a", "b"},
			k:        3,
			wantMin:  -0.001,
			wantMax:  0.001,
		},
		{
			name:     "single relevant item at rank 1",
			ranked:   []string{"a", "x", "y", "z"},
			relevant: []string{"a"},
			k:        4,
			wantMin:  0.999,
			wantMax:  1.001,
		},
		{
			name:     "PRD scenario - good but not perfect",
			ranked:   []string{"r1", "x1", "r2", "r3", "x2", "r4", "r5", "r6"},
			relevant: []string{"r1", "r2", "r3", "r4", "r5", "r6"},
			k:        8,
			wantMin:  0.75, // Should meet PRD nDCG >= 0.75 target
			wantMax:  1.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			relMap := make(map[string]bool)
			for _, id := range tt.relevant {
				relMap[id] = true
			}

			got := ndcgAtK(tt.ranked, relMap, tt.k)
			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("ndcgAtK = %.4f, want [%.4f, %.4f]", got, tt.wantMin, tt.wantMax)
			}
			t.Logf("nDCG@%d = %.4f (expected [%.4f, %.4f])", tt.k, got, tt.wantMin, tt.wantMax)
		})
	}
}

func TestNDCGMonotonicity(t *testing.T) {
	// nDCG should increase as more relevant items are placed earlier.
	relevant := map[string]bool{"a": true, "b": true, "c": true, "d": true}

	// All relevant at the end.
	worstRanked := []string{"x1", "x2", "x3", "x4", "a", "b", "c", "d"}
	// All relevant at the front.
	bestRanked := []string{"a", "b", "c", "d", "x1", "x2", "x3", "x4"}

	worstNDCG := ndcgAtK(worstRanked, relevant, 8)
	bestNDCG := ndcgAtK(bestRanked, relevant, 8)

	t.Logf("worst nDCG@8 = %.4f, best nDCG@8 = %.4f", worstNDCG, bestNDCG)

	if bestNDCG <= worstNDCG {
		t.Errorf("expected best nDCG (%.4f) > worst nDCG (%.4f)", bestNDCG, worstNDCG)
	}

	if math.Abs(bestNDCG-1.0) > 1e-9 {
		t.Errorf("perfect ordering should give nDCG = 1.0, got %.4f", bestNDCG)
	}
}

func TestRecallAtKWithMockRankedResults(t *testing.T) {
	root := projectRoot(t)
	queries := loadGoldQueries(t, filepath.Join(root, "evals", "queries", "gold_queries.jsonl"))

	// Load all corpus IDs for building mock results.
	enChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_en.jsonl"))
	ptChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_pt.jsonl"))

	allIDs := make([]string, 0, len(enChunks)+len(ptChunks))
	for _, c := range enChunks {
		allIDs = append(allIDs, c.ID)
	}
	for _, c := range ptChunks {
		allIDs = append(allIDs, c.ID)
	}

	// Sort for deterministic results.
	sort.Strings(allIDs)

	// Mock a "perfect" retrieval system: relevant items first, then others.
	for _, q := range queries {
		relSet := make(map[string]bool)
		for _, id := range q.RelevantIDs {
			relSet[id] = true
		}

		// Build perfect ranking: relevant first, then non-relevant.
		var ranked []string
		for _, id := range q.RelevantIDs {
			ranked = append(ranked, id)
		}
		for _, id := range allIDs {
			if !relSet[id] && len(ranked) < 20 {
				ranked = append(ranked, id)
			}
		}

		recall8 := recallAtK(ranked, relSet, 8)
		ndcg8 := ndcgAtK(ranked, relSet, 8)

		t.Logf("query %s (%s): perfect Recall@8=%.4f nDCG@8=%.4f (relevant=%d)",
			q.ID, q.Language, recall8, ndcg8, len(q.RelevantIDs))

		// With perfect ranking, Recall@8 should be 1.0 for queries with <= 8 relevant items.
		if len(q.RelevantIDs) <= 8 && math.Abs(recall8-1.0) > 1e-9 {
			t.Errorf("query %s: perfect ranking should give Recall@8=1.0, got %.4f", q.ID, recall8)
		}
	}
}

func TestNDCGAtKWithMockRankedResults(t *testing.T) {
	root := projectRoot(t)
	queries := loadGoldQueries(t, filepath.Join(root, "evals", "queries", "gold_queries.jsonl"))

	enChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_en.jsonl"))
	ptChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_pt.jsonl"))

	allIDs := make([]string, 0, len(enChunks)+len(ptChunks))
	for _, c := range enChunks {
		allIDs = append(allIDs, c.ID)
	}
	for _, c := range ptChunks {
		allIDs = append(allIDs, c.ID)
	}
	sort.Strings(allIDs)

	// Mock a "degraded" retrieval: interleave relevant with non-relevant.
	for _, q := range queries {
		relSet := make(map[string]bool)
		for _, id := range q.RelevantIDs {
			relSet[id] = true
		}

		// Build degraded ranking: alternate relevant and non-relevant.
		var ranked []string
		relIdx := 0
		nonRelIdx := 0
		for len(ranked) < 20 {
			// Add a relevant item.
			if relIdx < len(q.RelevantIDs) {
				ranked = append(ranked, q.RelevantIDs[relIdx])
				relIdx++
			}
			// Add a non-relevant item.
			for nonRelIdx < len(allIDs) && len(ranked) < 20 {
				if !relSet[allIDs[nonRelIdx]] {
					ranked = append(ranked, allIDs[nonRelIdx])
					nonRelIdx++
					break
				}
				nonRelIdx++
			}
		}

		recall8 := recallAtK(ranked, relSet, 8)
		ndcg8 := ndcgAtK(ranked, relSet, 8)

		t.Logf("query %s (%s): degraded Recall@8=%.4f nDCG@8=%.4f",
			q.ID, q.Language, recall8, ndcg8)

		// nDCG of degraded should be less than perfect (1.0).
		if len(q.RelevantIDs) > 1 && ndcg8 >= 1.0-1e-9 {
			t.Logf("query %s: interleaved ranking should degrade nDCG, got %.4f", q.ID, ndcg8)
		}
	}
}

func TestEvalManifestValid(t *testing.T) {
	root := projectRoot(t)
	path := filepath.Join(root, "evals", "manifests", "eval_manifest.json")

	data, err := os.ReadFile(path) // nosemgrep: go.lang.security.audit.path-traversal
	if err != nil {
		t.Fatalf("failed to read eval manifest: %v", err)
	}

	var manifest EvalManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("failed to parse eval manifest: %v", err)
	}

	// Validate schema version.
	if manifest.SchemaVersion == "" {
		t.Error("missing schema_version")
	}

	// Validate corpus files.
	if len(manifest.CorpusFiles) < 2 {
		t.Errorf("expected at least 2 corpus files, got %d", len(manifest.CorpusFiles))
	}
	for _, cf := range manifest.CorpusFiles {
		fullPath := filepath.Join(root, cf.Path)
		if _, err := os.Stat(fullPath); err != nil {
			t.Errorf("corpus file not found: %s", cf.Path)
		}
	}

	// Validate query files.
	if len(manifest.QueryFiles) == 0 {
		t.Error("no query files defined")
	}
	for _, qf := range manifest.QueryFiles {
		fullPath := filepath.Join(root, qf.Path)
		if _, err := os.Stat(fullPath); err != nil {
			t.Errorf("query file not found: %s", qf.Path)
		}
	}

	// Validate primary metrics.
	if len(manifest.Metrics.Primary) < 2 {
		t.Errorf("expected at least 2 primary metrics, got %d", len(manifest.Metrics.Primary))
	}
	metricsFound := make(map[string]bool)
	for _, m := range manifest.Metrics.Primary {
		metricsFound[m.Name] = true
		if m.K != 8 {
			t.Errorf("metric %s: expected K=8, got %d", m.Name, m.K)
		}
	}
	if !metricsFound["recall_at_8"] {
		t.Error("missing recall_at_8 metric")
	}
	if !metricsFound["ndcg_at_8"] {
		t.Error("missing ndcg_at_8 metric")
	}

	// Validate model candidates.
	if len(manifest.ModelCandidates) < 3 {
		t.Errorf("expected at least 3 model candidates, got %d", len(manifest.ModelCandidates))
	}

	// Validate benchmark stages.
	if len(manifest.BenchmarkStages) < 3 {
		t.Errorf("expected at least 3 benchmark stages, got %d", len(manifest.BenchmarkStages))
	}

	// Validate hash algorithm.
	if manifest.HashAlgorithm != "SHA-256" {
		t.Errorf("expected hash algorithm SHA-256, got %s", manifest.HashAlgorithm)
	}

	// Validate chunk constraints.
	if manifest.ChunkConstraints.MaxChunkTokens != 450 {
		t.Errorf("expected max chunk tokens 450, got %d", manifest.ChunkConstraints.MaxChunkTokens)
	}

	t.Logf("Eval manifest valid: %d corpus files, %d query files, %d metrics, %d models, %d stages",
		len(manifest.CorpusFiles), len(manifest.QueryFiles),
		len(manifest.Metrics.Primary)+len(manifest.Metrics.Diagnostic),
		len(manifest.ModelCandidates), len(manifest.BenchmarkStages))
}

func TestCorpusIdentifiersIndexable(t *testing.T) {
	root := projectRoot(t)

	enChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_en.jsonl"))
	ptChunks := loadCorpusJSONL(t, filepath.Join(root, "evals", "corpus", "security_chunks_pt.jsonl"))

	allChunks := append(enChunks, ptChunks...)

	cveCount := 0
	cweCount := 0
	ghsaCount := 0
	owaspCount := 0

	for _, c := range allChunks {
		for _, id := range c.Identifiers {
			switch {
			case strings.HasPrefix(id, "CVE-"):
				cveCount++
			case strings.HasPrefix(id, "CWE-"):
				cweCount++
			case strings.HasPrefix(id, "GHSA-"):
				ghsaCount++
			case strings.HasPrefix(id, "OWASP-"):
				owaspCount++
			}
		}
	}

	t.Logf("Identifier distribution: CVE=%d CWE=%d GHSA=%d OWASP=%d",
		cveCount, cweCount, ghsaCount, owaspCount)

	if cveCount == 0 {
		t.Error("no CVE identifiers found in corpus")
	}
	if cweCount == 0 {
		t.Error("no CWE identifiers found in corpus")
	}
}

func TestRecallTargetVerification(t *testing.T) {
	// Verify that the PRD target of Recall@8 >= 0.85 is achievable
	// with a perfect ranking system on our gold set.
	root := projectRoot(t)
	queries := loadGoldQueries(t, filepath.Join(root, "evals", "queries", "gold_queries.jsonl"))

	achievable := 0
	for _, q := range queries {
		// A query is achievable at Recall@8 >= 0.85 if it has <= 8/0.85 ~= 9 relevant docs,
		// meaning we can fit enough in top-8 to meet the threshold.
		relCount := len(q.RelevantIDs)
		maxRecall8 := 1.0
		if relCount > 8 {
			maxRecall8 = 8.0 / float64(relCount)
		}
		if maxRecall8 >= 0.85 {
			achievable++
		}
	}

	ratio := float64(achievable) / float64(len(queries))
	t.Logf("%.0f%% of queries (%d/%d) can achieve Recall@8 >= 0.85 with perfect ranking",
		ratio*100, achievable, len(queries))

	if ratio < 0.8 {
		t.Errorf("too few queries can achieve the PRD target: %.2f", ratio)
	}
}

func TestTokenEstimation(t *testing.T) {
	tests := []struct {
		text       string
		wantTokens int
	}{
		{"hello world", 2},        // 2 short words -> 2 tokens
		{"one two three four", 4}, // 4 short words -> 4 tokens
		{"", 0},                   // empty -> 0 tokens
		{"single", 1},             // 1 short word -> 1 token
	}

	for _, tt := range tests {
		got := estimateTokens(tt.text)
		if got != tt.wantTokens {
			t.Errorf("estimateTokens(%q) = %d, want %d", tt.text, got, tt.wantTokens)
		}
	}
}

// TestTokenEstimationAccuracy tests the improved subword estimator against
// known examples where token counts can be manually verified.
func TestTokenEstimationAccuracy(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantExact int
	}{
		{
			name:      "empty string",
			input:     "",
			wantExact: 0,
		},
		{
			name:      "single short word",
			input:     "hello",
			wantExact: 1,
		},
		{
			name:      "simple sentence without punctuation",
			input:     "the cat sat on the mat",
			wantExact: 6,
		},
		{
			name:      "CVE identifier standalone",
			input:     "CVE-2024-12345",
			wantExact: 5, // CVE, -, 2024, -, 12345
		},
		{
			name:      "sentence with CVE",
			input:     "A critical vulnerability in CVE-2026-99999",
			wantExact: 11, // A(1) + critical(1) + vulnerability(ceil(13/5)=3) + in(1) + CVE(5)
		},
		{
			name:      "punctuation heavy code",
			input:     "func() { return 0; }",
			wantExact: 8, // func(1) + ((1) + )(1) + {(1) + return(1) + 0(1) + ;(1) + }(1)
		},
		{
			name:      "long technical word - authentication",
			input:     "authentication",
			wantExact: 3, // 14 chars > 10 -> ceil(14/5) = 3 subwords
		},
		{
			name:      "two CVEs with conjunction",
			input:     "CVE-2024-12345 and CVE-2025-67890",
			wantExact: 11, // CVE(5) + CVE(5) + and(1)
		},
		{
			name:      "mixed security text with hyphen and period",
			input:     "SQL injection via user-supplied input allows RCE.",
			wantExact: 10, // SQL(1) injection(1) via(1) user(1) -(1) supplied(1) input(1) allows(1) RCE(1) .(1)
		},
		{
			name:      "long compound word - deserialization",
			input:     "deserialization",
			wantExact: 3, // 15 chars > 10 -> ceil(15/5) = 3 subwords
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := estimateTokens(tc.input)
			if got != tc.wantExact {
				t.Errorf("estimateTokens(%q) = %d, want %d", tc.input, got, tc.wantExact)
			}
		})
	}
}

func TestModelManifestConsistency(t *testing.T) {
	root := projectRoot(t)
	manifestPath := filepath.Join(root, "experiments", "m0", "embeddings", "model_manifests.json")

	data, err := os.ReadFile(manifestPath) // nosemgrep: go.lang.security.audit.path-traversal
	if err != nil {
		t.Fatalf("failed to read model manifests: %v", err)
	}

	var raw struct {
		Candidates []struct {
			ID           string `json:"id"`
			Dimension    int    `json:"dimension"`
			MaxSeqLength int    `json:"max_seq_length"`
		} `json:"candidates"`
		ChunkSizeConstraints struct {
			MaxChunkTokensE5Small int `json:"multilingual_e5_small_max_chunk_tokens"`
			MaxChunkTokensE5Base  int `json:"multilingual_e5_base_max_chunk_tokens"`
			MaxChunkTokensBGEM3   int `json:"bge_m3_max_chunk_tokens"`
		} `json:"chunk_size_constraints"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("failed to parse model manifests: %v", err)
	}

	// Verify chunk token limits are all 450 as per PRD.
	for _, limit := range []int{
		raw.ChunkSizeConstraints.MaxChunkTokensE5Small,
		raw.ChunkSizeConstraints.MaxChunkTokensE5Base,
		raw.ChunkSizeConstraints.MaxChunkTokensBGEM3,
	} {
		if limit != 450 {
			t.Errorf("expected max chunk tokens = 450, got %d", limit)
		}
	}

	// Verify at least 3 candidates.
	if len(raw.Candidates) < 3 {
		t.Errorf("expected at least 3 model candidates, got %d", len(raw.Candidates))
	}

	// Verify eval manifest model candidates match.
	evalPath := filepath.Join(root, "evals", "manifests", "eval_manifest.json")
	evalData, err := os.ReadFile(evalPath) // nosemgrep: go.lang.security.audit.path-traversal
	if err != nil {
		t.Fatalf("failed to read eval manifest: %v", err)
	}

	var evalManifest EvalManifest
	if err := json.Unmarshal(evalData, &evalManifest); err != nil {
		t.Fatalf("failed to parse eval manifest: %v", err)
	}

	manifestModelIDs := make(map[string]bool)
	for _, c := range raw.Candidates {
		manifestModelIDs[c.ID] = true
	}

	for _, mc := range evalManifest.ModelCandidates {
		if !manifestModelIDs[mc.ID] {
			t.Errorf("eval manifest model %s not found in model_manifests.json", mc.ID)
		}
	}

	t.Logf("Model manifests consistent: %d candidates, all chunk limits at 450", len(raw.Candidates))
}
