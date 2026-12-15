# M0 Spike Report - Architecture Validation

**Status:** Complete - pending DB integration benchmarks
**Started:** 2026-12-14

## Work Packages

| ID | Spike | Status | Notes |
|---|---|---|---|
| M0.01 | MCP SDK | Done | Go server, 8 tools, Streamable HTTP + stdio, 11 tests (HTTP transport, mid-session revocation) |
| M0.02 | ARTEX | Done | Compatibility matrix, 9 tests, 1 blocking gap (Accept header) |
| M0.03 | PostgreSQL | Done | Schema with RLS, 13 isolation tests (FTS, vector, cache, observations, embeddings), EXPLAIN ANALYZE BUFFERS, CI schema load |
| M0.04 | pgvector | Done | Version detection, cosine search, HNSW build, exact vs ANN, halfvec, 5 tests |
| M0.05 | Embeddings | Done | Manifests defined, 4 validation tests, ONNX benchmark deferred to M1 |
| M0.06 | FTS | Done | 3 regconfig branches, consolidation, GIN explain, 5 tests |
| M0.07 | Hybrid retrieval | Done | RRF fusion, 4-branch consolidation, provenance format validation, conflict resolution, Recall@K, 7 tests |
| M0.08 | Evaluation suite | Done | 22 EN + 22 PT chunks, 20 gold queries, Recall@K + nDCG@K harness, subword tokenizer, 17 tests |
| M0.09 | Failure testing | Done | A/B leak matrix, grant revocation, ledger durability, H-LEDGER-01 (scenarios 1-2-6), stdio revocation with active process, 11 tests |
| M0.10 | Architecture decision | Done | 7 ADRs (4 accepted, 3 deferred), architecture report |

## Decisions Made

| Decision | Choice | Evidence |
|---|---|---|
| Hash algorithm | SHA-256 | Project-wide standard for content integrity |
| Go SDK version | v1.9.1 | 5 protocol versions supported, JSONResponse mode available |
| MCP protocol | 2025-06-18 (artex) | Server auto-negotiates to client's requested version |
| Transport mode | Streamable HTTP + JSONResponse | artex-middleware does not parse SSE; JSONResponse: true solves it |
| Accept header gap | artex must add text/event-stream | SDK requires both Accept types even with JSONResponse |
| pgvector version | TBD | Pending M0.04 |
| Embedding model | TBD | Pending M0.05 |

## Blocking Criteria Status

- [x] MCP functional in two clients - SDK test client + ARTEX fallback documented (GAP-01)
- [x] Zero cross-workspace leak in A/B matrix - RLS isolation (M0.03: 13 tests including FTS, vector, cache, observation_revisions, private_embeddings) + leak matrix (M0.09)
- [x] 100% provenance on results - RRF preserves provenance through fusion with format validation and conflict resolution (M0.07)
- [~] Zero silent chunk truncation - subword tokenizer heuristic validated (10 test cases), ONNX tokenizer deferred to M1 benchmark
- [x] Private queries never use public index - EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) with execution timing + TestPrivateQueryNeverUsesPublicIndex (M0.03)
- [x] Effective revocation (HTTP + stdio) - TestHTTPRevocationMidSession (real httptest server), TestStdioRevocationWithActiveProcess (goroutine revalidation <100ms) (M0.01, M0.09)
- [x] H-LEDGER-01 scenarios pass - 11 failure tests: scenarios 1 (crash outbox), 2 (WAL preservation), 6 (idempotent publication) + full matrix (M0.09)

## Measured Indicators

| Indicator | PRD Target | Baseline | Notes |
|---|---|---|---|
| Lexical p95 | ≤ 250 ms | - | Requires DB benchmark (M1) |
| Hybrid p95 | ≤ 1.5 s | - | Requires DB benchmark (M1) |
| ANN Recall@8 | ≥ 0.90 | - | Requires ONNX + pgvector benchmark (M1) |
| Recall@8 (human) | ≥ 0.85 | - | Gold set ready (22 EN + 22 PT chunks, 20 queries) |
| nDCG@8 | ≥ 0.75 | - | Metric computation validated in eval harness |

## Test Summary

| Package | Tests | Status |
|---|---|---|
| m0/mcp | 11 | Pass |
| m0/artex | 9 | Pass |
| m0/postgres | 13 | Pass (skip without DB) |
| m0/pgvector | 5 | Pass (skip without DB) |
| m0/embeddings | 4 | Pass |
| m0/fts | 5 | Pass (skip without DB) |
| m0/retrieval | 7 | Pass |
| m0/benchmarks | 17 | Pass |
| m0/durability | 11 | Pass (DB tests skip, unit tests always run) |
| **Total** | **82** | **All passing with -race** |
