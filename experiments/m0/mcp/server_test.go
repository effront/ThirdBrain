package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestNewThirdBrainServer(t *testing.T) {
	srv := newThirdBrainServer()
	if srv == nil {
		t.Fatal("newThirdBrainServer returned nil")
	}
}

func TestHandleSearch(t *testing.T) {
	input := SearchInput{
		Query: "SQL injection prevention",
	}
	result, output, err := handleSearch(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("handleSearch returned error: %v", err)
	}
	if result != nil {
		t.Error("expected nil CallToolResult for fixture response")
	}
	if output.Status != "ok" {
		t.Errorf("expected status ok, got %s", output.Status)
	}
	if output.SchemaVersion != "1.0" {
		t.Errorf("expected schema_version 1.0, got %s", output.SchemaVersion)
	}
	if len(output.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(output.Results))
	}
	if output.Results[0].Rank != 1 {
		t.Errorf("expected rank 1, got %d", output.Results[0].Rank)
	}
	if output.RetrievalMode != "hybrid" {
		t.Errorf("expected retrieval_mode hybrid, got %s", output.RetrievalMode)
	}
}

func TestHandleGetAdvisory(t *testing.T) {
	input := GetAdvisoryInput{
		Identifier: "CVE-2026-99999",
	}
	_, output, err := handleGetAdvisory(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("handleGetAdvisory returned error: %v", err)
	}
	if output.AdvisoryID != "CVE-2026-99999" {
		t.Errorf("expected advisory_id CVE-2026-99999, got %s", output.AdvisoryID)
	}
	if output.Status != "ok" {
		t.Errorf("expected status ok, got %s", output.Status)
	}
}

func TestHandleGetContext(t *testing.T) {
	input := GetContextInput{
		Workspace:  "workspace-alpha",
		Engagement: "eng-001",
	}
	_, output, err := handleGetContext(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("handleGetContext returned error: %v", err)
	}
	if output.Workspace != "workspace-alpha" {
		t.Errorf("expected workspace workspace-alpha, got %s", output.Workspace)
	}
	if len(output.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(output.Items))
	}
	if output.Items[0].AuthorKind != "human" {
		t.Errorf("expected author_kind human, got %s", output.Items[0].AuthorKind)
	}
}

func TestWriteToolsReturnError(t *testing.T) {
	t.Run("save_note", func(t *testing.T) {
		_, _, err := handleSaveNote(context.Background(), nil, SaveNoteInput{
			Workspace:      "ws",
			Engagement:     "eng",
			Body:           "test",
			IdempotencyKey: "key",
		})
		if err == nil {
			t.Error("expected error from read-only spike")
		}
	})

	t.Run("import_observation", func(t *testing.T) {
		_, _, err := handleImportObservation(context.Background(), nil, ImportObservationInput{
			WorkspaceID:    "ws",
			IdempotencyKey: "key",
		})
		if err == nil {
			t.Error("expected error from read-only spike")
		}
	})
}

func TestContentDigest(t *testing.T) {
	digest := contentDigest("hello")
	if len(digest) != 64 {
		t.Errorf("expected 64-char hex SHA-256, got %d chars", len(digest))
	}
	expected := "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if digest != expected {
		t.Errorf("SHA-256 mismatch: got %s, want %s", digest, expected)
	}
}

func TestSearchRequestID(t *testing.T) {
	input := SearchInput{Query: "test"}
	_, output, _ := handleSearch(context.Background(), nil, input)
	if len(output.RequestID) == 0 {
		t.Error("request_id should not be empty")
	}
}

func TestGetDocumentDigest(t *testing.T) {
	input := GetDocumentInput{DocumentID: "doc-001"}
	_, output, _ := handleGetDocument(context.Background(), nil, input)
	if len(output.ContentDigest) != 64 {
		t.Errorf("expected 64-char hex SHA-256 digest, got %d chars", len(output.ContentDigest))
	}
}

func TestGetEvidenceMetadata(t *testing.T) {
	input := GetEvidenceMetadataInput{EvidenceID: "ev-001"}
	_, output, err := handleGetEvidenceMetadata(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.EvidenceID != "ev-001" {
		t.Errorf("expected evidence_id ev-001, got %s", output.EvidenceID)
	}
	if len(output.Digest) != 64 {
		t.Errorf("expected 64-char SHA-256 digest, got %d chars", len(output.Digest))
	}
}

// parseSSEMessages extracts JSON-RPC message data from an SSE-formatted
// response body. Each "data:" line is treated as a JSON payload.
func parseSSEMessages(body string) []json.RawMessage {
	var messages []json.RawMessage
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if len(data) > 0 {
				messages = append(messages, json.RawMessage(data))
			}
		}
	}
	return messages
}

// mcpPost sends a JSON-RPC request to the given URL and returns the response
// status code and body bytes.
func mcpPost(t *testing.T, url string, payload string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewBufferString(payload))
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("HTTP request failed: %v", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response body: %v", err)
	}
	return resp.StatusCode, respBody
}

