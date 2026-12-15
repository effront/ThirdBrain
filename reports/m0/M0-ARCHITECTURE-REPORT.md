# M0 Architecture Report - Third Brain Sec

**Date:** 2026-12-14
**PRD version:** v2.1.1 (Architecture Freeze Candidate)
**Scope:** M0 Architecture Validation Spike - experimental evidence for ADR decisions

---

## 1. Executive Summary

The M0 spike validated the core architectural decisions for Third Brain Sec (TBS): a self-hosted security intelligence engine exposing knowledge retrieval, advisory lookup, and workspace context via MCP over PostgreSQL with pgvector and FTS.

Seven of ten work packages are complete. The spike produced 6 ADRs (4 accepted, 2 deferred pending benchmarks), confirmed protocol compatibility with ARTEX middleware, validated workspace isolation via RLS, and demonstrated hybrid retrieval with three-branch FTS and RRF fusion.

**Key outcomes:**
- MCP server functional with Go SDK v1.9.1, 8 tools registered, Streamable HTTP + stdio
- ARTEX compatibility confirmed across 5 protocol versions with 1 blocking gap (Accept header - 1-line fix)
- PostgreSQL RLS isolation: zero cross-workspace leakage in A/B matrix
- Hybrid retrieval pipeline: 3 FTS branches + vector cosine + RRF fusion with 100% provenance
- Embedding model candidates documented with complete manifests; choice deferred to benchmark
- pgvector comparison framework ready; version choice deferred to benchmark stage 2

---

## 2. Work Package Status

| ID | Spike | Status | Tests | ADR |
|---|---|---|---|---|
| M0.01 | MCP SDK | Done | 9 | ADR-001 (Accepted) |
| M0.02 | ARTEX | Done | 9 | ADR-002 (Accepted) |
| M0.03 | PostgreSQL | Done | 7 | ADR-003 (Accepted) |
| M0.04 | pgvector | Done | 5 | ADR-006 (Deferred) |
| M0.05 | Embeddings | In progress | 4 | ADR-004 (Deferred) |
| M0.06 | FTS | Done | 5 | ADR-005 (Accepted) |
| M0.07 | Hybrid retrieval | Done | 6 | ADR-005 (Accepted) |
| M0.08 | Evaluation suite | Pending | - | - |
| M0.09 | Failure testing | Pending | - | - |
| M0.10 | Architecture decision | Done | - | This report |

**Total tests written:** 45 (across 7 test files)

---

## 3. ADR Summary

### Accepted decisions

| ADR | Decision | Key evidence |
|---|---|---|
| [ADR-001](../../docs/adr/ADR-001-mcp-sdk.md) | Go SDK v1.9.1 with Streamable HTTP, JSONResponse, stdio | 8 tools registered, 5 protocol versions, SHA-256 digests |
| [ADR-002](../../docs/adr/ADR-002-artex-compatibility.md) | ARTEX integration via JSONResponse mode; GAP-01 blocking | 9 compat tests, Accept header gap documented |
| [ADR-003](../../docs/adr/ADR-003-database-rls.md) | PostgreSQL 17 with RLS, thirdbrain_app role, public/private separation | Zero leakage in A/B matrix, fail-closed, deletion ledger |
| [ADR-005](../../docs/adr/ADR-005-search-architecture.md) | 3-branch FTS + vector cosine + RRF (k=60), provenance preserved | 11 tests across FTS and retrieval packages |

### Deferred decisions

| ADR | What is deferred | Depends on |
|---|---|---|
| [ADR-004](../../docs/adr/ADR-004-embedding-model.md) | Final model choice among 3 candidates | Benchmark stage 1 (gold set PT/EN quality) |
| [ADR-006](../../docs/adr/ADR-006-pgvector-version.md) | pgvector 0.8.x vs 1.0.0 | Benchmark stage 2 (ANN Recall@8 at scale) |

---

## 4. Blocking Criteria Status (PRD Annex A.3)

