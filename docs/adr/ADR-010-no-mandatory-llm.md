# ADR-010: No Mandatory LLM Dependency

**Status:** Accepted
**Date:** 2026-12-16

## Context

TBS is a retrieval and knowledge management engine, not a generation engine. PRD section 7.2 step 6 states: "Nenhuma geracao de conclusao sem evidencia; quando insuficiente, `no_results` ou `insufficient_evidence`." The MCP client (e.g. Claude via ARTEX) is responsible for synthesis; TBS provides evidence.

Depending on a cloud LLM API for retrieval would introduce latency, cost, availability risk, and a data exfiltration vector (chunks sent to a third-party endpoint). It would also make retrieval non-deterministic - the same query could return different results depending on LLM behavior.

## Decision

TBS retrieval is deterministic and does not require any LLM:

1. **Embedding provider is local.** The embedding sidecar (`deploy/compose/embedding-sidecar/`) runs `intfloat/multilingual-e5-small` locally. No chunk content leaves the deployment boundary for embedding.

2. **Degraded mode when embeddings unavailable.** When the embedding provider is nil or returns an error, the hybrid engine falls back to lexical-only search with `status: "degraded"` and `retrieval_mode: "lexical_only"`. The system remains functional - FTS across three branches (portuguese, english, simple_unaccent) still returns ranked results with full provenance.

3. **No LLM in the retrieval path.** RRF fusion, identifier matching, and result assembly are deterministic algorithms. TBS never calls an LLM to rerank, summarize, or interpret results. The optional reranker mentioned in PRD section 7.2 step 5 is explicitly "local" and deferred to post-benchmark.

4. **No generated conclusions.** TBS returns chunks with source, revision, and timestamps. It never generates text that was not in the original documents.

## Consequences

- TBS can run air-gapped or in environments where cloud LLM access is prohibited
- Retrieval latency is bounded by database query time + local embedding inference (~50ms for multilingual-e5-small)
- The embedding sidecar is the only ML dependency; it can be replaced with any provider implementing the `embeddings.Provider` interface
- If the sidecar is down, search degrades gracefully instead of failing entirely
- MCP clients that want LLM-powered synthesis do so on their side, using TBS results as grounding evidence

## Evidence

- `internal/retrieval/hybrid.go` - degraded mode fallback (nil provider path)
- `internal/embeddings/provider.go` - Provider interface, local-only
- `deploy/compose/embedding-sidecar/` - local sidecar, no cloud calls
- `tests/goldset/goldset_test.go` - TestGoldSet_DegradedLexical validates lexical-only mode
- PRD section 7.2 step 6 - no generation without evidence
- PRD section 7.2 step 5 - reranker local, optional
