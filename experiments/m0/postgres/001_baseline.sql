-- M0.03: Experimental schema for architecture validation
-- NOT a production migration. Spike code only.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "vector";
CREATE EXTENSION IF NOT EXISTS "unaccent";

-- Custom text search config: simple + unaccent for mixed-language content
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_ts_config WHERE cfgname = 'simple_unaccent'
    ) THEN
        CREATE TEXT SEARCH CONFIGURATION simple_unaccent (COPY = simple);
        ALTER TEXT SEARCH CONFIGURATION simple_unaccent
            ALTER MAPPING FOR asciiword, asciihword, hword_asciipart, word, hword, hword_part
            WITH unaccent, simple;
    END IF;
END
$$;

-- ---------------------------------------------------------------------------
-- Application role (non-superuser, no BYPASSRLS)
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'thirdbrain_app') THEN
        CREATE ROLE thirdbrain_app LOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

-- ---------------------------------------------------------------------------
-- Core tables
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS workspaces (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    slug        TEXT NOT NULL UNIQUE,
    classification TEXT NOT NULL DEFAULT 'internal',
    state       TEXT NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS principals (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    subject     TEXT NOT NULL UNIQUE,
    issuer      TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS grants (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    principal_id    UUID NOT NULL REFERENCES principals(id),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    role            TEXT NOT NULL,
    scopes          TEXT[] NOT NULL DEFAULT '{}',
    expires_at      TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT grants_active_check CHECK (revoked_at IS NULL OR revoked_at > created_at)
);

CREATE INDEX idx_grants_principal_workspace ON grants(principal_id, workspace_id)
    WHERE revoked_at IS NULL;

-- ---------------------------------------------------------------------------
-- Sources and documents (public corpus)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS sources (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    visibility      TEXT NOT NULL DEFAULT 'public',
    workspace_id    UUID REFERENCES workspaces(id),
    origin_uri      TEXT,
    source_type     TEXT NOT NULL,
    license         TEXT,
    trust_tier      TEXT NOT NULL DEFAULT 'unreviewed',
    enabled         BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS documents (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    source_id           UUID NOT NULL REFERENCES sources(id),
    canonical_key       TEXT NOT NULL,
    current_revision_id UUID,
    generation          BIGINT NOT NULL DEFAULT 1,
    status              TEXT NOT NULL DEFAULT 'active',
    deleted_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (source_id, canonical_key)
);

CREATE TABLE IF NOT EXISTS document_revisions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id     UUID NOT NULL REFERENCES documents(id),
    sha256          TEXT NOT NULL,
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at    TIMESTAMPTZ,
    license_snapshot TEXT,
    parser_version  TEXT,
    status          TEXT NOT NULL DEFAULT 'pending',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE documents
    ADD CONSTRAINT fk_documents_current_revision
    FOREIGN KEY (current_revision_id) REFERENCES document_revisions(id);

-- ---------------------------------------------------------------------------
-- Public corpus: chunks and embeddings
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public_chunks (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    revision_id     UUID NOT NULL REFERENCES document_revisions(id),
    ordinal         INT NOT NULL,
    heading_path    TEXT,
    body            TEXT NOT NULL,
    token_count     INT NOT NULL,
    language        TEXT NOT NULL DEFAULT 'en',
    ts_config       TEXT NOT NULL DEFAULT 'english',
    tsv_portuguese  TSVECTOR,
    tsv_english     TSVECTOR,
    tsv_simple      TSVECTOR,
    classification  TEXT NOT NULL DEFAULT 'public',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (revision_id, ordinal)
);

CREATE INDEX idx_public_chunks_tsv_pt ON public_chunks USING GIN(tsv_portuguese);
CREATE INDEX idx_public_chunks_tsv_en ON public_chunks USING GIN(tsv_english);
CREATE INDEX idx_public_chunks_tsv_simple ON public_chunks USING GIN(tsv_simple);

CREATE TABLE IF NOT EXISTS public_embeddings (
    chunk_id        UUID NOT NULL REFERENCES public_chunks(id) ON DELETE CASCADE,
    model_revision  TEXT NOT NULL,
    vector_dimension INT NOT NULL,
    embedding       VECTOR,
    status          TEXT NOT NULL DEFAULT 'active',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chunk_id, model_revision)
);

-- HNSW index created after dimension is known from the chosen model
-- Example for 384 dims: CREATE INDEX idx_public_emb_hnsw ON public_embeddings
--     USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 200);

-- ---------------------------------------------------------------------------
-- Private corpus: chunks and embeddings (workspace-scoped)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS private_chunks (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    revision_id     UUID NOT NULL REFERENCES document_revisions(id),
    ordinal         INT NOT NULL,
    heading_path    TEXT,
    body            TEXT NOT NULL,
    token_count     INT NOT NULL,
    language        TEXT NOT NULL DEFAULT 'en',
    ts_config       TEXT NOT NULL DEFAULT 'english',
    tsv_portuguese  TSVECTOR,
    tsv_english     TSVECTOR,
    tsv_simple      TSVECTOR,
    classification  TEXT NOT NULL DEFAULT 'internal',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, revision_id, ordinal)
);

