package artex_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newTestServer() http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "thirdbrain",
		Version: "0.0.1-m0",
	}, nil)

	type searchInput struct {
		Query string `json:"query" jsonschema:"search query"`
	}
	type searchOutput struct {
		Results []string `json:"results"`
	}

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_search",
		Description: "Search the knowledge corpus.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ searchInput) (*mcp.CallToolResult, searchOutput, error) {
		return nil, searchOutput{Results: []string{"test-result"}}, nil
	})

	handler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{JSONResponse: true})

	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	mux.Handle("/mcp/", handler)
	return mux
}

type jsonRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      any         `json:"id,omitempty"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type initResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities,omitempty"`
	ServerInfo      struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"serverInfo"`
}

type toolsListResult struct {
	Tools []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"tools"`
}

func postMCP(t *testing.T, ts *httptest.Server, req jsonRPCRequest, sessionID string) (*http.Response, jsonRPCResponse) {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	httpReq, err := http.NewRequest("POST", ts.URL+"/mcp", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	if sessionID != "" {
		httpReq.Header.Set("Mcp-Session-Id", sessionID)
	}

	resp, err := ts.Client().Do(httpReq)
	if err != nil {
		t.Fatalf("do: %v", err)
	}

	respBody, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	var rpcResp jsonRPCResponse
	if len(respBody) > 0 {
		if err := json.Unmarshal(respBody, &rpcResp); err != nil {
			t.Fatalf("unmarshal response %q: %v", string(respBody), err)
		}
	}
	return resp, rpcResp
}

func TestArtexProtocol20250618(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	resp, rpc := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2025-06-18",
			"clientInfo":      map[string]any{"name": "artex-middleware", "version": "0.1.0"},
			"capabilities":    map[string]any{},
		},
	}, "")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatal("no Mcp-Session-Id in response")
	}

	ct := resp.Header.Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("expected application/json, got %q", ct)
	}

	var init initResult
	if err := json.Unmarshal(rpc.Result, &init); err != nil {
		t.Fatalf("unmarshal init result: %v", err)
	}

	if init.ProtocolVersion != "2025-06-18" {
		t.Errorf("expected protocol 2025-06-18, got %q", init.ProtocolVersion)
	}
	if init.ServerInfo.Name != "thirdbrain" {
		t.Errorf("expected server name thirdbrain, got %q", init.ServerInfo.Name)
	}

	t.Logf("negotiated protocol=%s server=%s/%s session=%s",
		init.ProtocolVersion, init.ServerInfo.Name, init.ServerInfo.Version, sessionID)
}

func TestArtexProtocol20250326(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	resp, rpc := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2025-03-26",
			"clientInfo":      map[string]any{"name": "test-client", "version": "0.1.0"},
			"capabilities":    map[string]any{},
		},
	}, "")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var init initResult
	if err := json.Unmarshal(rpc.Result, &init); err != nil {
		t.Fatalf("unmarshal init result: %v", err)
	}

	if init.ProtocolVersion != "2025-03-26" {
		t.Errorf("expected protocol 2025-03-26, got %q", init.ProtocolVersion)
	}
}

func TestArtexProtocol20241105(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	resp, rpc := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2024-11-05",
			"clientInfo":      map[string]any{"name": "legacy-client", "version": "0.1.0"},
			"capabilities":    map[string]any{},
		},
	}, "")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var init initResult
	if err := json.Unmarshal(rpc.Result, &init); err != nil {
		t.Fatalf("unmarshal init result: %v", err)
	}

	if init.ProtocolVersion != "2024-11-05" {
		t.Errorf("expected protocol 2024-11-05, got %q", init.ProtocolVersion)
	}
}

