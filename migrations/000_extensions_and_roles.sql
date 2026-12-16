-- Migration 000: Extensions, text search configuration, and application roles.
-- Idempotent: safe to re-run on an existing database.

-- ---------------------------------------------------------------------------
-- Extensions
-- ---------------------------------------------------------------------------

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "vector";
CREATE EXTENSION IF NOT EXISTS "unaccent";

-- ---------------------------------------------------------------------------
-- Custom text search configuration: simple + unaccent for mixed-language content
-- (PRD section 7.1: three fixed regconfig branches)
-- ---------------------------------------------------------------------------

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
-- Application role: used by the API/worker at runtime.
-- NOLOGIN, no BYPASSRLS, no superuser privileges.
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'thirdbrain_app') THEN
        CREATE ROLE thirdbrain_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

-- ---------------------------------------------------------------------------
-- Migration role: used exclusively for DDL operations during deploys.
-- NOLOGIN, no superuser privileges.
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'thirdbrain_migrate') THEN
        CREATE ROLE thirdbrain_migrate NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

-- ---------------------------------------------------------------------------
-- Database-level grants
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO thirdbrain_app', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO thirdbrain_migrate', current_database());
END
$$;

GRANT USAGE ON SCHEMA public TO thirdbrain_app;
GRANT CREATE, USAGE ON SCHEMA public TO thirdbrain_migrate;
