# ADR-003: PostgreSQL 17 with Row-Level Security for Workspace Isolation

**Status:** Accepted
**Date:** 2026-12-14

## Context

TBS requires strict workspace isolation: data in one workspace must never be visible to principals of another workspace. The PRD (section 5, ADR-003; section 6) specifies PostgreSQL with pgvector and FTS as the single transactional source of truth, with RLS as defense-in-depth, not as a substitute for application-level policy.

The M0.03 spike validated the following:
- RLS policies using `current_setting('thirdbrain.workspace_id')` as the workspace filter
- A `thirdbrain_app` role without BYPASSRLS, non-owner, with FORCE RLS
- Separation of public corpus (no RLS, accessible by all authenticated principals) and private corpus (RLS-filtered by workspace)
- Deletion ledger as append-only with monotonic sequence numbers
- Idempotency key constraints for deduplication

## Decision

Use PostgreSQL 17 with the following schema design:

**Workspace isolation via RLS:**
- Private tables (notes, observations, evidence, private_chunks, private_embeddings) have RLS policies filtering on `workspace_id = current_setting('thirdbrain.workspace_id')::uuid`
- The `thirdbrain_app` role has no BYPASSRLS, is not the table owner, and has FORCE RLS applied
- Workspace context is set per transaction with `SET LOCAL thirdbrain.workspace_id`, not per connection
- Without a workspace set, private tables return zero rows (fail closed)

**Public/private corpus separation:**
- `public_chunks` and `public_embeddings` are separate tables from `private_chunks` and `private_embeddings`
- Public tables have no RLS; accessible by any authenticated principal with knowledge:read
- Private tables are RLS-protected and require a valid workspace grant
- This physical separation ensures private queries never use a public HNSW index

**Deletion ledger:**
- Append-only table with monotonic BIGSERIAL sequence
- Records object_kind, object_id, action (tombstone/purge/grant_revoked/key_destroyed)
- Stored and replicated outside the main backup scope (PRD section 12.4)
- Supports H-LEDGER-01 reconciliation: after restore, all ledger entries are reapplied before /readyz goes positive

**Idempotency:**
- `idempotency_keys` table with unique constraint on (principal_id, workspace_id, operation, key)
- Same key + same digest returns previous result; same key + different digest returns CONFLICT

**Query plan evaluation:**
- EXPLAIN ANALYZE executed with the thirdbrain_app role (not superuser), RLS active, representative cardinalities
- No functions marked LEAKPROOF without formal security review
- In small workspaces, sequential scan is the correct plan; the criterion is meeting latency budgets, not forcing index usage

## Consequences

- **Positive:** Zero cross-workspace leakage confirmed in A/B isolation matrix tests.
- **Positive:** Fail-closed behavior: no workspace set means no private data visible.
- **Positive:** Deletion ledger provides the foundation for post-restore reconciliation (H-LEDGER-01).
- **Positive:** Idempotency constraint prevents duplicate observations while allowing new revisions.
- **Constraint:** RLS with non-LEAKPROOF operators (FTS, text) may change query plans. Plans must be evaluated with the real application role, not superuser.
- **Constraint:** Workspace context is per-transaction, not per-connection, to work correctly with connection pooling.
- **Risk:** With RLS active and low cardinality, the planner may choose sequential scan for private tables. This is acceptable if latency budgets are met.

## Evidence

- `experiments/m0/postgres/001_baseline.sql` - schema with RLS policies, public/private table separation, deletion ledger, idempotency keys
- `experiments/m0/postgres/rls_test.go` - 7 tests:
  - TestRLSNotesIsolation - alpha workspace cannot see beta's notes and vice versa
  - TestRLSNoWorkspaceSetReturnsEmpty - no workspace set returns 0 rows (fail closed)
  - TestRLSPrivateChunksIsolation - alpha private chunks invisible to beta
  - TestRLSExplainAnalyze - query plans evaluated with thirdbrain_app role and RLS active
  - TestPublicChunksNoRLS - public corpus accessible without workspace_id
  - TestDeletionLedgerAppendOnly - monotonic sequence, append-only behavior
  - TestIdempotencyKeyConstraint - unique constraint enforces idempotency
