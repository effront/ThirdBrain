package retrieval_test

import (
	"math"
	"regexp"
	"sort"
	"testing"
)

type ScoredChunk struct {
	ChunkID    string
	Body       string
	Rank       int
	Score      float64
	Branch     string
	Provenance string
	Revision   int
}

type FusedResult struct {
	ChunkID    string
	Body       string
	RRFScore   float64
	Branches   []string
	Provenance string
	Revision   int
}

var provenanceRe = regexp.MustCompile(`^(nvd:CVE-\d{4}-\d+|ghsa:GHSA-[a-z0-9-]+|owasp:[a-z0-9-]+|cwe:CWE-\d+|mitre:T\d+(\.\d+)?)$`)

func rrfScore(rank int, k float64) float64 {
	return 1.0 / (k + float64(rank))
}

func fuseRRF(lists [][]ScoredChunk, k float64) []FusedResult {
	scores := make(map[string]*FusedResult)

	for _, list := range lists {
		for _, chunk := range list {
			if _, ok := scores[chunk.ChunkID]; !ok {
				scores[chunk.ChunkID] = &FusedResult{
					ChunkID:    chunk.ChunkID,
					Body:       chunk.Body,
					Provenance: chunk.Provenance,
					Revision:   chunk.Revision,
				}
			}
			entry := scores[chunk.ChunkID]
			entry.RRFScore += rrfScore(chunk.Rank, k)
			entry.Branches = append(entry.Branches, chunk.Branch)
		}
	}

	results := make([]FusedResult, 0, len(scores))
	for _, r := range scores {
		results = append(results, *r)
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].RRFScore > results[j].RRFScore
	})

	return results
}

func TestRRFBasicFusion(t *testing.T) {
	lexical := []ScoredChunk{
		{ChunkID: "c1", Body: "SQL injection in auth module", Rank: 1, Branch: "fts_english", Provenance: "nvd:CVE-2025-001", Revision: 1},
		{ChunkID: "c2", Body: "Buffer overflow in OpenSSL", Rank: 2, Branch: "fts_english", Provenance: "nvd:CVE-2025-002", Revision: 1},
		{ChunkID: "c3", Body: "XSS in admin panel", Rank: 3, Branch: "fts_english", Provenance: "ghsa:GHSA-xxxx-0003", Revision: 1},
	}

	semantic := []ScoredChunk{
		{ChunkID: "c2", Body: "Buffer overflow in OpenSSL", Rank: 1, Branch: "vector_cosine", Provenance: "nvd:CVE-2025-002", Revision: 1},
		{ChunkID: "c4", Body: "Memory corruption via crafted input", Rank: 2, Branch: "vector_cosine", Provenance: "nvd:CVE-2025-004", Revision: 1},
		{ChunkID: "c1", Body: "SQL injection in auth module", Rank: 3, Branch: "vector_cosine", Provenance: "nvd:CVE-2025-001", Revision: 1},
	}

	k := 60.0
	results := fuseRRF([][]ScoredChunk{lexical, semantic}, k)

	if len(results) == 0 {
		t.Fatal("expected fused results")
	}

	for i, r := range results {
		t.Logf("rank %d: %s rrf=%.6f branches=%v prov=%s",
			i+1, r.ChunkID, r.RRFScore, r.Branches, r.Provenance)
	}

	topID := results[0].ChunkID
	if topID != "c1" && topID != "c2" {
		t.Errorf("expected c1 or c2 at top (appear in both lists), got %s", topID)
	}

	for _, r := range results {
		if len(r.Branches) >= 2 {
			t.Logf("chunk %s boosted by appearing in %d branches", r.ChunkID, len(r.Branches))
		}
	}
}