CREATE INDEX idx_private_chunks_ws ON private_chunks(workspace_id);
CREATE INDEX idx_private_chunks_tsv_pt ON private_chunks USING GIN(tsv_portuguese);
CREATE INDEX idx_private_chunks_tsv_en ON private_chunks USING GIN(tsv_english);
CREATE INDEX idx_private_chunks_tsv_simple ON private_chunks USING GIN(tsv_simple);

CREATE TABLE IF NOT EXISTS private_embeddings (
    chunk_id        UUID NOT NULL REFERENCES private_chunks(id) ON DELETE CASCADE,
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    model_revision  TEXT NOT NULL,
    vector_dimension INT NOT NULL,
    embedding       VECTOR,
    status          TEXT NOT NULL DEFAULT 'active',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chunk_id, model_revision)
);

-- No HNSW on private embeddings per PRD: exact search only, filtered by workspace

-- ---------------------------------------------------------------------------
-- Normalized identifiers (B-tree, exact match)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS chunk_identifiers (
    chunk_id        UUID NOT NULL,
    corpus          TEXT NOT NULL CHECK (corpus IN ('public', 'private')),
    identifier_type TEXT NOT NULL,
    identifier_value TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_chunk_identifiers_lookup
    ON chunk_identifiers(identifier_type, identifier_value);

-- ---------------------------------------------------------------------------
-- Advisories
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS advisories (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    aliases         TEXT[] NOT NULL DEFAULT '{}',
    source_revision TEXT,
    published_at    TIMESTAMPTZ,
    modified_at     TIMESTAMPTZ,
    status          TEXT NOT NULL DEFAULT 'active',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_advisories_aliases ON advisories USING GIN(aliases);

-- ---------------------------------------------------------------------------
-- Memory: notes and observations (workspace-scoped)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS notes (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    engagement_id   UUID,
    author          TEXT NOT NULL,
    author_kind     TEXT NOT NULL CHECK (author_kind IN ('human', 'agent', 'producer')),
    body            TEXT NOT NULL,
    revision        INT NOT NULL DEFAULT 1,
    review_status   TEXT NOT NULL DEFAULT 'unreviewed',
    trust_tier      TEXT NOT NULL DEFAULT 'human_reviewed',
    state           TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'tombstoned')),
    deleted_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_notes_workspace ON notes(workspace_id) WHERE state = 'active';

CREATE TABLE IF NOT EXISTS observations (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id        UUID NOT NULL REFERENCES workspaces(id),
    engagement_id       UUID,
    asset_id            UUID,
    producer            TEXT NOT NULL,
    external_id         TEXT NOT NULL,
    current_revision_id UUID,
    status              TEXT NOT NULL DEFAULT 'active',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, producer, external_id)
);

CREATE TABLE IF NOT EXISTS observation_revisions (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    observation_id      UUID NOT NULL REFERENCES observations(id),
    workspace_id        UUID NOT NULL REFERENCES workspaces(id),
    revision_number     INT NOT NULL,
    content_digest      TEXT NOT NULL,
    payload             JSONB NOT NULL,
    producer_version    TEXT,
    observed_at         TIMESTAMPTZ NOT NULL,
    imported_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    evidence_ref        UUID,
    confidence          TEXT,
    review_status       TEXT NOT NULL DEFAULT 'unreviewed',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (observation_id, revision_number)
);

