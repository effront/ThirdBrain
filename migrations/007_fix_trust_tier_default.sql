-- Fix trust_tier default to match application code.
-- Code always sets trust_tier explicitly ('human_verified' or 'agent_unreviewed'),
-- but the default should match in case of fallback.
ALTER TABLE notes ALTER COLUMN trust_tier SET DEFAULT 'human_verified';
