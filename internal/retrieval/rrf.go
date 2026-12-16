package retrieval

import "sort"

type rankedItem struct {
	ChunkID    string
	DocumentID string
	RevisionID string
	SourceURI  string
	Title      string
	Excerpt    string
	SourceKind string
	TrustTier  string
	Score      float64
}

// rrfScore computes the RRF score for a document present in multiple
// ranked lists. Each entry in ranks is the 0-based rank in that branch,
// or -1 if the document is absent from that branch (contributes 0).
func rrfScore(k float64, ranks []int) float64 {
	var total float64
	for _, r := range ranks {
		if r >= 0 {
			total += 1.0 / (k + float64(r))
		}
	}
	return total
}

// mergeAndRank fuses multiple ranked branches via RRF and returns the
// top-K items sorted by descending score.
func mergeAndRank(branches [][]rankedItem, k float64, topK int) []rankedItem {
	type accum struct {
		item  rankedItem
		ranks []int
	}

	index := make(map[string]*accum)

	for branchIdx, branch := range branches {
		for rank, item := range branch {
			a, exists := index[item.ChunkID]
			if !exists {
				a = &accum{
					item:  item,
					ranks: make([]int, len(branches)),
				}
				for i := range a.ranks {
					a.ranks[i] = -1
				}
				index[item.ChunkID] = a
			}
			if a.ranks[branchIdx] == -1 || rank < a.ranks[branchIdx] {
				a.ranks[branchIdx] = rank
			}
		}
	}

	results := make([]rankedItem, 0, len(index))
	for _, a := range index {
		a.item.Score = rrfScore(k, a.ranks)
		results = append(results, a.item)
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].ChunkID < results[j].ChunkID
	})

	if topK > 0 && len(results) > topK {
		results = results[:topK]
	}
	return results
}
