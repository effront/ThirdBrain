-- Migration 001: Baseline production schema per PRD v2.1.1 section 6.
--
-- Every PRD entity is represented below. Column names follow the PRD domain
-- model; "body" is used instead of "text" for chunk content to avoid
-- collision with the TEXT type name.
--
-- Conventions:
--   - IDs are UUID DEFAULT uuid_generate_v4()
--   - created_at TIMESTAMPTZ NOT NULL DEFAULT now() on every table
--   - updated_at TIMESTAMPTZ on mutable tables (application-managed)
--   - schema_version TEXT on integration objects
--   - Composite FKs (workspace+id) on private relational boundaries

-- ---------------------------------------------------------------------------
-- workspaces
-- PRD: id, slug, classification, retention_policy_id, state
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS workspaces (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    slug                TEXT NOT NULL UNIQUE,
    classification      TEXT NOT NULL DEFAULT 'internal',
    retention_policy_id UUID,
    state               TEXT NOT NULL DEFAULT 'active',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- principals
-- PRD: subject, issuer (identity entity, referenced by grants)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS principals (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    subject     TEXT NOT NULL UNIQUE,
    issuer      TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- grants
-- PRD: subject, issuer, workspace_id, role, scopes, expiry, revoked_at
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS grants (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    principal_id    UUID NOT NULL REFERENCES principals(id),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    role            TEXT NOT NULL,
    scopes          TEXT[] NOT NULL DEFAULT '{}',
    expiry          TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ,
    CONSTRAINT grants_revocation_after_creation CHECK (
        revoked_at IS NULL OR revoked_at > created_at
    )
);

-- ---------------------------------------------------------------------------
-- engagements
-- PRD: id, workspace_id, purpose, owner, authorized_scope_ref, starts_at,
--      ends_at, status
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS engagements (
    id                      UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id            UUID NOT NULL REFERENCES workspaces(id),
    purpose                 TEXT NOT NULL,
    owner                   TEXT NOT NULL,
    authorized_scope_ref    TEXT,
    starts_at               TIMESTAMPTZ,
    ends_at                 TIMESTAMPTZ,
    status                  TEXT NOT NULL DEFAULT 'active',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ,
    UNIQUE (workspace_id, id)
);

-- ---------------------------------------------------------------------------
-- sources
-- PRD: id, visibility, workspace_id, origin_uri, source_type, license,
--      trust_tier, refresh_policy, enabled
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS sources (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    visibility      TEXT NOT NULL DEFAULT 'public',
    workspace_id    UUID REFERENCES workspaces(id),
    origin_uri      TEXT,
    source_type     TEXT NOT NULL,
    license         TEXT,
    trust_tier      TEXT NOT NULL DEFAULT 'unreviewed',
    refresh_policy  TEXT,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- documents
-- PRD: id, source_id, canonical_key, current_revision_id, generation,
--      status, deleted_at; unique source+canonical_key
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS documents (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    source_id           UUID NOT NULL REFERENCES sources(id),
    canonical_key       TEXT NOT NULL,
    current_revision_id UUID,
    generation          BIGINT NOT NULL DEFAULT 1,
    status              TEXT NOT NULL DEFAULT 'active',
    deleted_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ,
    UNIQUE (source_id, canonical_key)
);

-- ---------------------------------------------------------------------------
-- document_revisions
-- PRD: id, document_id, sha256, fetched_at, published_at, license_snapshot,
--      raw_object_key, parser_version, status
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS document_revisions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id     UUID NOT NULL REFERENCES documents(id),
    sha256          TEXT NOT NULL,
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at    TIMESTAMPTZ,
    license_snapshot TEXT,
    raw_object_key  TEXT,
    parser_version  TEXT,
    status          TEXT NOT NULL DEFAULT 'pending',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Circular FK: documents.current_revision_id -> document_revisions.id
ALTER TABLE documents
    ADD CONSTRAINT fk_documents_current_revision
    FOREIGN KEY (current_revision_id) REFERENCES document_revisions(id);

-- ---------------------------------------------------------------------------
-- public_chunks (public corpus)
-- PRD: id, revision_id, ordinal, heading_path, text (body), token_count,
--      language, ts_config, tsvector, classification; unique revision+ordinal
-- Three tsvector columns for fixed regconfig branches (PRD section 7.1)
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

-- ---------------------------------------------------------------------------
-- public_embeddings (public corpus - HNSW allowed here)
-- PRD: chunk_id, model_revision, vector_dimension, embedding, status
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS public_embeddings (
    chunk_id        UUID NOT NULL REFERENCES public_chunks(id) ON DELETE CASCADE,
    model_revision  TEXT NOT NULL,
    vector_dimension INT NOT NULL,
    embedding       VECTOR,
    status          TEXT NOT NULL DEFAULT 'active',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chunk_id, model_revision)
);

-- ---------------------------------------------------------------------------
-- private_chunks (workspace-scoped corpus)
-- Same structure as public_chunks with mandatory workspace_id.
-- Unique constraint includes workspace_id for composite safety.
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

-- ---------------------------------------------------------------------------
-- private_embeddings (workspace-scoped, NO HNSW per PRD section 5 ADR-003)
-- Exact search only, filtered by workspace.
-- ---------------------------------------------------------------------------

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

-- ---------------------------------------------------------------------------
-- advisories
-- PRD: id, aliases, source_revision, affected_ranges, published_at,
--      modified_at, status, references
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS advisories (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    aliases         TEXT[] NOT NULL DEFAULT '{}',
    source_revision TEXT,
    affected_ranges JSONB,
    published_at    TIMESTAMPTZ,
    modified_at     TIMESTAMPTZ,
    status          TEXT NOT NULL DEFAULT 'active',
    refs            JSONB,
    schema_version  TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- assets
-- PRD: id, workspace_id, canonical_key, kind, display_label, classification
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS assets (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    canonical_key   TEXT NOT NULL,
    kind            TEXT NOT NULL,
    display_label   TEXT,
    classification  TEXT NOT NULL DEFAULT 'internal',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, canonical_key)
);

-- ---------------------------------------------------------------------------
-- observations
-- PRD: id, workspace_id, engagement_id, asset_id, producer, external_id,
--      current_revision_id, status; unique (workspace_id, producer, external_id)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS observations (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id        UUID NOT NULL REFERENCES workspaces(id),
    engagement_id       UUID,
    asset_id            UUID,
    producer            TEXT NOT NULL,
    external_id         TEXT NOT NULL,
    current_revision_id UUID,
    status              TEXT NOT NULL DEFAULT 'active',
    schema_version      TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ,
    UNIQUE (workspace_id, producer, external_id),
    UNIQUE (workspace_id, id),
    CONSTRAINT fk_observations_engagement
        FOREIGN KEY (workspace_id, engagement_id)
        REFERENCES engagements(workspace_id, id),
    CONSTRAINT fk_observations_asset
        FOREIGN KEY (workspace_id, asset_id)
        REFERENCES assets(workspace_id, id)
);

-- ---------------------------------------------------------------------------
-- observation_revisions
-- PRD: id, observation_id, workspace_id, revision_number, content_digest,
--      payload, producer_version, observed_at, imported_at, evidence_ref,
--      confidence, review_status; unique (observation_id, revision_number);
--      FK composta (workspace_id, observation_id)
-- Immutable after write (no updated_at).
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS observation_revisions (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    observation_id      UUID NOT NULL,
    workspace_id        UUID NOT NULL,
    revision_number     INT NOT NULL,
    content_digest      TEXT NOT NULL,
    payload             JSONB NOT NULL,
    producer_version    TEXT,
    observed_at         TIMESTAMPTZ NOT NULL,
    imported_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    evidence_ref        UUID,
    confidence          TEXT,
    review_status       TEXT NOT NULL DEFAULT 'unreviewed',
    schema_version      TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (observation_id, revision_number),
    CONSTRAINT fk_obs_rev_workspace_observation
        FOREIGN KEY (workspace_id, observation_id)
        REFERENCES observations(workspace_id, id)
);

-- Circular FK: observations.current_revision_id -> observation_revisions.id
ALTER TABLE observations
    ADD CONSTRAINT fk_observations_current_revision
    FOREIGN KEY (current_revision_id) REFERENCES observation_revisions(id);

-- ---------------------------------------------------------------------------
-- findings
-- PRD: id, workspace_id, engagement_id, asset_id, summary, status,
--      severity, created_by, reviewed_by
-- Created and triaged only via administrative CLI in the MVP.
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS findings (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    engagement_id   UUID,
    asset_id        UUID,
    summary         TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'hypothesis',
    severity        TEXT,
    created_by      UUID,
    reviewed_by     UUID,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ,
    CONSTRAINT fk_findings_engagement
        FOREIGN KEY (workspace_id, engagement_id)
        REFERENCES engagements(workspace_id, id),
    CONSTRAINT fk_findings_asset
        FOREIGN KEY (workspace_id, asset_id)
        REFERENCES assets(workspace_id, id)
);

-- ---------------------------------------------------------------------------
-- evidence
-- PRD: id, workspace_id, digest, media_type, size, storage_key,
--      encryption_key_ref, producer, classification, retention_until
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
    schema_version      TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ,
    UNIQUE (workspace_id, id)
);

-- ---------------------------------------------------------------------------
-- notes
-- PRD: id, workspace_id, engagement_id, author, author_kind, body, revision,
--      review_status, trust_tier, state, deleted_at
-- author_kind derived by server from identity (PRD section 6.1)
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
    schema_version  TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ,
    CONSTRAINT fk_notes_engagement
        FOREIGN KEY (workspace_id, engagement_id)
        REFERENCES engagements(workspace_id, id)
);