| Criterion | Status | Evidence |
|---|---|---|
| MCP functional in 2 clients (including ARTEX or fallback) | Partial - GAP-01 pending | ADR-001: server works; ADR-002: ARTEX compat confirmed except Accept header |
| Zero cross-workspace leak in A/B matrix | PASS | ADR-003: TestRLSNotesIsolation, TestRLSPrivateChunksIsolation |
| 100% provenance on results | PASS | ADR-005: TestRRFProvenancePreserved |
| Zero silent chunk truncation | PASS | ADR-004: TestChunkSizeConstraints (all models within 250-450 token range) |
| Private queries never use public index | PASS (by design) | ADR-003: separate public_chunks/private_chunks tables |
| Effective revocation (HTTP + stdio) | Pending | M0.09 not started |
| H-LEDGER-01 scenarios pass | Pending | M0.09 not started; schema supports deletion ledger (TestDeletionLedgerAppendOnly) |

**Summary:** 4 of 7 blocking criteria pass. 1 is partially met (GAP-01 is a 1-line fix on ARTEX side). 2 require M0.09 (failure testing).

---

## 5. Measured Indicators (PRD Annex A.3)

| Indicator | PRD Target | M0 Baseline | Notes |
|---|---|---|---|
| Lexical p95 | <= 250 ms (100k, 10 RPS) | Not yet measured | Requires M0.08 evaluation suite |
| Hybrid p95 | <= 1.5 s | Not yet measured | Requires M0.08 evaluation suite |
| ANN Recall@8 vs exact | >= 0.90 | Framework ready | TestPgvectorExactVsANN sets up comparison; needs scale data |
| Recall@8 (human) | >= 0.85 | Not yet measured | Requires gold set (M0.08) |
| nDCG@8 | >= 0.75 | Not yet measured | Requires gold set (M0.08) |

Performance baselines require the evaluation suite (M0.08) with realistic corpus sizes. The M0 spike confirmed that the retrieval pipeline is functional end-to-end, but quantitative metrics await the benchmark stages.

---

## 6. Gaps and Risks

### Blocking gap

**GAP-01 - Accept header (ADR-002):** The Go MCP SDK requires `Accept: application/json, text/event-stream` in every POST. ARTEX middleware sends only `application/json`. Resolution: 1-line fix on ARTEX side. Without this fix, ARTEX cannot call TBS.

### Non-blocking gaps

| Gap | Description | Resolution timeline |
|---|---|---|
| GAP-02 - Auth | TBS M0 has no authentication; ARTEX sends Bearer tokens | M1 (PRD section 9.1) |
| staticcheck | ARTEX CI runs staticcheck; TBS does not | Add to TBS CI before M1 |
| ONNX benchmark | Embedding model candidates defined but ONNX inference not benchmarked | M0.05 completion |

### Risks tracked

| Risk | Mitigation |
|---|---|
| Embedding model quality on PT-BR | Deferred to benchmark stage 1 with gold set; 3 candidates cover small to large |
| pgvector 1.0.0 compatibility | Comparison framework ready; 0.8.x remains safe baseline |
| HNSW post-filtering in small workspaces | Exact search for private corpus; iterative scan for public (ADR-003/ADR-006) |
| RLS degrading query plans | EXPLAIN ANALYZE with real app role; sequential scan acceptable if budgets met |

---

## 7. Architecture Decisions Linked to PRD

| PRD ADR | PRD Choice | M0 Evidence | M0 ADR |
|---|---|---|---|
| 001 | Go + SDK oficial MCP | Go SDK v1.9.1 validated | ADR-001 |
| 002 | Monolito modular + worker separado | Server and worker separation confirmed by transport modes | (structural) |
| 003 | PostgreSQL + pgvector + FTS | RLS, public/private separation, FTS, pgvector all validated | ADR-003, ADR-005, ADR-006 |
| 004 | Embedding provider interface | 3 candidates with manifests; provider interface implicit in tool schemas | ADR-004 |
| 005 | Jobs duraveis em Postgres | Deletion ledger and idempotency keys tested | ADR-003 |
| 007 | MCP como boundary | 8 tools with typed schemas, structured content | ADR-001 |
| 008 | Read-only by default | Write tools return DEPENDENCY_UNAVAILABLE in M0 | ADR-001 |
| 009 | Fonte publica e privada separadas | Separate public_chunks/private_chunks tables with distinct RLS | ADR-003 |
| 010 | Sem LLM obrigatorio | Retrieval is deterministic; no LLM in the pipeline | ADR-005 |

