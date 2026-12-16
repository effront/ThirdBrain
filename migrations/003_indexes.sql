-- Migration 003: Indexes for search, retrieval, and operational queries.
--
-- GIN on tsvector columns (three fixed regconfig branches per PRD section 7.1)
-- HNSW on public_embeddings ONLY (never on private, PRD section 5 ADR-003)
-- B-tree on workspace_id columns for RLS performance
-- Specialized indexes for SKIP LOCKED, idempotency, and audit trails

-- ---------------------------------------------------------------------------
-- Full-text search: GIN indexes on tsvector columns
-- ---------------------------------------------------------------------------

-- public_chunks: three tsvector branches
CREATE INDEX IF NOT EXISTS idx_public_chunks_tsv_pt
    ON public_chunks USING GIN(tsv_portuguese);

CREATE INDEX IF NOT EXISTS idx_public_chunks_tsv_en
    ON public_chunks USING GIN(tsv_english);

CREATE INDEX IF NOT EXISTS idx_public_chunks_tsv_simple
    ON public_chunks USING GIN(tsv_simple);

-- private_chunks: three tsvector branches
CREATE INDEX IF NOT EXISTS idx_private_chunks_tsv_pt
    ON private_chunks USING GIN(tsv_portuguese);

CREATE INDEX IF NOT EXISTS idx_private_chunks_tsv_en
    ON private_chunks USING GIN(tsv_english);

CREATE INDEX IF NOT EXISTS idx_private_chunks_tsv_simple
    ON private_chunks USING GIN(tsv_simple);

-- ---------------------------------------------------------------------------
-- Vector search: HNSW on public_embeddings ONLY
-- PRD section 5: "HNSW so no publico"; private uses exact search filtered
-- by workspace. HNSW requires a fixed-dimension column (VECTOR(N)), which
-- depends on the embedding model chosen at deploy time. The index will be
-- created by a later migration in M2 when the dimension is known.
-- See: ALTER TABLE public_embeddings ALTER COLUMN embedding TYPE vector(N);
--      CREATE INDEX idx_public_emb_hnsw ON public_embeddings
--          USING hnsw (embedding vector_cosine_ops) WITH (m=16, ef_construction=200);
-- ---------------------------------------------------------------------------

-- ---------------------------------------------------------------------------
-- Advisory aliases: GIN for array containment queries
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_advisories_aliases
    ON advisories USING GIN(aliases);

-- ---------------------------------------------------------------------------
-- B-tree indexes on workspace_id for RLS predicate performance
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_private_chunks_ws
    ON private_chunks(workspace_id);

CREATE INDEX IF NOT EXISTS idx_private_embeddings_ws
    ON private_embeddings(workspace_id);

CREATE INDEX IF NOT EXISTS idx_notes_ws_active
    ON notes(workspace_id)
    WHERE state = 'active';

CREATE INDEX IF NOT EXISTS idx_observations_ws
    ON observations(workspace_id);

CREATE INDEX IF NOT EXISTS idx_observation_revisions_ws
    ON observation_revisions(workspace_id);

CREATE INDEX IF NOT EXISTS idx_evidence_ws
    ON evidence(workspace_id);

CREATE INDEX IF NOT EXISTS idx_findings_ws
    ON findings(workspace_id);

CREATE INDEX IF NOT EXISTS idx_assets_ws
    ON assets(workspace_id);

CREATE INDEX IF NOT EXISTS idx_relationships_ws
    ON relationships(workspace_id);

CREATE INDEX IF NOT EXISTS idx_engagements_ws
    ON engagements(workspace_id);

-- ---------------------------------------------------------------------------
-- Grants: active grants lookup by principal + workspace
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_grants_principal_workspace
    ON grants(principal_id, workspace_id)
    WHERE revoked_at IS NULL;

-- ---------------------------------------------------------------------------
-- Deletion ledger: workspace + sequence for reconciliation queries
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_deletion_ledger_ws_seq
    ON deletion_ledger(workspace_id, sequence);

-- ---------------------------------------------------------------------------
-- Audit events: workspace + timestamp for audit trail queries
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_audit_events_ws_ts
    ON audit_events(workspace_id, created_at);

-- ---------------------------------------------------------------------------
-- Ingestion jobs: SKIP LOCKED pattern (pending/retry jobs by availability)
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_ingestion_jobs_pending
    ON ingestion_jobs(state, available_at)
    WHERE state IN ('pending', 'retry');

-- ---------------------------------------------------------------------------
-- Idempotency keys: lookup by principal, workspace, operation, key
-- (covered by PK but explicit for clarity in explain plans)
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_idempotency_keys_lookup
    ON idempotency_keys(principal_id, workspace_id, operation, key);

-- ---------------------------------------------------------------------------
-- Sources: workspace_id for workspace-scoped source queries
-- ---------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_sources_ws
    ON sources(workspace_id)
    WHERE workspace_id IS NOT NULL;