func TestRRFKParameter(t *testing.T) {
	list := []ScoredChunk{
		{ChunkID: "c1", Rank: 1},
		{ChunkID: "c2", Rank: 2},
		{ChunkID: "c3", Rank: 10},
	}

	for _, k := range []float64{1.0, 60.0, 100.0} {
		t.Run("k="+formatFloat(k), func(t *testing.T) {
			results := fuseRRF([][]ScoredChunk{list}, k)
			for _, r := range results {
				t.Logf("k=%.0f chunk=%s rrf=%.6f", k, r.ChunkID, r.RRFScore)
			}

			if len(results) >= 2 {
				gap := results[0].RRFScore - results[1].RRFScore
				t.Logf("k=%.0f score gap between rank 1 and 2: %.6f", k, gap)
			}
		})
	}
}

func TestRRFThreeBranchConsolidation(t *testing.T) {
	english := []ScoredChunk{
		{ChunkID: "c1", Body: "SQL injection vulnerability", Rank: 1, Branch: "fts_english", Provenance: "nvd:CVE-2025-001", Revision: 2},
		{ChunkID: "c5", Body: "Authentication bypass", Rank: 2, Branch: "fts_english", Provenance: "nvd:CVE-2025-005", Revision: 1},
	}

	portuguese := []ScoredChunk{
		{ChunkID: "c2", Body: "Vulnerabilidade de injecao SQL", Rank: 1, Branch: "fts_portuguese", Provenance: "nvd:CVE-2025-001", Revision: 2},
		{ChunkID: "c1", Body: "SQL injection vulnerability", Rank: 2, Branch: "fts_portuguese", Provenance: "nvd:CVE-2025-001", Revision: 2},
	}

	simple := []ScoredChunk{
		{ChunkID: "c1", Body: "SQL injection vulnerability", Rank: 1, Branch: "fts_simple", Provenance: "nvd:CVE-2025-001", Revision: 2},
		{ChunkID: "c3", Body: "CVE-2025-12345 PostgreSQL", Rank: 2, Branch: "fts_simple", Provenance: "nvd:CVE-2025-12345", Revision: 1},
	}

	semantic := []ScoredChunk{
		{ChunkID: "c4", Body: "Database security best practices", Rank: 1, Branch: "vector_cosine", Provenance: "owasp:sql-injection", Revision: 1},
		{ChunkID: "c1", Body: "SQL injection vulnerability", Rank: 2, Branch: "vector_cosine", Provenance: "nvd:CVE-2025-001", Revision: 2},
		{ChunkID: "c2", Body: "Vulnerabilidade de injecao SQL", Rank: 3, Branch: "vector_cosine", Provenance: "nvd:CVE-2025-001", Revision: 2},
	}

	results := fuseRRF([][]ScoredChunk{english, portuguese, simple, semantic}, 60.0)

	if len(results) == 0 {
		t.Fatal("expected fused results")
	}

	top := results[0]
	if top.ChunkID != "c1" {
		t.Errorf("expected c1 at top (appears in all 4 branches), got %s", top.ChunkID)
	}
	if len(top.Branches) != 4 {
		t.Errorf("expected c1 in 4 branches, got %d: %v", len(top.Branches), top.Branches)
	}

	for i, r := range results {
		t.Logf("rank %d: %s rrf=%.6f branches=%v prov=%s body=%.60s",
			i+1, r.ChunkID, r.RRFScore, r.Branches, r.Provenance, r.Body)
	}

	for _, r := range results {
		if r.Provenance == "" {
			t.Errorf("chunk %s missing provenance", r.ChunkID)
		}
	}
}

func TestRRFProvenancePreserved(t *testing.T) {
	lists := [][]ScoredChunk{
		{
			{ChunkID: "c1", Rank: 1, Branch: "fts", Provenance: "nvd:CVE-2025-001", Revision: 3},
			{ChunkID: "c2", Rank: 2, Branch: "fts", Provenance: "ghsa:GHSA-xxxx-0001", Revision: 1},
		},
		{
			{ChunkID: "c1", Rank: 1, Branch: "vector", Provenance: "nvd:CVE-2025-001", Revision: 3},
			{ChunkID: "c3", Rank: 2, Branch: "vector", Provenance: "owasp:sql-injection", Revision: 2},
		},
	}

	results := fuseRRF(lists, 60.0)

	for _, r := range results {
		if r.Provenance == "" {
			t.Errorf("chunk %s: provenance lost during fusion", r.ChunkID)
		}
		if !provenanceRe.MatchString(r.Provenance) {
			t.Errorf("chunk %s: provenance %q does not match valid format (source:identifier)", r.ChunkID, r.Provenance)
		}
		if r.Revision < 1 {
			t.Errorf("chunk %s: revision must be >= 1, got %d", r.ChunkID, r.Revision)
		}
	}

	t.Logf("100%% provenance preserved: %d results with valid format and revision", len(results))
}