func TestArtexJSONResponseNoSSE(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	resp, _ := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2025-06-18",
			"clientInfo":      map[string]any{"name": "artex-middleware", "version": "0.1.0"},
			"capabilities":    map[string]any{},
		},
	}, "")

	ct := resp.Header.Get("Content-Type")
	if ct != "application/json" {
		t.Fatalf("initialize: expected application/json, got %q (SSE leak)", ct)
	}

	sessionID := resp.Header.Get("Mcp-Session-Id")

	postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}, sessionID)

	resp2, rpc2 := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	}, sessionID)

	ct2 := resp2.Header.Get("Content-Type")
	if ct2 != "application/json" {
		t.Fatalf("tools/list: expected application/json, got %q (SSE leak)", ct2)
	}

	if rpc2.Error != nil {
		t.Fatalf("tools/list error: %s", rpc2.Error.Message)
	}

	var tools toolsListResult
	if err := json.Unmarshal(rpc2.Result, &tools); err != nil {
		t.Fatalf("unmarshal tools: %v", err)
	}

	if len(tools.Tools) == 0 {
		t.Error("expected at least one tool")
	}

	t.Logf("tools/list returned %d tools via application/json (no SSE)", len(tools.Tools))
}

func TestArtexSessionLifecycle(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	resp, _ := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2025-06-18",
			"clientInfo":      map[string]any{"name": "artex-middleware", "version": "0.1.0"},
			"capabilities":    map[string]any{},
		},
	}, "")

	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatal("no session ID")
	}

	postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}, sessionID)

	_, rpc := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	}, sessionID)

	if rpc.Error != nil {
		t.Fatalf("tools/list failed: %s", rpc.Error.Message)
	}

	req, _ := http.NewRequest("DELETE", ts.URL+"/mcp", nil)
	req.Header.Set("Mcp-Session-Id", sessionID)
	delResp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("delete session: %v", err)
	}
	delResp.Body.Close()

	if delResp.StatusCode != http.StatusOK && delResp.StatusCode != http.StatusNoContent && delResp.StatusCode != http.StatusMethodNotAllowed {
		t.Logf("DELETE /mcp returned %d (acceptable for SDK behavior)", delResp.StatusCode)
	}

	t.Logf("session lifecycle: init -> initialized -> tools/list -> delete, session=%s", sessionID)
}

func TestArtexToolCall(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	resp, _ := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2025-06-18",
			"clientInfo":      map[string]any{"name": "artex-middleware", "version": "0.1.0"},
			"capabilities":    map[string]any{},
		},
	}, "")

	sessionID := resp.Header.Get("Mcp-Session-Id")

	postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}, sessionID)

	_, rpc := postMCP(t, ts, jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "tools/call",
		Params: map[string]any{
			"name":      "thirdbrain_search",
			"arguments": map[string]any{},
		},
	}, sessionID)

	if rpc.Error != nil {
		t.Fatalf("tools/call error: code=%d msg=%s", rpc.Error.Code, rpc.Error.Message)
	}

	t.Logf("tools/call thirdbrain_search: %s", string(rpc.Result))
}

func TestArtexNoSessionReject(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	body, _ := json.Marshal(jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	})
	req, _ := http.NewRequest("POST", ts.URL+"/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Session-Id", "invalid-session-id-12345")

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		t.Error("expected rejection for invalid session, got 200")
	}

	t.Logf("invalid session correctly rejected with status %d", resp.StatusCode)
}

func TestArtexAcceptHeaderGap(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	body, _ := json.Marshal(jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": "2025-06-18",
			"clientInfo":      map[string]any{"name": "artex-middleware", "version": "0.1.0"},
			"capabilities":    map[string]any{},
		},
	})
	req, _ := http.NewRequest("POST", ts.URL+"/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	respBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		t.Log("SDK accepts Accept: application/json alone - no artex-middleware change needed")
	} else {
		t.Logf("SDK rejects Accept: application/json alone (status %d, body: %s)", resp.StatusCode, string(respBody))
		t.Log("GAP: artex-middleware must send Accept: application/json, text/event-stream")
	}
}

func TestSupportedProtocolVersions(t *testing.T) {
	versions := mcp.SupportedProtocolVersions()
	required := []string{"2025-06-18", "2025-03-26", "2024-11-05"}

	for _, v := range required {
		found := false
		for _, sv := range versions {
			if sv == v {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("required protocol version %q not in SupportedProtocolVersions: %v", v, versions)
		}
	}

	t.Logf("SDK supported versions: %v", versions)
}
