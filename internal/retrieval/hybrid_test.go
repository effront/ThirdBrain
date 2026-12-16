package retrieval

import (
	"context"
	"math"
	"testing"

	"github.com/effront/ThirdBrain/internal/embeddings"
)

func TestRRFScore_Basic(t *testing.T) {
	k := 60.0
	ranks := []int{0, 2}
	got := rrfScore(k, ranks)
	want := 1.0/(60+0) + 1.0/(60+2)
	if math.Abs(got-want) > 1e-12 {
		t.Errorf("rrfScore(60, [0,2]) = %v, want %v", got, want)
	}
}

func TestRRFScore_MissingBranch(t *testing.T) {
	k := 60.0
	ranks := []int{3, -1}
	got := rrfScore(k, ranks)
	want := 1.0 / (60 + 3)
	if math.Abs(got-want) > 1e-12 {
		t.Errorf("rrfScore with missing branch = %v, want %v", got, want)
	}
}

func TestRRFScore_AllMissing(t *testing.T) {
	got := rrfScore(60, []int{-1, -1, -1})
	if got != 0 {
		t.Errorf("rrfScore all missing = %v, want 0", got)
	}
}

func TestMergeAndRank_MultipleItems(t *testing.T) {
	branch1 := []rankedItem{
		{ChunkID: "A", DocumentID: "d1"},
		{ChunkID: "B", DocumentID: "d2"},
		{ChunkID: "C", DocumentID: "d3"},
	}
	branch2 := []rankedItem{
		{ChunkID: "B", DocumentID: "d2"},
		{ChunkID: "C", DocumentID: "d3"},
		{ChunkID: "D", DocumentID: "d4"},
	}

	results := mergeAndRank([][]rankedItem{branch1, branch2}, 60, 3)

	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}

	if results[0].ChunkID != "B" {
		t.Errorf("expected B first (best combined rank), got %s", results[0].ChunkID)
	}
	if results[1].ChunkID != "C" {
		t.Errorf("expected C second, got %s", results[1].ChunkID)
	}

	wantB := 1.0/(60+1) + 1.0/(60+0)
	if math.Abs(results[0].Score-wantB) > 1e-12 {
		t.Errorf("B score = %v, want %v", results[0].Score, wantB)
	}
}

func TestMergeAndRank_TopKClamp(t *testing.T) {
	branch := []rankedItem{
		{ChunkID: "A"},
		{ChunkID: "B"},
		{ChunkID: "C"},
		{ChunkID: "D"},
	}
	results := mergeAndRank([][]rankedItem{branch}, 60, 2)
	if len(results) != 2 {
		t.Errorf("expected 2 results after topK clamp, got %d", len(results))
	}
}

func TestMergeAndRank_Deduplication(t *testing.T) {
	branch1 := []rankedItem{{ChunkID: "A", Excerpt: "first"}}
	branch2 := []rankedItem{{ChunkID: "A", Excerpt: "second"}}
	results := mergeAndRank([][]rankedItem{branch1, branch2}, 60, 10)
	if len(results) != 1 {
		t.Fatalf("expected 1 deduplicated result, got %d", len(results))
	}
	wantScore := 1.0/(60+0) + 1.0/(60+0)
	if math.Abs(results[0].Score-wantScore) > 1e-12 {
		t.Errorf("deduplicated score = %v, want %v", results[0].Score, wantScore)
	}
}

// --- Mock engines for HybridEngine tests ---

type stubFTS struct {
	publicResults  []FTSResult
	privateResults []FTSResult
	identifierHits []FTSResult
	publicErr      error
	privateErr     error
	identifierErr  error
}

func (m *stubFTS) SearchPublic(_ context.Context, _ string, _ Filters, _ int) ([]FTSResult, error) {
	return m.publicResults, m.publicErr
}

func (m *stubFTS) SearchPrivate(_ context.Context, _ string, _ string, _ Filters, _ int) ([]FTSResult, error) {
	return m.privateResults, m.privateErr
}

