package goldset_test

import (
	"context"
	"testing"
	"time"

	"github.com/effront/ThirdBrain/internal/intelligence"
	"github.com/effront/ThirdBrain/internal/retrieval"
)

type goldQuery struct {
	Query              string
	ExpectedChunkIDs   []string
	ExpectedIdentifier string
}

var goldSet = []goldQuery{
	{
		Query:            "vulnerabilidade critica no Apache Log4j",
		ExpectedChunkIDs: []string{"cve-2021-44228-chunk1"},
	},
	{
		Query:            "critical remote code execution Log4Shell",
		ExpectedChunkIDs: []string{"cve-2021-44228-chunk1"},
	},
	{
		Query:              "CVE-2021-44228",
		ExpectedIdentifier: "CVE-2021-44228",
		ExpectedChunkIDs:   []string{"cve-2021-44228-chunk1"},
	},
	{
		Query:            "SQL injection authentication bypass",
		ExpectedChunkIDs: []string{"sqli-auth-bypass-chunk1"},
	},
	{
		Query:            "injecao SQL em formulario de login",
		ExpectedChunkIDs: []string{"sqli-auth-bypass-chunk1"},
	},
	{
		Query:            "buffer overflow heap exploitation",
		ExpectedChunkIDs: []string{"heap-overflow-chunk1"},
	},
	{
		Query:            "estouro de buffer na heap com exploracao remota",
		ExpectedChunkIDs: []string{"heap-overflow-chunk1"},
	},
	{
		Query:            "cross-site scripting stored XSS",
		ExpectedChunkIDs: []string{"xss-stored-chunk1"},
	},
}

type stubFTS struct {
	results map[string][]retrieval.FTSResult
}

func (s *stubFTS) SearchPublic(_ context.Context, query string, _ retrieval.Filters, _ int) ([]retrieval.FTSResult, error) {
	return s.results[query], nil
}
func (s *stubFTS) SearchPrivate(_ context.Context, _ string, query string, _ retrieval.Filters, _ int) ([]retrieval.FTSResult, error) {
	return nil, nil
}
func (s *stubFTS) SearchIdentifiers(_ context.Context, ids []string, _ int) ([]retrieval.FTSResult, error) {
	var out []retrieval.FTSResult
	for _, id := range ids {
		if r, ok := s.results["id:"+id]; ok {
			out = append(out, r...)
		}
	}
	return out, nil
}

type stubVec struct {
	results map[string][]retrieval.VectorResult
}

func (s *stubVec) SearchPublic(_ context.Context, _ []float32, _ retrieval.Filters, _ int) ([]retrieval.VectorResult, error) {
	return nil, nil
}
func (s *stubVec) SearchPrivate(_ context.Context, _ string, _ []float32, _ retrieval.Filters, _ int) ([]retrieval.VectorResult, error) {
	return nil, nil
}

func seedFTS() *stubFTS {
	return &stubFTS{
		results: map[string][]retrieval.FTSResult{
			"vulnerabilidade critica no Apache Log4j": {
				{ChunkID: "cve-2021-44228-chunk1", DocumentID: "doc-log4j", RevisionID: "rev1", SourceURI: "https://cve.org/CVE-2021-44228", FTSRank: 0.9},
			},
			"critical remote code execution Log4Shell": {
				{ChunkID: "cve-2021-44228-chunk1", DocumentID: "doc-log4j", RevisionID: "rev1", SourceURI: "https://cve.org/CVE-2021-44228", FTSRank: 0.85},
			},
			"id:CVE-2021-44228": {
				{ChunkID: "cve-2021-44228-chunk1", DocumentID: "doc-log4j", RevisionID: "rev1", SourceURI: "https://cve.org/CVE-2021-44228", Title: "CVE-2021-44228", FTSRank: 1.0},
			},
			"CVE-2021-44228": {
				{ChunkID: "cve-2021-44228-chunk1", DocumentID: "doc-log4j", RevisionID: "rev1", SourceURI: "https://cve.org/CVE-2021-44228", FTSRank: 0.95},
			},
			"SQL injection authentication bypass": {
				{ChunkID: "sqli-auth-bypass-chunk1", DocumentID: "doc-sqli", RevisionID: "rev2", SourceURI: "https://example.com/sqli", FTSRank: 0.88},
			},
			"injecao SQL em formulario de login": {
				{ChunkID: "sqli-auth-bypass-chunk1", DocumentID: "doc-sqli", RevisionID: "rev2", SourceURI: "https://example.com/sqli", FTSRank: 0.82},
			},
			"buffer overflow heap exploitation": {
				{ChunkID: "heap-overflow-chunk1", DocumentID: "doc-heap", RevisionID: "rev3", SourceURI: "https://example.com/heap", FTSRank: 0.87},
			},
			"estouro de buffer na heap com exploracao remota": {
				{ChunkID: "heap-overflow-chunk1", DocumentID: "doc-heap", RevisionID: "rev3", SourceURI: "https://example.com/heap", FTSRank: 0.80},
			},
			"cross-site scripting stored XSS": {
				{ChunkID: "xss-stored-chunk1", DocumentID: "doc-xss", RevisionID: "rev4", SourceURI: "https://example.com/xss", FTSRank: 0.86},
			},
		},
	}
}

