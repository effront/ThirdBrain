# ADR-005: Hybrid Retrieval with Three-Branch FTS and RRF Fusion

**Status:** Accepted
**Date:** 2026-12-14

## Context

TBS serves a multilingual corpus (PT-BR/EN) of security documentation, advisories, and workspace knowledge. The PRD (section 7.2) specifies a hybrid retrieval pipeline combining full-text search (FTS) and vector similarity, with Reciprocal Rank Fusion (RRF) to merge results while preserving provenance.

Key requirements:
- Three fixed FTS configurations: `portuguese`, `english`, and `simple_unaccent` (for identifiers and mixed content)
- Lexical branches consolidated before fusion to avoid overweighting lexical vs semantic
- RRF with k=60 as the fusion method (not probability of correctness)
- 40 candidates per branch, top 8 final results
- Exact identifier matches (CVE/CWE/GHSA) with priority
- 100% provenance on all results (source, revision, trust tier)
- GIN indexes per tsvector column for FTS performance at scale

The M0.06 spike validated the three-branch FTS approach and the M0.07 spike implemented and tested RRF fusion with provenance preservation.

## Decision

Adopt a 4-branch hybrid retrieval pipeline:

### 1. Three FTS branches (M0.06)

Each chunk stores three tsvector columns:
- `tsv_english` - generated with `to_tsvector('english', body)`
- `tsv_portuguese` - generated with `to_tsvector('portuguese', body)`
- `tsv_simple` - generated with `to_tsvector('simple_unaccent', body)` (custom config: simple + unaccent)

Each column has its own GIN index. The query never constructs tsquery with dynamic regconfig per row.

**Consolidation:** The three FTS branches are consolidated into a single lexical list before RRF fusion. Deduplication is by chunk (best position wins). This prevents lexical from weighing 3x more than semantic in the final ranking.

### 2. Vector cosine branch (M0.07)

Semantic search uses pgvector cosine distance. Public corpus uses HNSW index (when volume justifies it); private corpus uses exact search filtered by workspace (see ADR-003 and ADR-006).

### 3. RRF fusion (M0.07)

```
RRF_score(chunk) = sum over branches of 1/(k + rank_in_branch)
```

- k = 60 (PRD starting point)
- Each branch contributes independently to the score
- Chunks appearing in multiple branches get boosted scores
- Results sorted by descending RRF score
- Provenance preserved through fusion (every result has source/revision)

### 4. Identifier priority

Exact matches for CVE, CWE, GHSA, purl, and component names are extracted into normalized fields with B-tree indexes. These enter the results with explicit priority, independent of FTS/vector ranking.

### Pipeline flow

1. Authenticate and resolve grants (workspace, visibility, classification)
2. Query normalized identifier fields for exact matches
3. Run three FTS branches in parallel, consolidate into one lexical list
4. Generate embedding, run vector cosine search
5. Fuse consolidated lexical + vector lists with RRF (k=60)
6. Apply source priority, date ordering, deduplication
7. Mount response with excerpts, source, revision, timestamps
8. If insufficient evidence: return `no_results` or `insufficient_evidence`

## Consequences

- **Positive:** Multilingual queries work without language detection: all three FTS branches run in parallel and consolidation picks the best matches.
- **Positive:** RRF is simple, parameter-light (only k), and does not require score normalization between branches.
- **Positive:** Chunks appearing in both lexical and semantic branches get naturally boosted, improving precision.
- **Positive:** 100% provenance preserved through fusion - every result carries source URI, revision ID, and trust tier.
- **Positive:** GIN indexes confirmed for each FTS branch; at small scale the planner may choose sequential scan (correct behavior).
- **Constraint:** Consolidation before RRF is essential. Without it, 3 lexical branches + 1 semantic would give lexical 3:1 weight.
- **Risk:** RRF k=60 is a starting point. The evaluation suite (M0.08) may suggest tuning k based on the gold set.
- **Risk:** Reranker (optional per PRD section 7.2) is not implemented in M0. May be added after benchmark if needed.

## Evidence

- `experiments/m0/fts/fts_test.go` - 5 tests:
  - TestFTSEnglishBranch - English FTS matches for "sql & injection"
  - TestFTSPortugueseBranch - Portuguese FTS matches for "vulnerabilidade & autenticacao"
  - TestFTSSimpleUnaccentBranch - Simple/unaccent branch for CVE identifiers, unaccented Portuguese, and mixed case
  - TestFTSThreeBranchConsolidation - Three-branch CTE query with deduplication by chunk and best-rank consolidation
  - TestFTSExplainGINIndex - EXPLAIN plans showing GIN index usage per branch
- `experiments/m0/retrieval/rrf_test.go` - 6 tests:
  - TestRRFBasicFusion - lexical + semantic fusion, top results from both lists boosted
  - TestRRFKParameter - k parameter effect on score distribution (k=1, k=60, k=100)
  - TestRRFThreeBranchConsolidation - 4-branch fusion (3 FTS + 1 vector), chunk c1 appears in all 4 branches and ranks first
  - TestRRFProvenancePreserved - 100% provenance preservation through fusion
  - TestRRFScoreMonotonicity - RRF scores are monotonically non-increasing
  - TestRRFRecallAtK - Recall@K measurement with known relevant set
