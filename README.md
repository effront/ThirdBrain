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

[![Go Version](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go)](https://go.dev/)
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
|  Go + PostgreSQL 17 + pgvector + FTS + local embeddings.                  |
+===========================================================================+
```

```
+--------------------------------------------------------------------------+
|  Protocol: MCP (Model Context Protocol) Streamable HTTP + stdio          |
|  Search: Hybrid vector + full-text with RRF fusion                       |
|  Embeddings: Local sidecar (multilingual-e5-small, 384d)                 |
|  Corpus: Public (advisories, CVEs) + Private (notes, evidence per ws)    |
|  Integrity: SHA-256 content digests on every document revision           |
|  Isolation: Row-Level Security per workspace, no cross-tenant leaks      |
|  Transport: Streamable HTTP (/mcp) with session management + stdio       |
|  Status: M2 - Knowledge Core                                             |
+--------------------------------------------------------------------------+
```

---

<details>
<summary><kbd>MCP Tools - M2 (click to expand)</kbd></summary>

```
+---------------------------------------------------------------------------+
|  READ TOOLS (M2)                                                          |
|  [x] thirdbrain_search      -- Hybrid vector + FTS search with RRF        |
|  [x] thirdbrain_get_document -- Retrieve full document by ID with digest  |
|  [x] thirdbrain_get_advisory -- Fetch advisory by CVE/GHSA/alias          |
|                                                                           |
|  PLANNED (M3+)                                                            |
|  [ ] thirdbrain_get_context       -- Context window for a security topic  |
|  [ ] thirdbrain_list_observations -- Observations with status filters     |
|  [ ] thirdbrain_get_evidence_metadata -- Evidence metadata and chain      |
|  [ ] thirdbrain_save_note         -- Persist analyst notes (CLI-first)    |
|  [ ] thirdbrain_import_observation -- Import security observations        |
|  [ ] thirdbrain_match_inventory   -- Match assets against advisories      |
+---------------------------------------------------------------------------+
```

</details>

<details>
<summary><kbd>Corpus Architecture (click to expand)</kbd></summary>

```
+---------------------------------------------------------------------------+
|  PUBLIC CORPUS (shared across workspaces, HNSW index)                     |
|  - CVE List advisories (cvelistV5 format, incremental sync)               |
|  - GHSA advisories (GitHub Security Advisories) [M3]                      |
|  - CWE weakness catalog [M3]                                              |
|  - Curated security documentation                                         |
|                                                                           |
|  PRIVATE CORPUS (per-workspace, RLS-isolated, exact scan only)            |
|  - Analyst notes and observations [M3]                                    |
|  - Pentest findings with evidence chains [M3]                             |
|  - Internal vulnerability assessments [M3]                                |
|  - Custom knowledge base entries [M3]                                     |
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
|  04 - Project Structure                              |
|  05 - MCP Integration                                |
|  06 - Database Schema                                |
|  07 - Development                                    |
|  08 - Roadmap                                        |
|  09 - Ethical Use                                    |
+------------------------------------------------------+
```

---

## 01 - Quick Start

### Prerequisites

```
+---------------------------------------------------------------------------+
|  Go          |  1.26+ (toolchain 1.26.11)                                 |
|  PostgreSQL  |  17 with pgvector 0.8.0                                    |
|  Docker      |  24+ (for compose-based dev setup)                         |
+---------------------------------------------------------------------------+
```

### Run

```bash
# Start PostgreSQL + pgvector + embedding sidecar
docker compose -f deploy/compose/docker-compose.yml up -d

# Build server and worker
go build -o bin/thirdbrain ./cmd/thirdbrain
go build -o bin/thirdbrain-worker ./cmd/thirdbrain-worker

# Run MCP server
./bin/thirdbrain -transport http -bind :8181

# Run ingestion worker (separate process)
./bin/thirdbrain-worker
```

### CLI

```bash
# Build CLI
go build -o bin/thirdbrainctl ./cmd/thirdbrainctl

# Source management
./bin/thirdbrainctl source register -source-type cvelist -origin-uri https://github.com/CVEProject/cvelistV5 -trust-tier authoritative
./bin/thirdbrainctl source list
./bin/thirdbrainctl source disable -id <source-id>

# Advisory store: seed offline from a local cvelistV5 clone (no GitHub API)
# Get the clone first (upstream: https://github.com/CVEProject/cvelistV5):
#   git clone --depth 1 https://github.com/CVEProject/cvelistV5 /path/to/cvelistV5
./bin/thirdbrainctl advisory import -dir /path/to/cvelistV5 -concurrency 8
./bin/thirdbrainctl advisory import -dir /path/to/cvelistV5 -dry-run -max 5000

# Workspace management
./bin/thirdbrainctl workspace create -slug my-team -classification confidential
./bin/thirdbrainctl workspace list
```

### Verify

```bash
# Health check
curl http://localhost:8181/livez
curl http://localhost:8181/readyz

# MCP initialize
curl -X POST http://localhost:8181/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"test","version":"0.1.0"},"capabilities":{}}}'
```

---

## 02 - Technology Stack

```
+======================+====================================================+
|  LAYER               |  TECHNOLOGY                                        |
+======================+====================================================+
|  Language            |  Go 1.26 (toolchain 1.26.11)                       |
|  Protocol            |  MCP (Model Context Protocol) via go-sdk v1.9.1    |
|  Transport           |  Streamable HTTP (SSE) + stdio (JSON-RPC)          |
|  Database            |  PostgreSQL 17                                     |
|  Vector Search       |  pgvector 0.8.0 (HNSW public, exact private)       |
|  Full-Text Search    |  tsvector + GIN (portuguese, english, simple)      |
|  Embeddings          |  multilingual-e5-small (384d, local sidecar)       |
|  Fusion              |  RRF (k=60, 40 candidates/branch, top 8)           |
|  Content Integrity   |  SHA-256 digests on all document revisions         |
|  Access Control      |  PostgreSQL RLS (per-workspace isolation)          |
|  Auth                |  OIDC JWT + stdio credential file                  |
|  Container           |  Docker Compose (PostgreSQL + embedding sidecar)   |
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
| + Session Mgmt   |                   | + Credential File|
+------------------+                   +------------------+
         |                                       |
         +-------------------+-------------------+
                             |
                             v
+------------------------------------------------------------------+
|                 Auth (OIDC / stdio credential)                   |
|                 Policy (deny-by-default ACL)                     |
+------------------------------------------------------------------+
                             |
                             v
+------------------------------------------------------------------+
|                      MCP Tool Router                             |
|  thirdbrain_search | thirdbrain_get_document |                   |
|  thirdbrain_get_advisory                                         |
+------------------------------------------------------------------+
         |                    |                    |
         v                    v                    v
+----------------+  +------------------+  +------------------+
| Hybrid Search  |  | Knowledge Store  |  | Advisory Service |
| - FTS (3 cfg)  |  | - Sources        |  | - CVE List sync  |
| - Vector (pgv) |  | - Documents      |  | - Alias lookup   |
| - RRF fusion   |  | - Revisions      |  | - Staleness (12h)|
| - Degraded mode|  | - Dedup/fencing  |  |                  |
+----------------+  +------------------+  +------------------+
         |                    |                    |
         v                    v                    v
+------------------------------------------------------------------+
|  Ingestion Worker (FOR UPDATE SKIP LOCKED job queue)             |
|  Parse Markdown -> Chunk -> Detect Language -> Embed -> Publish  |
+------------------------------------------------------------------+
                             |
                             v
+------------------------------------------------------------------+
|                    PostgreSQL 17 + pgvector                      |
|  6 migrations | RLS per workspace | 20 tables | HNSW public      |
+------------------------------------------------------------------+
                             |
                             v
+------------------------------------------------------------------+
|              Embedding Sidecar (sentence-transformers)           |
|  multilingual-e5-small | /embed + /health | gunicorn, non-root   |
+------------------------------------------------------------------+
```

---

## 04 - Project Structure

```
ThirdBrain/
  cmd/
    thirdbrain/                MCP server entry point
    thirdbrain-worker/         Ingestion worker entry point
    thirdbrainctl/             CLI (workspace, source management)
  internal/
    auth/                      OIDC JWT + stdio credential auth
    config/                    Config loading, validation, redaction
    embeddings/                Provider interface, HTTP sidecar client, mock
    evidence/                  Evidence chain (M3)
    ingestion/                 Parser, chunker, language detection, worker
    intelligence/              Advisory service (CVE lookup, staleness)
    knowledge/                 Source registry, document store, versioning
    memory/                    Memory subsystem (M3)
    observability/             Health checks (/livez, /readyz), metrics
    policy/                    ACL, deny-by-default, anti-enumeration
    retrieval/                 FTS, vector, hybrid RRF, types
    storage/postgres/          Connection pool, migration runner
    transport/mcp/             MCP tool handlers
  adapters/
    cvelist/                   CVE List connector (cvelistV5, delta sync)
  corpus/                      Curated knowledge corpus (frontmattered Markdown)
    payloads/                  Payload/bypass refs by CWE (PayloadsAllTheThings)
    disclosures/               Top HackerOne reports per bug class
    methodology/               Pentest methodology + cheatsheets (eJPT)
    threat-intel/              CVE/KEV index, threat catalog, bug-bounty patterns
    checklists/                Assessment checklists and process notes
    tools/build_corpus.py      Deterministic curation generator (re-runnable)
    ingest.sh                  Register sources + ingest corpus + HackerOne CSV
    MANIFEST.md / INDEX.md     Sources, licences, and per-document index
  migrations/
    000_extensions.sql         Extensions, roles, simple_unaccent config
    001_baseline_schema.sql    20 PRD tables (all entities)
    002_rls_policies.sql       Row-Level Security policies
    003_gin_indexes.sql        GIN indexes for FTS + identifiers
    004_hnsw_384.sql           HNSW index for public embeddings (384d)
    005_advisory_alias_expr.sql  Unique expression index on aliases[1]
  deploy/compose/
    docker-compose.yml         PostgreSQL + embedding sidecar
    embedding-sidecar/         Python sidecar (Dockerfile + server.py)
  docs/adr/                    Architecture Decision Records (ADR-001..010)
  experiments/m0/              M0 spike experiments (10 work packages)
  tests/
    integration/               Workspace isolation, negative tests, health
    goldset/                   Retrieval quality evaluation (recall, provenance)
  .github/workflows/
    ci.yml                     Format, vet, test (-race), build
    security-scan.yml          Semgrep, TruffleHog, govulncheck
```

---

## 05 - MCP Integration

Third Brain Sec is a pure MCP server. It serves context to AI assistants across the Effront ecosystem:

```
+---------------------------------------------------------------------------+
|  CONSUMER           |  INTEGRATION                                        |
+---------------------------------------------------------------------------+
|  AnarCry            |  Vulnerability context, advisory lookup, KB queries |
|  ZatchBuster        |  Target intelligence, service fingerprint context   |
|  OhmZ               |  Network context, port/service correlation          |
|  Claude / IDE       |  Security research, evidence review                 |
+---------------------------------------------------------------------------+
```

```
+---------------------------------------------------------------------------+
|  WHAT TBS DOES                     |  WHAT TBS DOES NOT DO                |
+---------------------------------------------------------------------------+
|  Retrieve security knowledge       |  Execute scans                       |
|  Provide verifiable evidence       |  Run commands on targets             |
|  Share context across tools        |  Act as an autonomous agent          |
|  Track advisories and freshness    |  Make security decisions             |
|  Maintain content integrity        |  Modify external systems             |
|  Degrade gracefully (lexical-only) |  Require cloud LLM dependency        |
+---------------------------------------------------------------------------+
```

---

## 06 - Database Schema

6 migrations, 20 tables, RLS on all private tables.

<details>
<summary><kbd>Schema Overview (click to expand)</kbd></summary>

```
+---------------------------------------------------------------------------+
|  MULTI-TENANCY                                                            |
|  workspaces          -- Tenant isolation boundary                         |
|  principals          -- Users and service accounts                        |
|  grants              -- RBAC: reader, writer, admin per workspace         |
|  engagements         -- Security engagement scope tracking                |
|  RLS policies        -- current_setting('thirdbrain.workspace_id')        |
|  thirdbrain_app role -- Non-superuser, no BYPASSRLS                       |
|                                                                           |
|  KNOWLEDGE STORE (M2)                                                     |
|  sources             -- Registered content origins with trust tier        |
|  documents           -- Canonical records (generation fencing, dedup)     |
|  document_revisions  -- Immutable revisions with SHA-256 digests          |
|  public_chunks       -- Public corpus (3 tsvector columns + GIN)          |
|  public_embeddings   -- Public corpus vectors (HNSW, 384d cosine)         |
|  private_chunks      -- Private corpus (RLS-isolated, exact scan)         |
|  private_embeddings  -- Private corpus vectors (RLS-isolated)             |
|  advisories          -- CVE/GHSA records with affected ranges             |
|  ingestion_jobs      -- Job queue (SKIP LOCKED, exponential backoff)      |
|                                                                           |
|  ANALYST WORKSPACE (M3 - schema present, code deferred)                   |
|  assets              -- Tracked assets per workspace                      |
|  observations        -- Structured security observations                  |
|  observation_revisions-- Immutable observation history                    |
|  findings            -- Triaged findings (CLI-only creation)              |
|  evidence            -- Evidence chain with content digests               |
|  notes               -- Analyst notes (agent notes require review)        |
|  relationships       -- Entity adjacency graph                            |
|                                                                           |
|  OPERATIONS                                                               |
|  idempotency_keys    -- At-most-once write guarantee                      |
|  deletion_ledger     -- Append-only audit trail (outside backup scope)    |
|  audit_events        -- Full audit log                                    |
|  corpus_releases     -- Index versioning                                  |
+---------------------------------------------------------------------------+
```

</details>

---

## 07 - Development

### Build

```bash
go build ./cmd/thirdbrain                 # MCP server
go build ./cmd/thirdbrain-worker          # Ingestion worker
go build ./cmd/thirdbrainctl              # CLI
```

### Test

```bash
go test ./... -race                       # All tests with race detector
go vet ./...                              # Static analysis
gofmt -l .                                # Format check
```

### Infrastructure

```bash
docker compose -f deploy/compose/docker-compose.yml up -d    # Start stack
docker compose -f deploy/compose/docker-compose.yml down      # Stop stack
```

### CI/CD

```
+---------------------------------------------------------------------------+
|  GitHub Actions                                                           |
+---------------------------------------------------------------------------+
|  ci.yml            Format, vet, test (-race, pgvector service), build     |
|  security-scan.yml Semgrep, TruffleHog, govulncheck, secret detection     |
+---------------------------------------------------------------------------+
```

All CI jobs use SHA-256 manual checkout and pin external actions by full commit SHA.

---

## 08 - Roadmap

```
+=======+==========================================+==========+
| PHASE |  SCOPE                                   |  STATUS  |
+=======+==========================================+==========+
|  M0   |  Architecture Validation Spike           |  DONE    |
|       |  - 10 work packages, 82 spike tests      |          |
|       |  - 7 ADRs, spike report                  |          |
|       |  - MCP in 2 clients (HTTP + stdio)       |          |
|       |  - Embedding model selection (384d)      |          |
|       |  - RLS isolation validated               |          |
+-------+------------------------------------------+----------+
|  M1   |  Secure Foundation                       |  DONE    |
|       |  - Auth (OIDC + stdio credential)        |          |
|       |  - ACL/RLS deny-by-default               |          |
|       |  - 6 migrations (20 tables)              |          |
|       |  - CLI (workspace, source management)    |          |
|       |  - Health (/livez, /readyz)              |          |
|       |  - CI + security scan pipelines          |          |
+-------+------------------------------------------+----------+
|  M2   |  Knowledge Core                          |  DONE    |
|       |  - Source registry with trust tiers      |          |
|       |  - Markdown parser + token-budget chunker|          |
|       |  - Document versioning (dedup, fencing)  |          |
|       |  - FTS 3 branches (pt/en/simple_unaccent)|          |
|       |  - Vector retrieval (HNSW public, exact  |          |
|       |    private), RRF hybrid fusion           |          |
|       |  - CVE List connector (cvelistV5)        |          |
|       |  - thirdbrain_get_advisory MCP tool      |          |
|       |  - Embedding sidecar (multilingual-e5)   |          |
|       |  - Gold set evaluation tests             |          |
+-------+------------------------------------------+----------+
|  M3   |  Shared Memory                           |  NEXT    |
|       |  - Observations, notes, evidence         |          |
|       |  - NVD/KEV/OSV enrichment                |          |
|       |  - match_inventory, deletion_ledger      |          |
|       |  - Crypto-shredding (evidence layer)     |          |
+-------+------------------------------------------+----------+
|  M4   |  Ecosystem Adoption                      |  PLAN    |
|       |  - ARTEX adapter, AnarCry pilot          |          |
|       |  - Contract freeze v1                    |          |
+-------+------------------------------------------+----------+
|  M5   |  Production Gate                         |  PLAN    |
|       |  - SLOs, restore, threat model, runbooks |          |
+-------+------------------------------------------+----------+
|  M6   |  Evolution                               |  PLAN    |
|       |  - Haunter, additional adapters          |          |
+=======+==========================================+==========+
```

---

## 09 - Ethical Use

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
|  - MCP tools are read-only by design (ADR-008)                            |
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
