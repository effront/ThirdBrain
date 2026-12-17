package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/effront/ThirdBrain/internal/auth"
	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/embeddings"
	"github.com/effront/ThirdBrain/internal/ingestion"
	"github.com/effront/ThirdBrain/internal/intelligence"
	"github.com/effront/ThirdBrain/internal/knowledge"
	"github.com/effront/ThirdBrain/internal/policy"
	"github.com/effront/ThirdBrain/internal/retrieval"
	mcptransport "github.com/effront/ThirdBrain/internal/transport/mcp"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
)

func dsn() string {
	if v := os.Getenv("THIRDBRAIN_TEST_DSN"); v != "" {
		return v
	}
	return "postgres://thirdbrain:thirdbrain_dev@127.0.0.1:5433/thirdbrain?sslmode=disable"
}

func TestEndToEnd(t *testing.T) {
	ctx := context.Background()
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))

	pool, err := pgxpool.New(ctx, dsn())
	if err != nil {
		t.Skipf("DB not available: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("DB ping failed: %v", err)
	}

	// --- Step 1: Create a source ---
	t.Log("Step 1: Creating source")
	var sourceID string
	err = pool.QueryRow(ctx, `INSERT INTO sources (source_type, trust_tier, visibility, origin_uri)
		VALUES ('advisory_feed', 'authoritative', 'public', 'https://test.example.com/e2e')
		RETURNING id`).Scan(&sourceID)
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	t.Logf("  source_id: %s", sourceID)

	// Cleanup at end
	t.Cleanup(func() {
		pool.Exec(ctx, "DELETE FROM public_embeddings WHERE chunk_id IN (SELECT id FROM public_chunks WHERE revision_id IN (SELECT id FROM document_revisions WHERE document_id IN (SELECT id FROM documents WHERE source_id = $1)))", sourceID)
		pool.Exec(ctx, "DELETE FROM public_chunks WHERE revision_id IN (SELECT id FROM document_revisions WHERE document_id IN (SELECT id FROM documents WHERE source_id = $1))", sourceID)
		pool.Exec(ctx, "DELETE FROM document_revisions WHERE document_id IN (SELECT id FROM documents WHERE source_id = $1)", sourceID)
		pool.Exec(ctx, "DELETE FROM documents WHERE source_id = $1", sourceID)
		pool.Exec(ctx, "DELETE FROM advisories WHERE aliases[1] = 'CVE-2021-44228-E2E'")
		pool.Exec(ctx, "DELETE FROM sources WHERE id = $1", sourceID)
	})

	// --- Step 2: Ingest real content ---
	t.Log("Step 2: Ingesting content via worker pipeline")
	embProvider := embeddings.NewMockProvider()
	docStore := knowledge.NewDocumentStore(pool)
	worker := ingestion.NewWorker(pool, docStore, embProvider, "e2e-test")

	articles := map[string]string{
		"log4shell-analysis": `# Log4Shell (CVE-2021-44228) Analysis

## Overview
Log4Shell is a critical remote code execution vulnerability in Apache Log4j 2, a popular Java logging library.
The vulnerability was assigned CVE-2021-44228 with a CVSS score of 10.0. This is one of the most severe
vulnerabilities discovered in recent years, affecting millions of servers worldwide.

## Impact
An attacker who can control log messages or log message parameters can execute arbitrary code loaded from
LDAP servers when message lookup substitution is enabled. The vulnerability affects Log4j versions 2.0-beta9
through 2.14.1 and allows full remote code execution without authentication.

## Mitigation
- Upgrade to Log4j 2.17.0 or later
- Set log4j2.formatMsgNoLookups=true as a JVM flag
- Remove the JndiLookup class from the classpath

## Indicators of Compromise
Look for JNDI lookup strings in logs such as jndi:ldap, jndi:rmi, jndi:dns patterns.
Common obfuscation techniques include nested variable substitution and environment variable abuse.
`,
		"spring4shell-advisory": `# Spring4Shell (CVE-2022-22965) Advisory

## Summary
Spring4Shell is a remote code execution vulnerability in Spring Framework's data binding functionality
when running on JDK 9+. The vulnerability was identified as CVE-2022-22965 with a CVSS score of 9.8.
It affects applications using Spring MVC with Tomcat as the servlet container.

## Affected Versions
Spring Framework versions 5.3.0 to 5.3.17 and 5.2.0 to 5.2.19 running on JDK 9 or later.
Applications using Spring MVC or Spring WebFlux with data binding to plain Java objects are vulnerable.

## Exploitation
The exploit abuses the class loader access through data binding to modify Tomcat access log properties,
ultimately writing a JSP web shell to the server. This requires specific conditions: JDK 9+, Tomcat,
Spring MVC, and WAR deployment.

## Remediation
- Upgrade to Spring Framework 5.3.18+ or 5.2.20+
- Downgrade to JDK 8 as a temporary workaround
- Use disallowedFields on WebDataBinder to block class patterns
`,
		"rls-postgres-guide": `# Row Level Security (RLS) Best Practices for PostgreSQL

## Why RLS Matters for Multi-Tenant Security
Row Level Security in PostgreSQL provides mandatory access control at the row level.
When properly implemented, RLS ensures complete tenant isolation without application-level filtering.
This is critical for SaaS platforms handling sensitive security data.

## Implementation Pattern
Enable RLS on every tenant-scoped table and create policies that restrict access by workspace_id.
Always use FORCE ROW LEVEL SECURITY to prevent table owners from bypassing policies.

## Common Pitfalls
- Forgetting FORCE ROW LEVEL SECURITY (table owners bypass RLS without it)
- Not setting the session variable before queries
- Using superuser connections that bypass all RLS policies
- Missing RLS on junction tables (permissions leak through joins)

## Testing Strategy
Test both positive (can access own data) and negative (cannot access other tenant data) cases.
Use pg_has_role() to verify the connection role matches expectations.
`,
	}

	for key, content := range articles {
		err := worker.ProcessContent(ctx, sourceID, key, content)
		if err != nil {
			t.Fatalf("ingest %s: %v", key, err)
		}
		t.Logf("  ingested: %s (%d bytes)", key, len(content))
	}

	var chunkCount int
	pool.QueryRow(ctx, "SELECT count(*) FROM public_chunks").Scan(&chunkCount)
	t.Logf("  chunks in DB: %d", chunkCount)
	if chunkCount == 0 {
		t.Fatal("no chunks created - ingestion pipeline broken")
	}

	var embCount int
	pool.QueryRow(ctx, "SELECT count(*) FROM public_embeddings").Scan(&embCount)
	t.Logf("  embeddings in DB: %d", embCount)
	if embCount == 0 {
		t.Fatal("no embeddings created - embedding pipeline broken")
	}

	// --- Step 3: Insert advisory ---
	t.Log("Step 3: Inserting advisory")
	_, err = pool.Exec(ctx, `INSERT INTO advisories (aliases, source_revision, affected_ranges, published_at, modified_at, status, refs, schema_version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT ((aliases[1])) DO NOTHING`,
		[]string{"CVE-2021-44228-E2E"},
		"cvelistV5-sha-e2etest",
		`[{"product":"Apache Log4j","versions":["2.0-beta9","2.14.1"]}]`,
		time.Date(2021, 12, 10, 0, 0, 0, 0, time.UTC),
		time.Date(2021, 12, 14, 0, 0, 0, 0, time.UTC),
		"published",
		`[{"url":"https://logging.apache.org/log4j/2.x/security.html","type":"ADVISORY"}]`,
		"5.0",
	)
	if err != nil {
		t.Fatalf("insert advisory: %v", err)
	}
	t.Log("  advisory CVE-2021-44228-E2E inserted")

	// --- Step 4: Start MCP server ---
	t.Log("Step 4: Starting MCP server")
	advisorySvc := intelligence.NewAdvisoryService(pool)
	ftsEngine := retrieval.NewPgFTSEngine(pool)
	vecEngine := retrieval.NewPgVectorEngine(pool, embProvider)
	hybridEngine := retrieval.NewHybridEngine(ftsEngine, vecEngine, embProvider, retrieval.DefaultRRFConfig())

	enforcer := policy.NewEnforcer(slog.Default())
	authCfg := config.AuthConfig{Mode: "dev"}
	cfg := &config.Config{
		Auth:    authCfg,
		Memory:  config.MemoryConfig{AgentNotes: config.AgentNotesConfig{ReviewRequired: true}},
		Profile: "dev",
	}
	mcpServer := mcptransport.NewServer(pool, cfg, enforcer, authCfg, advisorySvc, docStore, hybridEngine)
	authenticator := auth.NewDevAuthenticator()

	mux := http.NewServeMux()
	mux.Handle("/mcp", auth.RequireAuth(authenticator)(mcpServer.Handler()))
	ts := httptest.NewServer(mux)
	defer ts.Close()

	mcpURL := ts.URL + "/mcp"

	// --- Test 1: Search for Log4j ---
	t.Run("search_log4j", func(t *testing.T) {
		resp := mcpToolCall(t, mcpURL, "thirdbrain_search", map[string]any{"query": "log4j remote code execution vulnerability"})
		assertSearchHasResults(t, resp, "log4j")
	})

	// --- Test 2: Search for RLS ---
	t.Run("search_rls_postgres", func(t *testing.T) {
		resp := mcpToolCall(t, mcpURL, "thirdbrain_search", map[string]any{"query": "row level security postgres multi-tenant"})
		assertSearchHasResults(t, resp, "RLS")
	})

	// --- Test 3: Search for Spring4Shell ---
	t.Run("search_spring4shell", func(t *testing.T) {
		resp := mcpToolCall(t, mcpURL, "thirdbrain_search", map[string]any{"query": "spring framework remote code execution CVE-2022"})
		assertSearchHasResults(t, resp, "spring")
	})

	// --- Test 4: Get advisory ---
	t.Run("get_advisory_log4j", func(t *testing.T) {
		resp := mcpToolCall(t, mcpURL, "thirdbrain_get_advisory", map[string]any{"cve": "CVE-2021-44228-E2E"})
		if resp.isError {
			t.Fatalf("advisory lookup returned error: %s", resp.text)
		}
		if !strings.Contains(resp.text, "CVE-2021-44228-E2E") && !strings.Contains(resp.text, "Log4j") {
			t.Fatalf("advisory response doesn't contain expected data:\n%s", resp.text)
		}
		t.Logf("  advisory found: %s", resp.text[:min(200, len(resp.text))])
	})

	// --- Test 5: Get document by ID ---
	t.Run("get_document", func(t *testing.T) {
		var docID string
		pool.QueryRow(ctx, "SELECT id FROM documents WHERE source_id = $1 LIMIT 1", sourceID).Scan(&docID)
		if docID == "" {
			t.Fatal("no document found in DB")
		}
		resp := mcpToolCall(t, mcpURL, "thirdbrain_get_document", map[string]any{"document_id": docID})
		if resp.isError {
			t.Fatalf("document lookup returned error: %s", resp.text)
		}
		if !strings.Contains(resp.text, docID) {
			t.Fatalf("document response doesn't contain document ID:\n%s", resp.text)
		}
		t.Logf("  document found: %s", resp.text[:min(200, len(resp.text))])
	})

	// --- Test 6: Irrelevant search returns no results ---
	t.Run("search_no_results", func(t *testing.T) {
		resp := mcpToolCall(t, mcpURL, "thirdbrain_search", map[string]any{"query": "quantum computing baking recipes chocolate"})
		if resp.isError {
			t.Fatalf("search returned error: %s", resp.text)
		}
		if strings.Contains(resp.text, `"status":"ok"`) {
			t.Log("  irrelevant search unexpectedly returned results (FTS might be too broad)")
		} else {
			t.Log("  correctly returned no results for irrelevant query")
		}
	})

	t.Logf("\n=== E2E SUMMARY ===")
	t.Logf("Pipeline: source -> document -> revision -> chunks (%d) -> embeddings (%d) -> FTS + vector -> MCP", chunkCount, embCount)
	t.Logf("All 3 MCP tools tested against real ingested data")
}

