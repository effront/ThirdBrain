# ADR-008: Read-only by Default

**Status:** Accepted
**Date:** 2026-12-16

## Context

TBS exposes its knowledge base to MCP clients (LLM agents, IDE integrations, ARTEX). MCP clients can relay user prompts that may contain prompt injection payloads. If TBS offered write tools over MCP, an injected prompt could create, modify, or delete security-relevant data - findings, notes, observations - without human review.

PRD section 9.2 defines the MCP tool surface. Errata E02 reinforces that agent-authored notes require human review (`review_required: true`) and that `author` and `author_kind` are server-derived, never from the payload.

## Decision

TBS MCP tools are read-only in the MVP. The M2 tool surface is:

- `thirdbrain_search` - retrieve chunks via hybrid search
- `thirdbrain_get_document` - retrieve a document revision by ID
- `thirdbrain_get_advisory` - look up an advisory by CVE/GHSA alias

No MCP tool creates, updates, or deletes any object. Administrative write operations (finding creation, note review, source registration, tombstoning) are restricted to the CLI (`thirdbrainctl`) which runs under a human operator's authenticated session.

This boundary is enforced structurally: `internal/transport/mcp/tools.go` only registers read handlers; there is no write handler to misconfigure.

## Consequences

- Prompt injection through MCP cannot mutate TBS state - the attack surface is limited to information disclosure within the caller's authorized scope (further bounded by RLS)
- Agent workflows that need to persist observations must use the CLI or a future gated API with explicit human approval
- M3+ tools (`thirdbrain_save_note`, `thirdbrain_import_observation`) will require the review and trust-tier mechanisms from PRD section 6.1 before being exposed over MCP

## Evidence

- `internal/transport/mcp/tools.go` - ToolDefinitions() registers only read tools
- PRD section 9.2 - tool surface definition
- PRD Errata E02 - agent notes restricted by default
