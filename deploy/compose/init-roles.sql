-- Create application roles for ThirdBrain
-- Runs on first container init via docker-entrypoint-initdb.d

DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'thirdbrain_app') THEN
    CREATE ROLE thirdbrain_app LOGIN PASSWORD 'thirdbrain_dev';
  END IF;
  IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'thirdbrain_migrate') THEN
    CREATE ROLE thirdbrain_migrate LOGIN PASSWORD 'thirdbrain_dev';
  END IF;
END
$$;

-- Grant connect to both roles
GRANT CONNECT ON DATABASE thirdbrain TO thirdbrain_app;
GRANT CONNECT ON DATABASE thirdbrain TO thirdbrain_migrate;

-- thirdbrain_migrate needs superuser for CREATE EXTENSION in migration 000.
-- In production, extensions are pre-installed by the DBA; this is dev-only.
ALTER ROLE thirdbrain_migrate SUPERUSER;
GRANT ALL ON SCHEMA public TO thirdbrain_migrate;
