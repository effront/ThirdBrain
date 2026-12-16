-- Migration 005: Expression index on advisories.aliases[1] for ON CONFLICT upsert.
--
-- The CVE List adapter uses ON CONFLICT ((aliases[1])) which requires
-- a unique index on the expression aliases[1]. The GIN index from 003
-- supports containment queries (@>, &&) but not expression-based conflict
-- resolution.

CREATE UNIQUE INDEX IF NOT EXISTS idx_advisories_alias1
    ON advisories ((aliases[1]));
