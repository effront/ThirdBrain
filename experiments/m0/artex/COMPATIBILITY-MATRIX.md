# M0.02 - ARTEX Compatibility Matrix

**Date:** 2026-12-14
**TBS SDK:** go-sdk v1.9.1
**artex-middleware:** local (hand-rolled MCP, no SDK)

## Protocol Version Negotiation

| Client Version | SDK Supports | Negotiated | Status |
|---|---|---|---|
| 2026-07-28 | yes | 2025-11-25 (capped by legacy initialize) | PASS |
| 2025-11-25 | yes | 2025-11-25 | PASS |
| 2025-06-18 | yes (artex-middleware uses this) | 2025-06-18 | PASS |
| 2025-03-26 | yes | 2025-03-26 | PASS |
| 2024-11-05 | yes | 2024-11-05 | PASS |

SDK supported versions (newest first): `2026-07-28, 2025-11-25, 2025-06-18, 2025-03-26, 2024-11-05`

The server automatically negotiates to the client's requested version if supported. No version mismatch.

## Transport Compatibility

| Feature | TBS (go-sdk) | artex-middleware | Compatible | Notes |
|---|---|---|---|---|
| Streamable HTTP POST /mcp | yes | yes | PASS | Both use POST /mcp |
| SSE responses | yes (default) | no | GAP | artex does not parse SSE |
| JSON responses | yes (JSONResponse: true) | yes (expects JSON) | PASS | TBS must enable JSONResponse |
| stdio transport | yes | no | N/A | artex is HTTP-only |
| DELETE /mcp (session close) | yes | yes | PASS | Both support session termination |
| GET /mcp (standalone SSE) | yes | no | N/A | Not required for client operation |

## Accept Header Requirement

| Accept Header | SDK Response | artex-middleware Sends | Status |
|---|---|---|---|
| application/json, text/event-stream | 200 OK | no (sends only application/json) | **GAP** |
| application/json | 400 Bad Request | yes | **GAP** |

**GAP-01:** The Go MCP SDK v1.9.1 requires `Accept: application/json, text/event-stream` in every POST request, even when `JSONResponse: true` is set on the server. The artex-middleware currently sends only `Accept: application/json`.

**Resolution options:**
1. artex-middleware adds `text/event-stream` to its Accept header (1-line fix in artex-middleware)
2. TBS wraps the SDK handler to inject the missing Accept value (middleware workaround)
3. Future SDK version relaxes the requirement when JSONResponse is enabled

**Recommended:** option 1 (artex-middleware fix) as the correct MCP spec behavior. The spec requires clients to accept both content types.

## Session Management

| Feature | TBS (go-sdk) | artex-middleware | Compatible |
|---|---|---|---|
| Mcp-Session-Id header | yes (server-generated) | yes (reads from response) | PASS |
| Session format | CROCKFORD Base32 (26 chars) | UUID v4 (expected) | PASS (format-agnostic) |
| Invalid session rejection | 404 | expects non-200 | PASS |
| Session stored | in-memory (sync.Map) | in-memory (sync.Map) | PASS |

## Authentication

| Feature | TBS (M0) | artex-middleware | Compatible | Notes |
|---|---|---|---|---|
| Bearer token on initialize | not implemented | yes (required) | **GAP** | M0 has no auth |
| Auth validation | none | Authorization header check | **GAP** | Planned for later milestone |

**GAP-02:** artex-middleware sends a Bearer token in the Authorization header on initialize. TBS M0 does not validate it. This is acceptable for the M0 spike (auth validation is not an M0 deliverable). The PRD section 9.1 defines the auth model for production.

## MCP Methods

| Method | TBS (go-sdk) | artex-middleware (client) | Compatible |
|---|---|---|---|
| initialize | yes | yes (sends) | PASS |
| notifications/initialized | yes | yes (sends) | PASS |
| tools/list | yes | yes (calls) | PASS |
| tools/call | yes | yes (calls) | PASS |
| ping | yes (SDK built-in) | not used | PASS |
| resources/* | not implemented | not used | N/A |
| prompts/* | not implemented | not used | N/A |

## Code Style Alignment

| Aspect | TBS | artex-middleware | Aligned |
|---|---|---|---|
| Go version | 1.25+ (toolchain 1.26.11) | go 1.26.11 | PASS |
| Logging | log/slog JSON | log/slog JSON | PASS |
| HTTP routing | http.NewServeMux (Go 1.22+ patterns) | http.NewServeMux (Go 1.22+ patterns) | PASS |
| Config | flag package | env vars (os.Getenv) | DIFF (acceptable) |
| Graceful shutdown | signal.NotifyContext, 5s timeout | signal.Notify, 30s timeout | PASS (pattern matches) |
| JSON handling | encoding/json | encoding/json | PASS |
| Build info | constants | ldflags injection | DIFF (acceptable) |

## CI Alignment

| Feature | TBS | artex-middleware | Notes |
|---|---|---|---|
| Checkout | SHA-256 manual | actions/checkout@v4 | DIFF (TBS is SHA-256 repo) |
| setup-go SHA | 40f1582b... (v5.6.0) | 40f1582b... (v5.6.0) | MATCH |
| go vet | yes | yes | MATCH |
| staticcheck | no | yes | GAP (add to TBS CI) |
| govulncheck | yes (security-scan.yml) | yes (ci.yml) | MATCH |
| Semgrep | yes (container) | yes | MATCH |
| TruffleHog | yes (curl install v3.100.1) | yes (GitHub Action) | DIFF (same tool, diff install) |

## Summary

### Blocking Gaps (must resolve for M0 exit)

1. **GAP-01 - Accept header:** artex-middleware must send `Accept: application/json, text/event-stream` or TBS must work around the SDK requirement. 1-line fix on artex side.

### Non-blocking Gaps (track for later milestones)

2. **GAP-02 - Auth:** TBS M0 has no auth. artex-middleware sends Bearer tokens. Acceptable for spike; auth is a production concern (PRD section 9.1).
3. **staticcheck:** artex-middleware runs staticcheck in CI; TBS does not. Add to TBS CI for ecosystem alignment.

### Confirmed Compatible

- Protocol version negotiation (all 5 versions)
- Streamable HTTP transport with JSONResponse mode
- Session lifecycle (create, use, destroy)
- MCP methods (initialize, tools/list, tools/call)
- Go version and toolchain
- Logging and HTTP patterns
- Core CI tooling

### Test Evidence

9 tests in `experiments/m0/artex/compat_test.go`:
- TestArtexProtocol20250618 - negotiation with artex's version
- TestArtexProtocol20250326 - backwards compatibility
- TestArtexProtocol20241105 - legacy protocol support
- TestArtexJSONResponseNoSSE - JSON-only responses (no SSE)
- TestArtexSessionLifecycle - full init/use/delete cycle
- TestArtexToolCall - tool invocation via MCP
- TestArtexNoSessionReject - invalid session returns 404
- TestArtexAcceptHeaderGap - documents the Accept header gap
- TestSupportedProtocolVersions - SDK version inventory