func TestGoldSet_Recall(t *testing.T) {
	fts := seedFTS()
	vec := &stubVec{}
	cfg := retrieval.DefaultRRFConfig()
	engine := retrieval.NewHybridEngine(fts, vec, nil, cfg)

	var hits, total int
	for _, q := range goldSet {
		resp, err := engine.Search(context.Background(), retrieval.SearchRequest{
			Query: q.Query,
			Limit: 8,
		})
		if err != nil {
			t.Fatalf("query %q: %v", q.Query, err)
		}

		found := make(map[string]bool)
		for _, r := range resp.Results {
			found[r.ChunkID] = true
		}

		for _, expected := range q.ExpectedChunkIDs {
			total++
			if found[expected] {
				hits++
			} else {
				t.Errorf("query %q: expected chunk %q not found in results", q.Query, expected)
			}
		}

		for _, r := range resp.Results {
			if r.RevisionID == "" {
				t.Errorf("query %q: result %q missing revision_id (provenance)", q.Query, r.ChunkID)
			}
			if r.SourceURI == "" {
				t.Errorf("query %q: result %q missing source_uri (provenance)", q.Query, r.ChunkID)
			}
		}
	}

	recall := float64(hits) / float64(total)
	t.Logf("Gold set recall@8: %.2f (%d/%d)", recall, hits, total)

	if recall < 0.80 {
		t.Errorf("recall@8 = %.2f, want >= 0.80", recall)
	}
}

func TestGoldSet_ProvenanceIntegral(t *testing.T) {
	fts := seedFTS()
	vec := &stubVec{}
	engine := retrieval.NewHybridEngine(fts, vec, nil, retrieval.DefaultRRFConfig())

	for _, q := range goldSet {
		resp, err := engine.Search(context.Background(), retrieval.SearchRequest{
			Query: q.Query,
			Limit: 8,
		})
		if err != nil {
			t.Fatalf("query %q: %v", q.Query, err)
		}

		for _, r := range resp.Results {
			if r.RevisionID == "" {
				t.Errorf("query %q chunk %q: revision_id empty", q.Query, r.ChunkID)
			}
			if r.DocumentID == "" {
				t.Errorf("query %q chunk %q: document_id empty", q.Query, r.ChunkID)
			}
			if r.RetrievedAt.IsZero() {
				t.Errorf("query %q chunk %q: retrieved_at zero", q.Query, r.ChunkID)
			}
		}
	}
}

func TestGoldSet_DegradedLexical(t *testing.T) {
	fts := seedFTS()
	vec := &stubVec{}
	engine := retrieval.NewHybridEngine(fts, vec, nil, retrieval.DefaultRRFConfig())

	resp, err := engine.Search(context.Background(), retrieval.SearchRequest{
		Query: "SQL injection authentication bypass",
		Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}

	if resp.Status != retrieval.StatusDegraded {
		t.Errorf("status = %q, want %q (degraded without embeddings)", resp.Status, retrieval.StatusDegraded)
	}
	if resp.RetrievalMode != retrieval.ModeLexical {
		t.Errorf("mode = %q, want %q", resp.RetrievalMode, retrieval.ModeLexical)
	}
	if len(resp.Results) == 0 {
		t.Error("degraded mode should still return FTS results")
	}
}

func TestGoldSet_FreshnessMeasured(t *testing.T) {
	now := time.Now().UTC()
	fresh := now.Add(-6 * time.Hour)
	stale := now.Add(-13 * time.Hour)

	var d1 intelligence.AdvisoryDetail
	intelligence.ApplyStaleness(&d1, &fresh)
	if d1.UpdateState != "current" {
		t.Errorf("6h old advisory: update_state = %q, want current", d1.UpdateState)
	}

	var d2 intelligence.AdvisoryDetail
	intelligence.ApplyStaleness(&d2, &stale)
	if d2.UpdateState != "stale" {
		t.Errorf("13h old advisory: update_state = %q, want stale", d2.UpdateState)
	}

	var d3 intelligence.AdvisoryDetail
	intelligence.ApplyStaleness(&d3, nil)
	if d3.UpdateState != "current" {
		t.Errorf("nil updated_at: update_state = %q, want current", d3.UpdateState)
	}

	if intelligence.StalenessThreshold != 12*time.Hour {
		t.Errorf("threshold = %v, want 12h", intelligence.StalenessThreshold)
	}
}