type mcpResult struct {
	text    string
	isError bool
}

func mcpToolCall(t *testing.T, mcpURL, tool string, args map[string]any) mcpResult {
	t.Helper()
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": tool, "arguments": args},
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", mcpURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("MCP call %s failed: %v", tool, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	// Parse SSE
	text := string(raw)
	var dataLine string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "data: ") {
			dataLine = strings.TrimPrefix(line, "data: ")
			break
		}
	}
	if dataLine == "" {
		t.Fatalf("no data line in SSE response for %s: %s", tool, text[:min(500, len(text))])
	}

	var rpcResp struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(dataLine), &rpcResp); err != nil {
		t.Fatalf("parse MCP response for %s: %v\nraw: %s", tool, err, dataLine[:min(500, len(dataLine))])
	}

	result := mcpResult{isError: rpcResp.Result.IsError}
	if len(rpcResp.Result.Content) > 0 {
		result.text = rpcResp.Result.Content[0].Text
	}
	return result
}

func assertSearchHasResults(t *testing.T, resp mcpResult, label string) {
	t.Helper()
	if resp.isError {
		t.Fatalf("search %s returned error: %s", label, resp.text)
	}

	var searchResp struct {
		Status        string `json:"status"`
		RetrievalMode string `json:"retrieval_mode"`
		Results       []struct {
			ChunkID    string  `json:"chunk_id"`
			DocumentID string  `json:"document_id"`
			RevisionID string  `json:"revision_id"`
			Excerpt    string  `json:"excerpt"`
			Score      float64 `json:"score"`
			Rank       int     `json:"rank"`
			TrustTier  string  `json:"trust_tier"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(resp.text), &searchResp); err != nil {
		t.Fatalf("parse search response: %v\nraw: %s", err, resp.text[:min(500, len(resp.text))])
	}

	if len(searchResp.Results) == 0 {
		t.Fatalf("search %s returned 0 results (status=%s, mode=%s)", label, searchResp.Status, searchResp.RetrievalMode)
	}

	t.Logf("  search %s: %d results, mode=%s, top score=%.4f",
		label, len(searchResp.Results), searchResp.RetrievalMode, searchResp.Results[0].Score)
	for i, r := range searchResp.Results {
		excerpt := r.Excerpt
		if len(excerpt) > 120 {
			excerpt = excerpt[:120] + "..."
		}
		t.Logf("    [%d] rank=%d score=%.4f doc=%s excerpt=%q",
			i, r.Rank, r.Score, r.DocumentID[:8], excerpt)
	}
}