func (m *stubFTS) SearchIdentifiers(_ context.Context, _ []string, _ int) ([]FTSResult, error) {
	return m.identifierHits, m.identifierErr
}

type stubVector struct {
	publicResults  []VectorResult
	privateResults []VectorResult
	publicErr      error
	privateErr     error
}

func (m *stubVector) SearchPublic(_ context.Context, _ []float32, _ Filters, _ int) ([]VectorResult, error) {
	return m.publicResults, m.publicErr
}

func (m *stubVector) SearchPrivate(_ context.Context, _ string, _ []float32, _ Filters, _ int) ([]VectorResult, error) {
	return m.privateResults, m.privateErr
}

type stubEmbedProvider struct {
	vec []float32
	err error
}

func (m *stubEmbedProvider) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = m.vec
	}
	return out, m.err
}

func (m *stubEmbedProvider) EmbedQuery(_ context.Context, _ string) ([]float32, error) {
	return m.vec, m.err
}

func (m *stubEmbedProvider) ModelManifest() embeddings.Manifest {
	return embeddings.DefaultManifest()
}

func (m *stubEmbedProvider) Close() error { return nil }

func TestHybridEngine_DegradedMode(t *testing.T) {
	fts := &stubFTS{
		publicResults: []FTSResult{
			{ChunkID: "c1", DocumentID: "d1", RevisionID: "r1", Excerpt: "result one"},
			{ChunkID: "c2", DocumentID: "d2", RevisionID: "r2", Excerpt: "result two"},
		},
	}
	vec := &stubVector{}

	engine := NewHybridEngine(fts, vec, nil, DefaultRRFConfig())

	resp, err := engine.Search(context.Background(), SearchRequest{
		Query: "test query",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Status != StatusDegraded {
		t.Errorf("status = %q, want %q", resp.Status, StatusDegraded)
	}
	if resp.RetrievalMode != ModeLexical {
		t.Errorf("retrieval_mode = %q, want %q", resp.RetrievalMode, ModeLexical)
	}
	if len(resp.Results) != 2 {
		t.Errorf("expected 2 results, got %d", len(resp.Results))
	}
	for _, r := range resp.Results {
		if r.DocumentID == "" || r.ChunkID == "" {
			t.Errorf("missing provenance: doc=%q chunk=%q", r.DocumentID, r.ChunkID)
		}
	}
}

func TestHybridEngine_IdentifierPriority(t *testing.T) {
	fts := &stubFTS{
		publicResults: []FTSResult{
			{ChunkID: "fts1", DocumentID: "d1", RevisionID: "r1", Excerpt: "generic"},
			{ChunkID: "fts2", DocumentID: "d2", RevisionID: "r2", Excerpt: "generic"},
		},
		identifierHits: []FTSResult{
			{ChunkID: "id1", DocumentID: "d3", RevisionID: "r3", Excerpt: "CVE-2024-1234"},
		},
	}
	vec := &stubVector{
		publicResults: []VectorResult{
			{ChunkID: "vec1", DocumentID: "d4", RevisionID: "r4", Excerpt: "semantic"},
		},
	}
	provider := &stubEmbedProvider{vec: make([]float32, 384)}

	engine := NewHybridEngine(fts, vec, provider, DefaultRRFConfig())

	resp, err := engine.Search(context.Background(), SearchRequest{
		Query: "CVE-2024-1234",
		Filters: Filters{
			Identifiers: []string{"CVE-2024-1234"},
		},
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Status != StatusOK {
		t.Errorf("status = %q, want %q", resp.Status, StatusOK)
	}
	if resp.RetrievalMode != ModeHybrid {
		t.Errorf("retrieval_mode = %q, want %q", resp.RetrievalMode, ModeHybrid)
	}

	if len(resp.Results) == 0 {
		t.Fatal("expected results")
	}
	if resp.Results[0].ChunkID != "id1" {
		t.Errorf("expected identifier hit first, got %s", resp.Results[0].ChunkID)
	}
}

func TestHybridEngine_HybridMode(t *testing.T) {
	fts := &stubFTS{
		publicResults: []FTSResult{
			{ChunkID: "shared", DocumentID: "d1", RevisionID: "r1", Excerpt: "in both"},
			{ChunkID: "fts-only", DocumentID: "d2", RevisionID: "r2", Excerpt: "fts"},
		},
	}
	vec := &stubVector{
		publicResults: []VectorResult{
			{ChunkID: "shared", DocumentID: "d1", RevisionID: "r1", Excerpt: "in both"},
			{ChunkID: "vec-only", DocumentID: "d3", RevisionID: "r3", Excerpt: "vec"},
		},
	}
	provider := &stubEmbedProvider{vec: make([]float32, 384)}

	engine := NewHybridEngine(fts, vec, provider, DefaultRRFConfig())

	resp, err := engine.Search(context.Background(), SearchRequest{
		Query: "test",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Status != StatusOK {
		t.Errorf("status = %q, want %q", resp.Status, StatusOK)
	}
	if resp.RetrievalMode != ModeHybrid {
		t.Errorf("mode = %q, want %q", resp.RetrievalMode, ModeHybrid)
	}

	if resp.Results[0].ChunkID != "shared" {
		t.Errorf("expected 'shared' first (in both branches), got %s", resp.Results[0].ChunkID)
	}
	if len(resp.Results) != 3 {
		t.Errorf("expected 3 results, got %d", len(resp.Results))
	}
}

func TestHybridEngine_LimitClamping(t *testing.T) {
	fts := &stubFTS{}
	vec := &stubVector{}
	engine := NewHybridEngine(fts, vec, nil, DefaultRRFConfig())

	resp, err := engine.Search(context.Background(), SearchRequest{
		Query: "test",
		Limit: 50,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != StatusNoResult {
		t.Errorf("empty search status = %q, want %q", resp.Status, StatusNoResult)
	}
}

func TestHybridEngine_Provenance(t *testing.T) {
	fts := &stubFTS{
		publicResults: []FTSResult{
			{ChunkID: "c1", DocumentID: "d1", RevisionID: "r1", SourceURI: "https://example.com", Title: "Test", Excerpt: "body"},
		},
	}
	vec := &stubVector{}
	engine := NewHybridEngine(fts, vec, nil, DefaultRRFConfig())

	resp, err := engine.Search(context.Background(), SearchRequest{
		Query: "test",
		Limit: 5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	r := resp.Results[0]
	if r.DocumentID != "d1" {
		t.Errorf("document_id = %q, want d1", r.DocumentID)
	}
	if r.RevisionID != "r1" {
		t.Errorf("revision_id = %q, want r1", r.RevisionID)
	}
	if r.SourceURI != "https://example.com" {
		t.Errorf("source_uri = %q, want https://example.com", r.SourceURI)
	}
	if r.Rank != 1 {
		t.Errorf("rank = %d, want 1", r.Rank)
	}
	if r.RetrievedAt.IsZero() {
		t.Error("retrieved_at should not be zero")
	}
}

func TestHybridEngine_DefaultLimit(t *testing.T) {
	items := make([]FTSResult, 15)
	for i := range items {
		items[i] = FTSResult{
			ChunkID:    "c" + string(rune('a'+i)),
			DocumentID: "d" + string(rune('a'+i)),
			RevisionID: "r1",
			Excerpt:    "text",
		}
	}
	fts := &stubFTS{publicResults: items}
	vec := &stubVector{}
	engine := NewHybridEngine(fts, vec, nil, DefaultRRFConfig())

	resp, err := engine.Search(context.Background(), SearchRequest{
		Query: "test",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Results) != defaultLimit {
		t.Errorf("default limit: got %d results, want %d", len(resp.Results), defaultLimit)
	}
}
