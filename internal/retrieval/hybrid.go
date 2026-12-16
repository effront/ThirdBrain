package retrieval

import (
	"context"
	"sort"
	"time"

	"github.com/effront/ThirdBrain/internal/embeddings"
	"golang.org/x/sync/errgroup"
)

// HybridEngine orchestrates lexical FTS, vector search, and RRF fusion.
type HybridEngine struct {
	fts      FTSEngine
	vec      VectorEngine
	provider embeddings.Provider
	cfg      RRFConfig
}

func NewHybridEngine(fts FTSEngine, vec VectorEngine, provider embeddings.Provider, cfg RRFConfig) *HybridEngine {
	return &HybridEngine{
		fts:      fts,
		vec:      vec,
		provider: provider,
		cfg:      cfg,
	}
}

const (
	StatusOK       = "ok"
	StatusDegraded = "degraded"
	StatusNoResult = "no_results"

	ModeHybrid  = "hybrid"
	ModeLexical = "lexical_only"

	maxLimit     = 20
	defaultLimit = 8
)

func (h *HybridEngine) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}

	candidates := h.cfg.CandidatesPerBranch

	var (
		ftsResults        []FTSResult
		vecResults        []VectorResult
		identifierResults []FTSResult
		queryVec          []float32
		degraded          bool
	)

	if h.provider != nil {
		vec, err := h.provider.EmbedQuery(ctx, req.Query)
		if err != nil {
			degraded = true
		} else {
			queryVec = vec
		}
	} else {
		degraded = true
	}

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		results, err := h.runFTS(gctx, req, candidates)
		if err != nil {
			return err
		}
		ftsResults = results
		return nil
	})

	if len(req.Filters.Identifiers) > 0 {
		g.Go(func() error {
			results, err := h.fts.SearchIdentifiers(gctx, req.Filters.Identifiers, candidates)
			if err != nil {
				return err
			}
			identifierResults = results
			return nil
		})
	}

	if !degraded {
		g.Go(func() error {
			results, err := h.runVector(gctx, req, queryVec, candidates)
			if err != nil {
				return err
			}
			vecResults = results
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	fused := fuseLexicalAndSemantic(ftsResults, vecResults, identifierResults, h.cfg)

	if len(fused) > limit {
		fused = fused[:limit]
	}

	status := StatusOK
	mode := ModeHybrid
	if degraded {
		status = StatusDegraded
		mode = ModeLexical
	}
	if len(fused) == 0 {
		status = StatusNoResult
	}

	now := time.Now().UTC()
	results := make([]SearchResult, len(fused))
	for i, item := range fused {
		results[i] = SearchResult{
			DocumentID:  item.DocumentID,
			RevisionID:  item.RevisionID,
			ChunkID:     item.ChunkID,
			SourceURI:   item.SourceURI,
			Title:       item.Title,
			Excerpt:     item.Excerpt,
			SourceKind:  item.SourceKind,
			TrustTier:   item.TrustTier,
			RetrievedAt: now,
			Rank:        i + 1,
			Score:       item.Score,
		}
	}

	return &SearchResponse{
		SchemaVersion: "1.0",
		Status:        status,
		RetrievalMode: mode,
		Results:       results,
	}, nil
}

func (h *HybridEngine) runFTS(ctx context.Context, req SearchRequest, limit int) ([]FTSResult, error) {
	pub, err := h.fts.SearchPublic(ctx, req.Query, req.Filters, limit)
	if err != nil {
		return nil, err
	}

	if req.WorkspaceID == "" {
		return pub, nil
	}

	priv, err := h.fts.SearchPrivate(ctx, req.WorkspaceID, req.Query, req.Filters, limit)
	if err != nil {
		return nil, err
	}

	return append(pub, priv...), nil
}

func (h *HybridEngine) runVector(ctx context.Context, req SearchRequest, vec []float32, limit int) ([]VectorResult, error) {
	pub, err := h.vec.SearchPublic(ctx, vec, req.Filters, limit)
	if err != nil {
		return nil, err
	}

	if req.WorkspaceID == "" {
		return pub, nil
	}

	priv, err := h.vec.SearchPrivate(ctx, req.WorkspaceID, vec, req.Filters, limit)
	if err != nil {
		return nil, err
	}

	return append(pub, priv...), nil
}

func fuseLexicalAndSemantic(ftsResults []FTSResult, vecResults []VectorResult, identifierHits []FTSResult, cfg RRFConfig) []rankedItem {
	ftsBranch := make([]rankedItem, len(ftsResults))
	for i, r := range ftsResults {
		ftsBranch[i] = ftsToRanked(r)
	}

	vecBranch := make([]rankedItem, len(vecResults))
	for i, r := range vecResults {
		vecBranch[i] = rankedItem{
			ChunkID:    r.ChunkID,
			DocumentID: r.DocumentID,
			RevisionID: r.RevisionID,
			SourceURI:  r.SourceURI,
			Title:      r.Title,
			Excerpt:    r.Excerpt,
			SourceKind: r.SourceKind,
			TrustTier:  r.TrustTier,
		}
	}

	branches := [][]rankedItem{ftsBranch, vecBranch}

	if len(identifierHits) > 0 {
		idBranch := make([]rankedItem, len(identifierHits))
		for i, r := range identifierHits {
			idBranch[i] = ftsToRanked(r)
		}
		branches = append(branches, idBranch)
	}

	results := mergeAndRank(branches, cfg.K, cfg.TopK)

	// PRD: identifier exact matches enter with explicit priority.
	// Add a bonus 1/k to identifier hits so they outrank items that
	// happen to tie on branch count alone.
	if len(identifierHits) > 0 {
		idSet := make(map[string]struct{}, len(identifierHits))
		for _, hit := range identifierHits {
			idSet[hit.ChunkID] = struct{}{}
		}
		bonus := 1.0 / cfg.K
		for i := range results {
			if _, ok := idSet[results[i].ChunkID]; ok {
				results[i].Score += bonus
			}
		}
		sort.Slice(results, func(i, j int) bool {
			if results[i].Score != results[j].Score {
				return results[i].Score > results[j].Score
			}
			return results[i].ChunkID < results[j].ChunkID
		})
	}

	return results
}

func ftsToRanked(r FTSResult) rankedItem {
	return rankedItem{
		ChunkID:    r.ChunkID,
		DocumentID: r.DocumentID,
		RevisionID: r.RevisionID,
		SourceURI:  r.SourceURI,
		Title:      r.Title,
		Excerpt:    r.Excerpt,
		SourceKind: r.SourceKind,
		TrustTier:  r.TrustTier,
	}
}