---

## 8. Test Evidence Inventory

| Test file | Package | Tests | Coverage area |
|---|---|---|---|
| experiments/m0/mcp/server_test.go | main | 9 | Server creation, tool handlers, SHA-256 digests, write-tool errors |
| experiments/m0/artex/compat_test.go | artex_test | 9 | Protocol negotiation, JSONResponse, session lifecycle, Accept gap |
| experiments/m0/postgres/rls_test.go | postgres_test | 7 | RLS isolation, fail-closed, EXPLAIN plans, deletion ledger, idempotency |
| experiments/m0/pgvector/version_test.go | pgvector_test | 5 | Version detection, cosine search, HNSW build, exact vs ANN, halfvec |
| experiments/m0/embeddings/benchmark_test.go | embeddings_test | 4 | Manifest completeness, prefixes, storage estimates, chunk constraints |
| experiments/m0/fts/fts_test.go | fts_test | 5 | English/Portuguese/simple FTS branches, consolidation, GIN explain |
| experiments/m0/retrieval/rrf_test.go | retrieval_test | 6 | RRF fusion, k parameter, 4-branch consolidation, provenance, monotonicity, Recall@K |

---

## 9. Recommendations for M1

1. **Resolve GAP-01** before proceeding: ARTEX middleware adds `text/event-stream` to its Accept header.

2. **Complete M0.08 (evaluation suite):** Build the gold set with >= 100 PT/EN security queries. Run benchmark stage 1 to select the embedding model (ADR-004). Run benchmark stage 2 to compare pgvector versions (ADR-006).

3. **Complete M0.09 (failure testing):** Validate the remaining 2 blocking criteria:
   - Effective revocation in HTTP and stdio with active process
   - H-LEDGER-01 scenarios (all 6 from PRD section 12.4)

4. **Add staticcheck to TBS CI** for ecosystem alignment with ARTEX middleware.

5. **Pin pgvector version** after benchmark stage 2. Configure all GUCs explicitly regardless of version chosen.

6. **Begin M1 (Secure Foundation)** once all 7 blocking criteria pass:
   - Repository structure per PRD section 11
   - Config, auth (OIDC + stdio credential), ACL/RLS, migrations
   - CLI administrative tool
   - Health endpoints with real DB/migration/auth checks
   - CI pipeline with format, lint, vet, race, vulnerability scan

---

## 10. File Index

### ADRs

- `docs/adr/ADR-001-mcp-sdk.md`
- `docs/adr/ADR-002-artex-compatibility.md`
- `docs/adr/ADR-003-database-rls.md`
- `docs/adr/ADR-004-embedding-model.md`
- `docs/adr/ADR-005-search-architecture.md`
- `docs/adr/ADR-006-pgvector-version.md`

### Experiment code

- `experiments/m0/mcp/main.go` - MCP server entry point
- `experiments/m0/mcp/server.go` - tool registrations and handlers
- `experiments/m0/artex/COMPATIBILITY-MATRIX.md` - ARTEX compatibility analysis
- `experiments/m0/postgres/001_baseline.sql` - schema with RLS
- `experiments/m0/pgvector/version_test.go` - pgvector comparison framework
- `experiments/m0/embeddings/model_manifests.json` - embedding model manifests
- `experiments/m0/fts/fts_test.go` - three-branch FTS tests
- `experiments/m0/retrieval/rrf_test.go` - RRF fusion and provenance tests

### Reports

- `reports/m0/M0-SPIKE-REPORT.md` - work package status tracker
- `reports/m0/M0-ARCHITECTURE-REPORT.md` - this document
