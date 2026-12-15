# ADR-001: MCP SDK Choice - Go SDK v1.9.1

**Status:** Accepted
**Date:** 2026-12-14

## Context

Third Brain Sec requires a Model Context Protocol (MCP) server to expose knowledge retrieval, advisory lookup, context access, and observation import tools to clients. The choice of SDK and transport determines interoperability with ARTEX middleware and other MCP clients in the Effront ecosystem. The PRD (section 5, ADR-001) recommends Go aligned with the existing middleware, and section 9.1 specifies Streamable HTTP as the primary transport with stdio as an optional local transport.

The Go MCP SDK at github.com/modelcontextprotocol/go-sdk was evaluated in the M0.01 spike with the following requirements:

- Protocol version negotiation across multiple client versions
- Streamable HTTP transport with JSONResponse mode (required for ARTEX compatibility)
- stdio transport for local clients
- Tool registration with typed input/output schemas
- Session lifecycle management (create, use, destroy)
- Health endpoints (/livez, /readyz) alongside the MCP handler

## Decision

Adopt the Go MCP SDK v1.9.1 as the MCP implementation layer. The server uses `mcp.NewStreamableHTTPHandler` for HTTP transport and `mcp.StdioTransport` for local stdio mode. JSONResponse mode is required because the ARTEX middleware does not parse SSE (see ADR-002). The SDK supports 5 protocol versions and auto-negotiates to the client's requested version.

**Transport configuration:**
- HTTP: Streamable HTTP at `/mcp` endpoint, bound to private interface
- stdio: for local clients, with logs on stderr and framing delegated to the SDK
- JSONResponse: enabled server-side so responses are plain JSON, not SSE

**Tool registrations (8 tools):**
- `thirdbrain_search` - hybrid retrieval with citations
- `thirdbrain_get_document` - document retrieval by ID
- `thirdbrain_get_advisory` - advisory lookup by CVE/GHSA/OSV
- `thirdbrain_get_context` - workspace context retrieval
- `thirdbrain_list_observations` - observation listing
- `thirdbrain_get_evidence_metadata` - evidence metadata
- `thirdbrain_save_note` - note creation (read-only in M0)
- `thirdbrain_import_observation` - observation import (read-only in M0)

**Protocol versions supported (newest first):**
- 2026-07-28
- 2025-11-25
- 2025-06-18 (artex-middleware uses this)
- 2025-03-26
- 2024-11-05

## Consequences

- **Positive:** Single binary distribution, shared Go toolchain (go1.26.11) with artex-middleware, structured logging via log/slog JSON, standard HTTP routing via http.NewServeMux.
- **Positive:** Protocol negotiation works out of the box - no manual JSON-RPC handling needed.
- **Positive:** All 8 PRD-specified tools registered with typed schemas, using SHA-256 for content digests.
- **Negative:** Python/FastMCP remains a viable alternative for rapid prototyping but would split the ecosystem's language. This decision can be revisited if Go proves insufficient, but no evidence from M0 suggests that.
- **Constraint:** The SDK requires `Accept: application/json, text/event-stream` header even with JSONResponse mode enabled. This requires the ARTEX middleware to add `text/event-stream` to its Accept header (GAP-01, see ADR-002).
- **Risk:** SDK version must be pinned. Future SDK breaking changes require migration planning.

## Evidence

- `experiments/m0/mcp/main.go` - server startup with both transport modes, health endpoints
- `experiments/m0/mcp/server.go` - tool registrations and typed input/output schemas for all 8 tools
- `experiments/m0/mcp/server_test.go` - 9 tests: server creation, search, advisory lookup, context retrieval, write tool errors, SHA-256 digest validation, request ID generation
- `experiments/m0/artex/compat_test.go` - 9 tests including protocol negotiation across all 5 versions
- `experiments/m0/artex/COMPATIBILITY-MATRIX.md` - full compatibility analysis with ARTEX middleware
