# ADR-002: ARTEX Integration and Compatibility

**Status:** Accepted
**Date:** 2026-12-14

## Context

ARTEX is the Effront agent orchestration gateway. For TBS to function in the ecosystem, it must be reachable from ARTEX middleware as an MCP backend. The M0.02 spike validated real protocol compatibility between TBS (using Go SDK v1.9.1) and artex-middleware (hand-rolled MCP client, no SDK, protocol version 2025-06-18).

Key compatibility concerns:
- Protocol version negotiation (artex uses 2025-06-18, SDK supports 5 versions)
- Transport format (artex does not parse SSE, expects plain JSON)
- Accept header requirements (SDK has strict expectations)
- Session lifecycle (Mcp-Session-Id header format and handling)
- Authentication (artex sends Bearer tokens; M0 has no auth)

## Decision

TBS integrates with ARTEX middleware via Streamable HTTP at `/mcp` with JSONResponse mode enabled. The server auto-negotiates protocol version to match the client's request.

**Compatible (confirmed by tests):**
- Protocol version negotiation - all 5 versions pass, including ARTEX's 2025-06-18
- Streamable HTTP POST `/mcp` with JSONResponse: true
- Session lifecycle - create, use, DELETE
- MCP methods - initialize, notifications/initialized, tools/list, tools/call
- Go version and toolchain alignment (both go1.26.11)
- Logging (both log/slog JSON) and HTTP routing (both http.NewServeMux)
- Core CI tooling (setup-go SHA match, go vet, govulncheck, Semgrep, TruffleHog)

**GAP-01 (blocking):** The Go MCP SDK v1.9.1 requires `Accept: application/json, text/event-stream` in every POST request, even when JSONResponse is enabled. The artex-middleware currently sends only `Accept: application/json`. The SDK rejects this with 400 Bad Request.

**Resolution:** artex-middleware adds `text/event-stream` to its Accept header. This is a 1-line fix on the artex side and is the correct MCP spec behavior (clients should accept both content types). Alternative workarounds (SDK handler wrapping, future SDK relaxation) are tracked but not recommended.

**GAP-02 (non-blocking):** artex-middleware sends a Bearer token in the Authorization header. TBS M0 does not validate it. This is acceptable for the spike; authentication is a production concern (PRD section 9.1 defines the auth model).

**Non-blocking difference:** artex-middleware runs staticcheck in CI; TBS does not. Add staticcheck to TBS CI for ecosystem alignment.

## Consequences

- **Positive:** TBS and ARTEX are protocol-compatible across all tested versions. No custom JSON-RPC implementation needed on either side.
- **Positive:** JSONResponse mode solves the SSE parsing gap cleanly - artex gets plain JSON responses without SSE framing.
- **Positive:** Session format is agnostic (SDK uses CROCKFORD Base32, artex expects UUID - both work because session IDs are treated as opaque strings).
- **Action required:** GAP-01 must be resolved before M0 exit. The artex-middleware team needs to add `text/event-stream` to its Accept header.
- **Deferred:** Authentication (GAP-02) is not an M0 deliverable. The PRD section 9.1 defines OAuth/OIDC with audience-specific tokens for production.

## Evidence

- `experiments/m0/artex/COMPATIBILITY-MATRIX.md` - full compatibility matrix covering protocol, transport, session, auth, methods, code style, and CI alignment
- `experiments/m0/artex/compat_test.go` - 9 tests:
  - TestArtexProtocol20250618 - negotiation with ARTEX's version
  - TestArtexProtocol20250326 - backwards compatibility
  - TestArtexProtocol20241105 - legacy protocol support
  - TestArtexJSONResponseNoSSE - JSON-only responses (no SSE)
  - TestArtexSessionLifecycle - full init/use/delete cycle
  - TestArtexToolCall - tool invocation via MCP
  - TestArtexNoSessionReject - invalid session returns 404
  - TestArtexAcceptHeaderGap - documents the Accept header gap
  - TestSupportedProtocolVersions - SDK version inventory