func TestRRFProvenanceConflictResolution(t *testing.T) {
	lists := [][]ScoredChunk{
		{
			{ChunkID: "c1", Rank: 1, Branch: "fts", Provenance: "nvd:CVE-2025-001", Revision: 3},
		},
		{
			{ChunkID: "c1", Rank: 1, Branch: "vector", Provenance: "nvd:CVE-2025-001", Revision: 5},
		},
	}

	results := fuseRRF(lists, 60.0)
	if len(results) != 1 {
		t.Fatalf("expected 1 fused result, got %d", len(results))
	}

	r := results[0]
	if r.Provenance != "nvd:CVE-2025-001" {
		t.Errorf("provenance should be preserved, got %q", r.Provenance)
	}
	t.Logf("conflict resolution: first-seen provenance kept (rev=%d), documented behavior", r.Revision)
}

func TestRRFScoreMonotonicity(t *testing.T) {
	var list []ScoredChunk
	for i := 1; i <= 20; i++ {
		list = append(list, ScoredChunk{
			ChunkID: "c" + formatInt(i),
			Rank:    i,
			Branch:  "test",
		})
	}

	results := fuseRRF([][]ScoredChunk{list}, 60.0)

	for i := 1; i < len(results); i++ {
		if results[i].RRFScore > results[i-1].RRFScore {
			t.Errorf("monotonicity violated at rank %d: %.6f > %.6f",
				i+1, results[i].RRFScore, results[i-1].RRFScore)
		}
	}

	topScore := rrfScore(1, 60.0)
	bottomScore := rrfScore(20, 60.0)
	ratio := topScore / bottomScore
	t.Logf("score ratio rank 1 vs 20: %.2fx (k=60)", ratio)
}

func TestRRFRecallAtK(t *testing.T) {
	relevant := map[string]bool{
		"c1": true, "c3": true, "c5": true, "c7": true,
	}

	lexical := []ScoredChunk{
		{ChunkID: "c1", Rank: 1, Branch: "fts"},
		{ChunkID: "c2", Rank: 2, Branch: "fts"},
		{ChunkID: "c3", Rank: 3, Branch: "fts"},
		{ChunkID: "c4", Rank: 4, Branch: "fts"},
		{ChunkID: "c5", Rank: 5, Branch: "fts"},
	}

	semantic := []ScoredChunk{
		{ChunkID: "c3", Rank: 1, Branch: "vector"},
		{ChunkID: "c5", Rank: 2, Branch: "vector"},
		{ChunkID: "c7", Rank: 3, Branch: "vector"},
		{ChunkID: "c6", Rank: 4, Branch: "vector"},
		{ChunkID: "c1", Rank: 5, Branch: "vector"},
	}

	results := fuseRRF([][]ScoredChunk{lexical, semantic}, 60.0)

	k := 8
	if len(results) < k {
		k = len(results)
	}

	hits := 0
	for i := 0; i < k; i++ {
		if relevant[results[i].ChunkID] {
			hits++
		}
	}

	recall := float64(hits) / float64(len(relevant))
	t.Logf("Recall@%d = %.2f (%d/%d relevant found)", k, recall, hits, len(relevant))

	if recall < 0.5 {
		t.Errorf("recall@%d too low: %.2f", k, recall)
	}
}

func formatFloat(f float64) string {
	if f == math.Trunc(f) {
		return formatInt(int(f))
	}
	return ""
}

func formatInt(i int) string {
	return string(rune('0'+i/100%10)) + string(rune('0'+i/10%10)) + string(rune('0'+i%10))
}
