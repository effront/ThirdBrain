# ADR-006: pgvector Version Comparison Framework

**Status:** Deferred
**Date:** 2026-12-14

## Context

The PRD (section 5, ADR-003; section 7.3) specifies pgvector as the vector search engine within PostgreSQL, with explicit requirements to:

- Compare pgvector 0.8.x (baseline) against 1.0.0 (released 2026-12-08)
- Not adopt 1.0.0 without testing compatibility and regression
- Configure GUCs explicitly (hnsw.ef_search, ivfflat.probes) rather than relying on defaults that change between versions
- Use HNSW only on the public corpus; private corpus uses exact search
- Evaluate halfvec (float16) for storage reduction with recall impact measurement

The M0.04 spike built a comparison framework: version detection, cosine search validation, HNSW index build measurement, exact vs ANN comparison setup, and halfvec type availability check.

## Decision

The final pgvector version choice is **deferred** to benchmark stage 2, which varies corpus size (10k/100k/500k chunks) and compares pgvector 0.8.x vs 1.0.0 across lexical, exact, HNSW, and hybrid modes.

### Comparison framework (M0.04)

**Version detection:**
- Reads `extversion` from `pg_extension` table
- Checks halfvec type availability via `pg_type`
- Inventories available GUCs: `ivfflat.probes`, `hnsw.ef_search`, `vector.hnsw_ef_search`, `vector.ivfflat_probes`
- Output as structured JSON for reproducible comparison

**Cosine search validation:**
- 100 random 384-dimensional vectors (seed 42 for reproducibility)
- Exact cosine distance ordering verified (monotonically non-decreasing)
- Top-5 nearest neighbor search functional on both versions

**HNSW index evaluation:**
- Index creation with explicit parameters: `m = 16, ef_construction = 200, vector_cosine_ops`
- Build time measured (100 vectors, 384d)
- EXPLAIN plan verified for index usage
- Note: with small datasets, planner correctly falls back to sequential scan

**Exact vs ANN comparison setup:**
- Framework for measuring ANN Recall@8 = |ANN_8 intersection Exact_8| / |Exact_8|
- Requires `hnsw.ef_search` tuning for meaningful comparison
- Full comparison deferred to benchmark stage 2 with larger datasets

**halfvec evaluation:**
- Type availability detected via pg_type query
- HALFVEC(384) table creation and insertion validated
- Storage reduction: 50% of float32
- Recall impact pending benchmark stage 2

### Index strategy (from PRD section 5, ADR-003)

| Corpus | Index type | Rationale |
|---|---|---|
| Public | HNSW with iterative scan | Volume justifies ANN; public data not filtered by workspace |
| Private | Exact search | Small per-workspace volumes; no risk of HNSW post-filtering dropping results |

GUCs (`hnsw.ef_search`, `hnsw.iterative_scan`, `max_scan_tuples`) are set explicitly per query or per session - never relying on version-specific defaults.

### pgvector 1.0.0 changes of interest

- Iterative scan enabled by default for HNSW (was opt-in in 0.8.x)
- Drops support for PostgreSQL 13/14
- Default GUC values may differ from 0.8.x

### Benchmark stage 2 plan

| Dimension | Values |
|---|---|
| Corpus size | 10k, 100k, 500k chunks |
| pgvector version | 0.8.x, 1.0.0 |
| Retrieval mode | lexical, exact, HNSW, hybrid |
| Seletivity | 0.1%, 1%, 10% (workspace filter) |
| Metrics | ANN Recall@8, latency, index size, build time |

## Consequences

- **Deferred:** Version choice depends on benchmark stage 2 results. Both 0.8.x and 1.0.0 are functional for the M0 spike.
- **Positive:** The comparison framework is reproducible (fixed seeds, structured output, explicit GUCs).
- **Positive:** halfvec availability detected - potential 50% storage savings if recall impact is acceptable.
- **Constraint:** pgvector 1.0.0 drops PostgreSQL 13/14. If 1.0.0 is chosen, the minimum PostgreSQL version is 15.
- **Constraint:** Explicit GUC configuration is mandatory regardless of version. No reliance on defaults.
- **Risk:** ANN Recall@8 in small workspaces may be low with HNSW post-filtering. This is mitigated by using exact search for private corpus and iterative scan for public corpus.

## Evidence

- `experiments/m0/pgvector/version_test.go` - 5 tests:
  - TestPgvectorVersion - version detection, halfvec availability, GUC inventory (structured JSON output)
  - TestPgvectorCosineSearch - 100 vectors at 384d, top-5 cosine distance ordering verified
  - TestPgvectorHNSWIndex - HNSW index build with m=16, ef_construction=200, EXPLAIN plan analysis
  - TestPgvectorExactVsANN - exact search framework with ef_search=400, top-8 retrieval
  - TestPgvectorHalfvec - halfvec type detection and HALFVEC(384) insertion validation