// TestMCPHTTPTransport starts a real HTTP server with the MCP handler and
// exercises the transport with actual HTTP requests (initialize + tools/list).
// This covers Gap 1: transport-level integration test.
func TestMCPHTTPTransport(t *testing.T) {
	srv := newThirdBrainServer()
	handler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true})

	ts := httptest.NewServer(handler)
	defer ts.Close()

	// Step 1: send initialize request
	initPayload := `{"jsonrpc":"2.0","method":"initialize","id":1,"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0.1"}}}`
	statusCode, body := mcpPost(t, ts.URL+"/mcp", initPayload)
	if statusCode != http.StatusOK {
		t.Fatalf("initialize: expected 200, got %d, body: %s", statusCode, string(body))
	}

	// The response may be SSE (text/event-stream) or plain JSON.
	// Extract the JSON-RPC result from whichever format.
	var resultJSON []byte
	sseMessages := parseSSEMessages(string(body))
	if len(sseMessages) > 0 {
		resultJSON = sseMessages[0]
	} else {
		resultJSON = body
	}

	var initResp map[string]interface{}
	if err := json.Unmarshal(resultJSON, &initResp); err != nil {
		t.Fatalf("failed to parse initialize response: %v\nbody: %s", err, string(resultJSON))
	}

	result, ok := initResp["result"]
	if !ok {
		t.Fatalf("initialize response missing 'result' field: %s", string(resultJSON))
	}

	resultMap, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("result is not an object: %T", result)
	}

	serverInfo, ok := resultMap["serverInfo"]
	if !ok {
		t.Fatalf("result missing 'serverInfo': %s", string(resultJSON))
	}

	serverInfoMap, ok := serverInfo.(map[string]interface{})
	if !ok {
		t.Fatalf("serverInfo is not an object: %T", serverInfo)
	}

	if name, _ := serverInfoMap["name"].(string); name != "thirdbrain" {
		t.Errorf("expected serverInfo.name 'thirdbrain', got %q", name)
	}

	// Step 2: send tools/list request
	toolsPayload := `{"jsonrpc":"2.0","method":"tools/list","id":2,"params":{}}`
	statusCode, body = mcpPost(t, ts.URL+"/mcp", toolsPayload)
	if statusCode != http.StatusOK {
		t.Fatalf("tools/list: expected 200, got %d, body: %s", statusCode, string(body))
	}

	sseMessages = parseSSEMessages(string(body))
	if len(sseMessages) > 0 {
		resultJSON = sseMessages[0]
	} else {
		resultJSON = body
	}

	var toolsResp map[string]interface{}
	if err := json.Unmarshal(resultJSON, &toolsResp); err != nil {
		t.Fatalf("failed to parse tools/list response: %v\nbody: %s", err, string(resultJSON))
	}

	toolsResult, ok := toolsResp["result"]
	if !ok {
		t.Fatalf("tools/list response missing 'result': %s", string(resultJSON))
	}

	toolsResultMap, ok := toolsResult.(map[string]interface{})
	if !ok {
		t.Fatalf("tools/list result is not an object: %T", toolsResult)
	}

	toolsRaw, ok := toolsResultMap["tools"]
	if !ok {
		t.Fatalf("tools/list result missing 'tools': %s", string(resultJSON))
	}

	toolsList, ok := toolsRaw.([]interface{})
	if !ok {
		t.Fatalf("tools is not an array: %T", toolsRaw)
	}

	foundSearch := false
	for _, toolRaw := range toolsList {
		toolObj, ok := toolRaw.(map[string]interface{})
		if !ok {
			continue
		}
		if toolObj["name"] == "thirdbrain_search" {
			foundSearch = true
			break
		}
	}
	if !foundSearch {
		t.Errorf("thirdbrain_search not found in tools/list; got %d tools", len(toolsList))
	}
}

// TestHTTPRevocationMidSession starts an MCP server behind middleware that
// can simulate authorization revocation mid-session. After a successful
// initialize + tools/list, the middleware flag is set to revoked and a
// subsequent request receives 401 Unauthorized.
// This covers Gap 6: HTTP revocation simulation.
func TestHTTPRevocationMidSession(t *testing.T) {
	srv := newThirdBrainServer()
	mcpHandler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{Stateless: true})

	// Wrap in middleware that checks a revoked flag.
	var revoked atomic.Bool
	authMiddleware := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if revoked.Load() {
			http.Error(w, "token revoked", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r)
	})

	ts := httptest.NewServer(authMiddleware)
	defer ts.Close()

	// Step 1: initialize (should succeed)
	initPayload := `{"jsonrpc":"2.0","method":"initialize","id":1,"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0.1"}}}`
	statusCode, body := mcpPost(t, ts.URL+"/mcp", initPayload)
	if statusCode != http.StatusOK {
		t.Fatalf("pre-revocation initialize: expected 200, got %d, body: %s", statusCode, string(body))
	}

	// Step 2: tools/list (should succeed)
	toolsPayload := `{"jsonrpc":"2.0","method":"tools/list","id":2,"params":{}}`
	statusCode, body = mcpPost(t, ts.URL+"/mcp", toolsPayload)
	if statusCode != http.StatusOK {
		t.Fatalf("pre-revocation tools/list: expected 200, got %d, body: %s", statusCode, string(body))
	}

	// Step 3: simulate revocation
	revoked.Store(true)

	// Step 4: request after revocation should return 401
	postRevokePayload := `{"jsonrpc":"2.0","method":"tools/list","id":3,"params":{}}`
	statusCode, body = mcpPost(t, ts.URL+"/mcp", postRevokePayload)
	if statusCode != http.StatusUnauthorized {
		t.Fatalf("post-revocation: expected 401, got %d, body: %s", statusCode, string(body))
	}

	if !strings.Contains(string(body), "token revoked") {
		t.Errorf("expected 'token revoked' in response body, got: %s", string(body))
	}
}
