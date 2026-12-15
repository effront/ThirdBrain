```
████████╗██╗  ██╗██╗██████╗ ██████╗     ██████╗ ██████╗  █████╗ ██╗███╗   ██╗
╚══██╔══╝██║  ██║██║██╔══██╗██╔══██╗    ██╔══██╗██╔══██╗██╔══██╗██║████╗  ██║
   ██║   ███████║██║██████╔╝██║  ██║    ██████╔╝██████╔╝███████║██║██╔██╗ ██║
   ██║   ██╔══██║██║██╔══██╗██║  ██║    ██╔══██╗██╔══██╗██╔══██║██║██║╚██╗██║
   ██║   ██║  ██║██║██║  ██║██████╔╝    ██████╔╝██║  ██║██║  ██║██║██║ ╚████║
   ╚═╝   ╚═╝  ╚═╝╚═╝╚═╝  ╚═╝╚═════╝     ╚═════╝ ╚═╝  ╚═╝╚═╝  ╚═╝╚═╝╚═╝  ╚═══╝
              Security Intelligence Engine via MCP - effront
```

**powered by [@effront](https://github.com/effront)**

<div align="center">

[![Go Version](https://img.shields.io/badge/go-1.25+-00ADD8?logo=go)](https://go.dev/)
[![MCP SDK](https://img.shields.io/badge/MCP%20SDK-v1.9.1-6C47FF)](https://github.com/modelcontextprotocol/go-sdk)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17%20+%20pgvector-blue.svg?logo=postgresql)](https://www.postgresql.org/)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](https://www.gnu.org/licenses/agpl-3.0)

[![CI](https://github.com/effront/ThirdBrain/actions/workflows/ci.yml/badge.svg)](https://github.com/effront/ThirdBrain/actions/workflows/ci.yml)
[![Security Scan](https://github.com/effront/ThirdBrain/actions/workflows/security-scan.yml/badge.svg)](https://github.com/effront/ThirdBrain/actions/workflows/security-scan.yml)

</div>

---

```
+===========================================================================+
|  THIRD BRAIN SEC -- Security Intelligence Engine                          |
+===========================================================================+
|  Self-hosted knowledge retrieval, persistent memory, verifiable evidence, |
|  and shared security context for the Effront ecosystem. Serves context    |
|  to AI assistants (AnarCry, ZatchBuster, OhmZ) via MCP without executing  |
|  scans, running commands on targets, or acting as an autonomous agent.    |
|  Go + PostgreSQL 17 + pgvector + FTS + local ONNX embeddings.             |
+===========================================================================+
```

```
+--------------------------------------------------------------------------+
|  Protocol: MCP (Model Context Protocol) Streamable HTTP + stdio          |
|  Search: Hybrid vector + full-text with RRF fusion                       |
|  Embeddings: Local ONNX Runtime (multilingual PT-BR/EN, 384d)            |
|  Corpus: Public (advisories, CVEs, CWEs) + Private (notes, evidence)     |
|  Integrity: SHA-256 content digests on every document revision           |
|  Isolation: Row-Level Security per workspace, no cross-tenant leaks      |
|  Transport: Streamable HTTP (/mcp) with session management + stdio       |
|  Status: M0 - Architecture Validation Spike                              |
+--------------------------------------------------------------------------+
```

---

<details>
<summary><kbd>MCP Tools (click to expand)</kbd></summary>

```
+---------------------------------------------------------------------------+
|  READ TOOLS                                                               |
|  [x] thirdbrain_search    -- Hybrid vector + FTS search with RRF fusion   |
|  [x] get_document         -- Retrieve full document by ID with digest     |
|  [x] get_advisory         -- Fetch advisory by CVE/GHSA/vendor ID         |
|  [x] get_context          -- Build context window for a security topic    |
|  [x] list_observations    -- List observations with status filters        |
|  [x] get_evidence_metadata-- Retrieve evidence metadata and chain info    |
|                                                                           |
|  WRITE TOOLS                                                              |
|  [x] save_note            -- Persist analyst notes with provenance        |
|  [x] import_observation   -- Import structured security observations      |
+---------------------------------------------------------------------------+
```

</details>

<details>
<summary><kbd>Corpus Architecture (click to expand)</kbd></summary>

```
+---------------------------------------------------------------------------+
|  PUBLIC CORPUS (shared across workspaces)                                 |
|  - CVE/NVD advisories with CVSS vectors                                   |
|  - GHSA advisories (GitHub Security Advisories)                           |
|  - CWE weakness catalog with taxonomy                                     |
|  - OWASP guidelines and checklists                                        |
|  - Vendor security bulletins                                              |
|  - Security research papers and write-ups                                 |
|                                                                           |
|  PRIVATE CORPUS (per-workspace, RLS-isolated)                             |
|  - Analyst notes and observations                                         |
|  - Pentest findings with evidence chains                                  |
|  - Internal vulnerability assessments                                     |
|  - Remediation tracking and status                                        |
|  - Custom knowledge base entries                                          |
+---------------------------------------------------------------------------+
```

</details>

---

## Table of Contents

```
+------------------------------------------------------+
|  01 - Quick Start                                    |
|  02 - Technology Stack                               |
|  03 - Architecture                                   |
|  04 - MCP Integration                                |
|  05 - Database Schema                                |
|  06 - Development                                    |
|  07 - Roadmap                                        |
|  08 - Ethical Use                                    |
+------------------------------------------------------+
```

---

## 01 - Quick Start

### Prerequisites

```
+---------------------------------------------------------------------------+
|  Go          |  1.25+ (toolchain 1.26.x)                                  |
|  PostgreSQL  |  17 with pgvector 0.8.0                                    |
|  Docker      |  24+ (for compose-based dev setup)                         |
+---------------------------------------------------------------------------+
```

### Run (M0 Spike)

```bash
# Start PostgreSQL + pgvector
make compose-up

# Build and run MCP server (Streamable HTTP on :8080)
make m0-mcp-http

# Or run with stdio transport
make m0-mcp-stdio
```

### Verify

```bash
# Health check
curl http://localhost:8080/livez

# MCP initialize (Streamable HTTP)
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"test","version":"0.1.0"},"capabilities":{}}}'

# List registered tools
curl -X POST http://localhost:8080/mcp \
  -H "Content-Type: application/json" \
  -H "Mcp-Session-Id: <session-id-from-initialize>" \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
```

### Build from source

```bash
git clone https://github.com/effront/ThirdBrain.git
cd ThirdBrain
make m0-mcp
# Binary at ./bin/thirdbrain-m0
```

---

## 02 - Technology Stack

```
+======================+====================================================+
|  LAYER               |  TECHNOLOGY                                        |
+======================+====================================================+
|  Language            |  Go 1.25+ (toolchain 1.26.x)                       |
|  Protocol            |  MCP (Model Context Protocol) via go-sdk v1.9.1    |
|  Transport           |  Streamable HTTP (SSE) + stdio (JSON-RPC)          |
|  Database            |  PostgreSQL 17                                     |
|  Vector Search       |  pgvector 0.8.0 (HNSW index, 384d embeddings)      |
|  Full-Text Search    |  PostgreSQL tsvector + GIN (unaccent for PT-BR)    |
|  Embeddings          |  Local ONNX Runtime (multilingual-e5-small)        |
|  Fusion              |  Reciprocal Rank Fusion (RRF) hybrid retrieval     |
|  Content Integrity   |  SHA-256 digests on all document revisions         |
|  Access Control      |  PostgreSQL Row-Level Security (per-workspace)     |
|  Container           |  Docker Compose (PostgreSQL 17 + pgvector 0.8.0)   |
|  Build               |  GNU Make + go build                               |
+======================+====================================================+
```

---

## 03 - Architecture

```
+------------------------------------------------------------------+
|                     MCP Client (AI Assistant)                    |
|  (AnarCry, ZatchBuster, OhmZ, Claude, IDE extensions)            |
+------------------------------------------------------------------+
         |                                       |
         v                                       v
+------------------+                   +------------------+
| Streamable HTTP  |                   | stdio Transport  |
| (SSE, /mcp)      |                   | (JSON-RPC lines) |
| + Session Mgmt   |                   |                  |
+------------------+                   +------------------+
         |                                       |
         +-------------------+-------------------+
                             |
                             v
+------------------------------------------------------------------+
|                      MCP Tool Router                             |
|  (8 tools: search, document, advisory, context, observations,    |
|   evidence, save_note, import_observation)                       |
+------------------------------------------------------------------+
         |                    |                    |
         v                    v                    v
+----------------+  +------------------+  +------------------+
| Search Engine  |  | Document Store   |  | Evidence Chain   |
| - Vector (pgv) |  | - Revisions      |  | - SHA-256 digest |
| - FTS (GIN)    |  | - SHA-256 digest |  | - Provenance     |
| - RRF fusion   |  | - Corpus split   |  | - Metadata       |
+----------------+  +------------------+  +------------------+
         |                    |                    |
         v                    v                    v
+------------------------------------------------------------------+
|                    PostgreSQL 17 + pgvector                      |
|  RLS per workspace | public + private corpus | unaccent FTS      |
+------------------------------------------------------------------+
```

### MCP Response Envelope

All tool responses follow the PRD section 9.3 envelope format:

```
+---------------------------------------------------------------------------+
|  FIELD             |  TYPE       |  DESCRIPTION                           |
+---------------------------------------------------------------------------+
|  request_id        |  string     |  UUIDv7 for tracing                    |
|  content_digest    |  string     |  SHA-256 of response payload           |
|  corpus            |  string     |  "public" or "private"                 |
|  data              |  object     |  Tool-specific response data           |
+---------------------------------------------------------------------------+
```

### Project Structure

```
ThirdBrain/
  experiments/m0/              M0 Architecture Validation Spike
    mcp/
      main.go                  Entry point: transport selection, graceful shutdown
      server.go                MCP server: 8 tools, input/output types, fixtures
      server_test.go           9 tests (tools, SHA-256 digest, request ID)
    postgres/
      001_baseline.sql         Experimental schema (RLS, dual corpus, pgvector)
  deploy/compose/
    docker-compose.yml         PostgreSQL 17 + pgvector 0.8.0
  docs/
    Third-Brain-Sec-PRD-v2.1.1.md   Product Requirements Document (frozen)
  evals/                       Benchmark corpus, queries, relevance judgments
  reports/m0/                  Spike results and environment data
  .github/workflows/
    ci.yml                     fmt, vet, test (pgvector service), build, summary
    security-scan.yml          govulncheck, semgrep, TruffleHog, summary
  Makefile                     Build targets (m0-mcp, lint, test, compose)
  go.mod                       Module: github.com/effront/ThirdBrain
```

---

## 04 - MCP Integration

Third Brain Sec is a pure MCP server. It serves context to AI assistants across the Effront ecosystem:

```
+---------------------------------------------------------------------------+
|  CONSUMER           |  INTEGRATION                                        |
+---------------------------------------------------------------------------+
|  AnarCry            |  Vulnerability context, advisory lookup, KB queries |
|  ZatchBuster        |  Target intelligence, service fingerprint context   |
|  OhmZ               |  Network context, port/service correlation          |
|  Claude / IDE       |  Security research, evidence review, note-taking    |
+---------------------------------------------------------------------------+
```

```
+---------------------------------------------------------------------------+
|  WHAT TBS DOES                     |  WHAT TBS DOES NOT DO                |
+---------------------------------------------------------------------------+
|  Retrieve security knowledge       |  Execute scans                       |
|  Persist analyst notes             |  Run commands on targets             |
|  Provide verifiable evidence       |  Act as an autonomous agent          |
|  Share context across tools        |  Make security decisions             |
|  Track observations and findings   |  Access networks or endpoints        |
|  Maintain content integrity        |  Modify external systems             |
+---------------------------------------------------------------------------+
```

### Transport Examples

**Streamable HTTP:**

```bash
# Server listens on :8080/mcp with SSE responses and session management
./bin/thirdbrain-m0 -transport http -bind :8080
```

**stdio (for IDE/editor integration):**

```bash
# Newline-delimited JSON-RPC over stdin/stdout
./bin/thirdbrain-m0 -transport stdio
```

---

## 05 - Database Schema

The M0 spike includes a baseline schema with Row-Level Security and dual corpus separation.

<details>
<summary><kbd>Schema Overview (click to expand)</kbd></summary>

```
+---------------------------------------------------------------------------+
|  MULTI-TENANCY                                                            |
|  workspaces          -- Tenant isolation boundary                         |
|  principals          -- Users and service accounts                        |
|  grants              -- RBAC: reader, writer, admin per workspace         |
|  RLS policies        -- current_setting('thirdbrain.workspace_id')        |
|  thirdbrain_app role -- Non-superuser, no BYPASSRLS                       |
|                                                                           |
|  KNOWLEDGE STORE                                                          |
|  sources             -- Ingestion origins (NVD, GHSA, manual)             |
|  documents           -- Canonical document records                        |
|  document_revisions  -- Immutable revisions with SHA-256 digests          |
|  public_chunks       -- Public corpus FTS chunks (tsvector + GIN)         |
|  public_embeddings   -- Public corpus vectors (pgvector HNSW)             |
|  private_chunks      -- Private corpus FTS chunks (RLS-isolated)          |
|  private_embeddings  -- Private corpus vectors (RLS-isolated)             |
|  chunk_identifiers   -- Cross-reference chunk to external IDs             |
|  advisories          -- CVE/GHSA records with CVSS and affected ranges    |
|                                                                           |
|  ANALYST WORKSPACE                                                        |
|  notes               -- Analyst notes with provenance                     |
|  observations        -- Structured security observations                  |
|  observation_revisions-- Immutable observation history                    |
|  evidence            -- Evidence chain with content digests               |
|                                                                           |
|  OPERATIONS                                                               |
|  ingestion_jobs      -- Async ingestion pipeline state machine            |
|  idempotency_keys    -- At-most-once write guarantee                      |
|  deletion_ledger     -- Soft-delete audit trail                           |
|  audit_events        -- Full audit log (JSONB payload)                    |
+---------------------------------------------------------------------------+
```

</details>

---

## 06 - Development

### Build

```bash
make m0-mcp                # Build M0 spike binary
make m0-mcp-http           # Build and run (HTTP transport)
make m0-mcp-stdio          # Build and run (stdio transport)
```

### Test

```bash
make test                  # All tests with race detector
make vet                   # Static analysis
make lint                  # go vet on all packages
```

### Infrastructure

```bash
make compose-up            # Start PostgreSQL 17 + pgvector
make compose-down          # Stop infrastructure
make clean                 # Remove build artifacts
```

### CI/CD

```
+---------------------------------------------------------------------------+
|  GitHub Actions                                                           |
+---------------------------------------------------------------------------+
|  ci.yml            fmt, vet, test (pgvector service), build, summary      |
|  security-scan     govulncheck, semgrep, TruffleHog v3.100.1, summary     |
+---------------------------------------------------------------------------+
```

All CI jobs use the SHA-256 manual checkout pattern (no `actions/checkout`) and pin external actions by full commit SHA.

---

## 07 - Roadmap

```
+=======+==========================================+==========+
| PHASE |  SCOPE                                   |  STATUS  |
+=======+==========================================+==========+
|  M0   |  Architecture Validation Spike           |  ACTIVE  |
|       |  - MCP server with 8 tools (fixtures)    |          |
|       |  - Streamable HTTP + stdio transport     |          |
|       |  - Baseline PostgreSQL schema (RLS)      |          |
|       |  - CI + security scan workflows          |          |
|       |  - SHA-256 content digest validation     |          |
+-------+------------------------------------------+----------+
|  M1   |  Retrieval Engine                        |  PLAN    |
|       |  - pgvector HNSW indexing                |          |
|       |  - ONNX embedding pipeline               |          |
|       |  - Hybrid search (vector + FTS + RRF)    |          |
|       |  - Public corpus ingestion (NVD, GHSA)   |          |
+-------+------------------------------------------+----------+
|  M2   |  Analyst Workspace                       |  PLAN    |
|       |  - Note persistence with provenance      |          |
|       |  - Observation lifecycle (draft/active)  |          |
|       |  - Evidence chain with SHA-256 digests   |          |
|       |  - Private corpus write path             |          |
+-------+------------------------------------------+----------+
|  M3   |  Ecosystem Integration                   |  PLAN    |
|       |  - AnarCry MCP client wiring             |          |
|       |  - Cross-tool context sharing            |          |
|       |  - Workspace management API              |          |
|       |  - Production deployment (Compose)       |          |
+=======+==========================================+==========+
```

---

## 08 - Ethical Use

```
+---------------------------------------------------------------------------+
|  Third Brain Sec is a knowledge retrieval system for authorized           |
|  security practitioners. It does not perform active scanning or           |
|  interact with target systems.                                            |
|                                                                           |
|  - Store only findings from authorized security assessments               |
|  - Respect data classification and need-to-know boundaries                |
|  - Private corpus data stays within the workspace boundary                |
|  - Evidence chains provide accountability and auditability                |
|  - Never use TBS to store or distribute stolen credentials                |
+---------------------------------------------------------------------------+
```

---

## License

AGPL-3.0 License - see [LICENSE](LICENSE) for details.

---

<div align="center">

Built by [@effront](https://github.com/effront)

</div>
