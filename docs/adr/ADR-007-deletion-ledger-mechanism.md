# ADR-007: Deletion Ledger Mechanism

**Status:** Deferred - pending M1 benchmark
**Date:** 2026-12-14

## Context

The PRD (section 12.4) defines two candidates for deletion durability:

- **Candidate A (local outbox first):** record the deletion intention in a local outbox table within the same transaction as the deletion. The outbox is reprocessed before `/readyz`. If the database is lost definitively before external replication, both the deletion and the intention disappear together - consistent but not durable across two independent systems.

- **Candidate B (external intention first):** record the intention in external durable storage and await confirmation before committing the local deletion. The reconciliation replays external intentions idempotently, including those never committed locally. Cost: deletion depends on external storage availability (fail-closed: without external confirmation, deletion is not accepted, but the object may be blocked locally for reads).

The choice affects the H-LEDGER-01 hypothesis: six mandatory scenarios from PRD section 12.4 must pass without silent resurrection of deleted objects.

## Decision

**Deferred.** The M0 spike validates the deletion ledger primitives (append-only ledger, reconciliation replay, readyz gating) without committing to Candidate A or B. The choice requires:

1. Latency measurement of the external confirmation path (Candidate B adds a synchronous external write to every deletion)
2. Failure mode analysis with actual PostgreSQL WAL behavior under crash scenarios
3. Availability requirements for the external ledger (Candidate B introduces a hard dependency)

Evidence from M0.09 tests informs the primitives but does not select the mechanism:

- `TestDeletionLedgerDurability` - validates append-only enforcement and sequence monotonicity
- `TestReconciliationSequence` - validates idempotent replay of tombstone, purge, grant_revoked, and key_destroyed events
- `TestHLedger01Scenario` - validates no silent resurrection after restore + ledger replay
- `TestCursorInvalidationOnRevocation` - validates cursor invalidation when grant policy version changes

## Consequences

- M1 must implement one candidate and run H-LEDGER-01 scenarios 1-2 (crash recovery, WAL preservation) with actual PostgreSQL to validate the choice
- The deletion API surface remains stable regardless of the choice - only the internal durability path changes
- If Candidate B is chosen, the external ledger becomes a hard dependency for the `/readyz` endpoint

## Evidence

- `experiments/m0/durability/failure_test.go` - 7 tests validating ledger primitives
- `experiments/m0/postgres/rls_test.go` - `TestDeletionLedgerAppendOnly`, `TestIdempotencyKeyConstraint`
- PRD section 12.4 - H-LEDGER-01 hypothesis and 6 mandatory scenarios
- PRD section 12.4 line 560 - Candidate A vs B description
