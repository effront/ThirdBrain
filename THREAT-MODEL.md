# Threat Model

This document summarizes the Third Brain Sec threat model per PRD v2.1.1
section 10. Detailed analysis is in progress and will be completed during
M1-M3 milestones.

## Architecture context

Third Brain Sec (TBS) is a self-hosted security intelligence engine that
provides knowledge retrieval, persistent memory and evidence management
via MCP. It does not execute scans, deliver payloads or perform network
operations against targets.

## Threat table

| Threat | Controls | Status |
|--------|----------|--------|
| Cross-workspace data leakage | Grants per operation, ACL, RLS, FK compostas, segregated cache | Detailed analysis in progress |
| Indirect prompt injection | Text treated as data, metadata separated, no execution/shell, permissions outside the LLM | Detailed analysis in progress |
| Persistent prompt injection via memory (memory poisoning) | author_kind derived by server, agent notes excluded from get_context by default, explicit review workflow | Detailed analysis in progress |
| Data resurrection via restore | deletion_ledger outside backup scope, mandatory reconciliation before /readyz | Detailed analysis in progress |
| Corpus poisoning | Source registry, trust tiers, review, version/hash, quarantine and rollback | Detailed analysis in progress |
| SSRF in ingestion worker | Approved destinations, restricted egress, URL/redirect validation | Detailed analysis in progress |
| Token theft / confused deputy | Audience-specific tokens, minimal scopes, TTL, rotation, revocation | Detailed analysis in progress |
| SQL / argument injection | Parameterized SQL, schema validation, no command executor | Detailed analysis in progress |
| DoS and resource exhaustion | Quotas, payload limits, pool limits, timeouts, backpressure | Detailed analysis in progress |
| Secrets/PII in evidence | Redaction, classification, authorization, encryption at rest with per-workspace keys | Detailed analysis in progress |
| Supply chain | Pinned dependencies/digests, SBOM, signing, dependency scanning | Detailed analysis in progress |
| Audit trail tampering | Append-only audit for app role, controlled export, hashes and external checkpoints | Detailed analysis in progress |

## Security principles

- Deny-by-default, least privilege
- No root, no Docker socket
- Read-only filesystem except necessary volumes
- cap_drop: ALL, no-new-privileges, reinforced seccomp profile
- API has no access to admin plane
- Individual admin identity, MFA at IdP when available
- No query/result content in logs, traces or metrics by default
- No metric dimension with raw target/user data
- Secrets outside Git and public configuration files

## References

- PRD v2.1.1 section 10 (Security and threat model)
- PRD v2.1.1 section 10.1 (Retention and privacy)
- PRD v2.1.1 section 12.4 (Reconciliation and deletion ledger)
- SECURITY.md (Vulnerability reporting)
