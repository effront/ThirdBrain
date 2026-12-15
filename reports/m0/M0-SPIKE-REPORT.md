# M0 Spike Report - Architecture Validation

**Status:** In progress
**Started:** 2026-12-14

## Work Packages

| ID | Spike | Status | Notes |
|---|---|---|---|
| M0.01 | MCP SDK | Done | Go server, 8 tools, Streamable HTTP + stdio, 9 tests |
| M0.02 | ARTEX | Done | Compatibility matrix, 9 tests, 1 blocking gap (Accept header) |
| M0.03 | PostgreSQL | Done | Schema with RLS, 7 isolation tests, CI schema load |
| M0.04 | pgvector | Done | Version detection, cosine search, HNSW build, exact vs ANN, halfvec, 5 tests |
| M0.05 | Embeddings | In progress | Manifests defined, 4 validation tests, ONNX benchmark pending |
| M0.06 | FTS | Done | 3 regconfig branches, consolidation, GIN explain, 5 tests |
| M0.07 | Hybrid retrieval | Done | RRF fusion, 4-branch consolidation, provenance, Recall@K, 6 tests |
| M0.08 | Evaluation suite | Pending | Gold set PT/EN |
| M0.09 | Failure testing | Pending | Isolation, revocation, H-LEDGER-01 |
| M0.10 | Architecture decision | Pending | Final ADRs |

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

- [ ] MCP functional in two clients (including ARTEX or fallback)
- [ ] Zero cross-workspace leak in A/B matrix
- [ ] 100% provenance on results
- [ ] Zero silent chunk truncation
- [ ] Private queries never use public index
- [ ] Effective revocation (HTTP + stdio)
- [ ] H-LEDGER-01 scenarios pass

## Measured Indicators

| Indicator | PRD Target | Baseline | Notes |
|---|---|---|---|
| Lexical p95 | ≤ 250 ms | - | |
| Hybrid p95 | ≤ 1.5 s | - | |
| ANN Recall@8 | ≥ 0.90 | - | |
| Recall@8 (human) | ≥ 0.85 | - | |
| nDCG@8 | ≥ 0.75 | - | |