-- ---------------------------------------------------------------------------
-- Evidence
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS evidence (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id        UUID NOT NULL REFERENCES workspaces(id),
    digest              TEXT NOT NULL,
    media_type          TEXT NOT NULL,
    size                BIGINT NOT NULL DEFAULT 0,
    storage_key         TEXT,
    encryption_key_ref  TEXT,
    producer            TEXT NOT NULL,
    classification      TEXT NOT NULL DEFAULT 'internal',
    retention_until     TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Deletion ledger (append-only)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS deletion_ledger (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    object_kind     TEXT NOT NULL,
    object_id       UUID NOT NULL,
    workspace_id    UUID,
    action          TEXT NOT NULL CHECK (action IN ('tombstone', 'purge', 'grant_revoked', 'key_destroyed')),
    effective_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor_id        UUID,
    sequence        BIGSERIAL NOT NULL
);

CREATE INDEX idx_deletion_ledger_sequence ON deletion_ledger(sequence);

-- ---------------------------------------------------------------------------
-- Idempotency keys
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS idempotency_keys (
    principal_id    UUID NOT NULL,
    workspace_id    UUID NOT NULL,
    operation       TEXT NOT NULL,
    key             TEXT NOT NULL,
    request_digest  TEXT NOT NULL,
    result_ref      TEXT,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (principal_id, workspace_id, operation, key)
);

-- ---------------------------------------------------------------------------
-- Ingestion jobs
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS ingestion_jobs (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    source_id       UUID NOT NULL REFERENCES sources(id),
    cursor          TEXT,
    lease_owner     TEXT,
    lease_generation BIGINT NOT NULL DEFAULT 0,
    lease_until     TIMESTAMPTZ,
    attempts        INT NOT NULL DEFAULT 0,
    available_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    state           TEXT NOT NULL DEFAULT 'pending',
    last_error_code TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_ingestion_jobs_pending
    ON ingestion_jobs(available_at)
    WHERE state IN ('pending', 'retry');

-- ---------------------------------------------------------------------------
-- Audit events (minimal)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS audit_events (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    actor_id        UUID,
    workspace_id    UUID,
    action          TEXT NOT NULL,
    object_ref      TEXT,
    outcome         TEXT NOT NULL,
    trace_id        TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_events_workspace ON audit_events(workspace_id, created_at);

-- ---------------------------------------------------------------------------
-- Row-Level Security policies
-- ---------------------------------------------------------------------------

ALTER TABLE notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE notes FORCE ROW LEVEL SECURITY;

ALTER TABLE observations ENABLE ROW LEVEL SECURITY;
ALTER TABLE observations FORCE ROW LEVEL SECURITY;

ALTER TABLE observation_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE observation_revisions FORCE ROW LEVEL SECURITY;

ALTER TABLE evidence ENABLE ROW LEVEL SECURITY;
ALTER TABLE evidence FORCE ROW LEVEL SECURITY;

ALTER TABLE private_chunks ENABLE ROW LEVEL SECURITY;
ALTER TABLE private_chunks FORCE ROW LEVEL SECURITY;

ALTER TABLE private_embeddings ENABLE ROW LEVEL SECURITY;
ALTER TABLE private_embeddings FORCE ROW LEVEL SECURITY;

-- RLS policies use current_setting('thirdbrain.workspace_id')
-- set per-transaction by the application before queries

CREATE POLICY workspace_isolation_notes ON notes
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation_observations ON observations
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation_obs_revisions ON observation_revisions
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation_evidence ON evidence
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation_private_chunks ON private_chunks
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation_private_embeddings ON private_embeddings
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

-- Grant table access to app role (SELECT only for spike)
GRANT SELECT ON ALL TABLES IN SCHEMA public TO thirdbrain_app;

-- ---------------------------------------------------------------------------
-- Seed data for M0 spike
-- ---------------------------------------------------------------------------

INSERT INTO workspaces (id, slug, classification, state)
VALUES
    ('00000000-0000-0000-0000-000000000001', 'workspace-alpha', 'internal', 'active'),
    ('00000000-0000-0000-0000-000000000002', 'workspace-beta', 'internal', 'active')
ON CONFLICT (slug) DO NOTHING;
