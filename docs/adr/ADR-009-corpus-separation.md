# ADR-009: Public/Private Corpus Separation

**Status:** Accepted
**Date:** 2026-12-16

## Context

TBS manages two classes of content with different access and indexing requirements:

- **Public corpus:** curated advisories and public documentation, readable by any authenticated principal
- **Private corpus:** workspace-specific knowledge, observations, and notes, readable only within the owning workspace

PRD section 6 and Errata E07 require that these corpora be physically separated - distinct tables or partitions - so that the PostgreSQL query planner cannot use a global HNSW index when answering a private query.

## Decision

Public and private content use separate table pairs:

| Table | Corpus | Index |
|---|---|---|
| `public_chunks` / `public_embeddings` | Public | GIN (FTS) + HNSW (vector, cosine, m=16, ef=200) |
| `private_chunks` / `private_embeddings` | Private | GIN (FTS) + B-tree on `(workspace_id, model_revision)` |

Private embeddings use exact cosine-distance scan (`ORDER BY embedding <=> $1::vector`) filtered by `workspace_id`. No HNSW index exists on private tables.

The retrieval engine (`internal/retrieval/`) uses separate SQL constants for each corpus:

- `publicVectorSQL` / `privateVectorSQL` in `vector.go`
- `searchCorpus("public_chunks", ...)` / `searchCorpus("private_chunks", ...)` in `fts.go`

RRF fusion in `hybrid.go` merges results from both corpora only when the caller has grants for both.

## Consequences

- The query planner cannot choose HNSW for private queries - there is no index to choose
- Private queries scale linearly with workspace size; this is acceptable for workspace-sized corpora and avoids leaking ordering information through approximate indices
- Adding HNSW to private tables in the future would require a new ADR, threat model review, and workspace-partitioned indices
- Migration 004 creates the HNSW index only on `public_embeddings`

## Evidence

- `migrations/001_baseline_schema.sql` - separate table definitions
- `migrations/004_hnsw_384.sql` - HNSW only on public_embeddings
- `internal/retrieval/vector.go` - separate SQL for public vs private
- `internal/retrieval/fts.go` - corpus parameter routes to correct table
- PRD section 6 - corpus separation table
- PRD Errata E07 - physical separation requirement
