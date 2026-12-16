-- Migration 004: HNSW index on public_embeddings for multilingual-e5-small (384d).
--
-- Now that ADR-004 baseline model is multilingual-e5-small with 384 dimensions,
-- we can fix the vector column type and create the HNSW index.
--
-- PRD section 5: HNSW only on public corpus; private uses exact search.
-- PRD section 7.2: hnsw.ef_search >= candidates per branch; iterative scan
-- configured explicitly.
--
-- If the model changes (dimension changes), this migration must be replaced
-- with a blue/green reindexing migration per PRD section 7.3.

-- Fix the embedding column to VECTOR(384) so HNSW can be built.
ALTER TABLE public_embeddings
    ALTER COLUMN embedding TYPE vector(384);

-- HNSW index with cosine distance operator.
-- m=16 and ef_construction=200 are conservative defaults for 384d vectors.
CREATE INDEX IF NOT EXISTS idx_public_emb_hnsw
    ON public_embeddings
    USING hnsw (embedding vector_cosine_ops)
    WITH (m = 16, ef_construction = 200);

-- B-tree on model_revision for filtering embeddings by model.
CREATE INDEX IF NOT EXISTS idx_public_emb_model
    ON public_embeddings(model_revision);

CREATE INDEX IF NOT EXISTS idx_private_emb_model
    ON private_embeddings(model_revision);

-- Composite index on private_embeddings for workspace-scoped vector search.
CREATE INDEX IF NOT EXISTS idx_private_emb_ws_model
    ON private_embeddings(workspace_id, model_revision);
