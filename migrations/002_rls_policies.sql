-- Migration 002: Row-Level Security policies and role grants.
--
-- PRD invariants:
--   - RLS on all private (workspace-scoped) tables
--   - thirdbrain_app role without BYPASSRLS, FORCE RLS applied
--   - Policy uses current_setting('thirdbrain.workspace_id', true)
--   - deletion_ledger and audit_events are append-only (SELECT + INSERT only)
--   - thirdbrain_app gets no grant on migration-only tables (schema_migrations)

-- ---------------------------------------------------------------------------
-- Enable and force RLS on private tables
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

ALTER TABLE findings ENABLE ROW LEVEL SECURITY;
ALTER TABLE findings FORCE ROW LEVEL SECURITY;

ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE assets FORCE ROW LEVEL SECURITY;

ALTER TABLE relationships ENABLE ROW LEVEL SECURITY;
ALTER TABLE relationships FORCE ROW LEVEL SECURITY;

ALTER TABLE engagements ENABLE ROW LEVEL SECURITY;
ALTER TABLE engagements FORCE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- RLS policies: workspace isolation via transaction-local setting
-- current_setting('thirdbrain.workspace_id', true) returns NULL if not set,
-- which causes the policy to deny all rows (safe default).
-- ---------------------------------------------------------------------------

CREATE POLICY workspace_isolation ON notes
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON observations
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON observation_revisions
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON evidence
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON private_chunks
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON private_embeddings
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON findings
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON assets
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON relationships
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

CREATE POLICY workspace_isolation ON engagements
    USING (workspace_id::text = current_setting('thirdbrain.workspace_id', true));

-- ---------------------------------------------------------------------------
-- Schema-level grants for thirdbrain_migrate (DDL role)
-- ---------------------------------------------------------------------------

GRANT USAGE ON SCHEMA public TO thirdbrain_migrate;
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO thirdbrain_migrate;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO thirdbrain_migrate;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT ALL PRIVILEGES ON TABLES TO thirdbrain_migrate;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT ALL PRIVILEGES ON SEQUENCES TO thirdbrain_migrate;

-- ---------------------------------------------------------------------------
-- Schema-level usage for thirdbrain_app
-- ---------------------------------------------------------------------------

GRANT USAGE ON SCHEMA public TO thirdbrain_app;

-- ---------------------------------------------------------------------------
-- Read-write tables: SELECT, INSERT, UPDATE for thirdbrain_app
-- ---------------------------------------------------------------------------

GRANT SELECT, INSERT, UPDATE ON workspaces TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON principals TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON grants TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON engagements TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON sources TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON documents TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON document_revisions TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON public_chunks TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON public_embeddings TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON private_chunks TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON private_embeddings TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON advisories TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON assets TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON observations TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON observation_revisions TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON findings TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON evidence TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON notes TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON relationships TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON ingestion_jobs TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON corpus_releases TO thirdbrain_app;
GRANT SELECT, INSERT, UPDATE ON idempotency_keys TO thirdbrain_app;

-- ---------------------------------------------------------------------------
-- Append-only tables: SELECT and INSERT only (no UPDATE, no DELETE)
-- ---------------------------------------------------------------------------

GRANT SELECT, INSERT ON deletion_ledger TO thirdbrain_app;
GRANT SELECT, INSERT ON audit_events TO thirdbrain_app;

-- ---------------------------------------------------------------------------
-- Sequence grants for thirdbrain_app (deletion_ledger.sequence is BIGSERIAL)
-- ---------------------------------------------------------------------------

GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO thirdbrain_app;
