// Package ingestion implements the durable job queue for content
// ingestion: lease-based scheduling with FOR UPDATE SKIP LOCKED,
// retry with backoff, idempotent publication, tombstone fencing and
// dead-letter handling.
package ingestion