-- ---------------------------------------------------------------------------
-- relationships
-- PRD: workspace_id, from_id, to_id, kind, evidence_id, confidence
-- Adjacency relational model before graph DB (PRD section 6).
-- from_id/to_id reference polymorphic entities (documents, assets, etc.).
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS relationships (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id    UUID NOT NULL REFERENCES workspaces(id),
    from_id         UUID NOT NULL,
    to_id           UUID NOT NULL,
    kind            TEXT NOT NULL,
    evidence_id     UUID,
    confidence      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ,
    UNIQUE (workspace_id, from_id, to_id, kind)
);

-- ---------------------------------------------------------------------------
-- ingestion_jobs
-- PRD: id, source_id, cursor, lease_owner, lease_generation, lease_until,
--      attempts, available_at, state, last_error_code
-- Workers use SELECT ... FOR UPDATE SKIP LOCKED.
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
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- deletion_ledger (append-only)
-- PRD: id, object_kind, object_id, workspace_id, action, effective_at,
--      actor_id, sequence
-- Only identifiers and digests, never content.
-- No UPDATE/DELETE grants for thirdbrain_app.
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS deletion_ledger (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    object_kind     TEXT NOT NULL,
    object_id       UUID NOT NULL,
    workspace_id    UUID,
    action          TEXT NOT NULL CHECK (
        action IN ('tombstone', 'purge', 'grant_revoked', 'key_destroyed')
    ),
    effective_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor_id        UUID,
    sequence        BIGSERIAL NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- audit_events (append-only)
-- PRD: id, actor_id, workspace_id, action, object_ref, outcome, trace_id,
--      timestamp (stored as created_at)
-- Minimized metadata; no query/result content.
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

-- ---------------------------------------------------------------------------
-- corpus_releases
-- PRD: id, published_at, index_version, manifest_hash, state
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS corpus_releases (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    published_at    TIMESTAMPTZ,
    index_version   TEXT NOT NULL,
    manifest_hash   TEXT NOT NULL,
    state           TEXT NOT NULL DEFAULT 'draft',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- idempotency_keys
-- PRD: principal_id, workspace_id, operation, key, request_digest,
--      result_ref, expiry
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS idempotency_keys (
    principal_id    UUID NOT NULL,
    workspace_id    UUID NOT NULL,
    operation       TEXT NOT NULL,
    key             TEXT NOT NULL,
    request_digest  TEXT NOT NULL,
    result_ref      TEXT,
    expiry          TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (principal_id, workspace_id, operation, key)
);
