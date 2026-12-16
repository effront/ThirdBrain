-- sync_cursors: lightweight tracking table for external feed sync state.
-- Unlike ingestion_jobs (which requires a UUID FK to sources), this tracks
-- sync progress for external connectors (cvelist, nvd, kev, osv, etc.)
-- by a plain text source key.

CREATE TABLE IF NOT EXISTS sync_cursors (
    source_key  TEXT PRIMARY KEY,
    last_sha    TEXT NOT NULL,
    synced_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT, UPDATE ON sync_cursors TO thirdbrain_app;
