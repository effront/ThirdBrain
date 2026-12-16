package observability

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// ---------------------------------------------------------------------------
// Test doubles
// ---------------------------------------------------------------------------

type fakePinger struct{ err error }

func (f *fakePinger) Ping(_ context.Context) error { return f.err }

type fakeRow struct {
	val int64
	err error
}

func (r *fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > 0 {
		if p, ok := dest[0].(*int64); ok {
			*p = r.val
		}
	}
	return nil
}

type fakeMigrationQuerier struct {
	row *fakeRow
}

func (q *fakeMigrationQuerier) QueryRow(_ context.Context, _ string, _ ...any) Row {
	return q.row
}

type fakeProber struct{ err error }

func (p *fakeProber) Probe(_ context.Context) error { return p.err }

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestLivezAlwaysOK(t *testing.T) {
	h := NewHealthHandler()
	handler := h.LivezHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/livez", nil)
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Status != StatusOK {
		t.Fatalf("expected status %q, got %q", StatusOK, resp.Status)
	}
}

func TestReadyzAllHealthy(t *testing.T) {
	checkers := []Checker{
		NewDBChecker(&fakePinger{}),
		NewMigrationChecker(&fakeMigrationQuerier{row: &fakeRow{val: 1}}),
		NewAuthChecker(&fakeProber{}),
		NewEmbeddingChecker(&fakeProber{}),
	}
	h := NewHealthHandler(checkers...)
	handler := h.ReadyzHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Status != StatusOK {
		t.Fatalf("expected status %q, got %q", StatusOK, resp.Status)
	}
	for name, cr := range resp.Checks {
		if cr.Status != StatusOK {
			t.Errorf("checker %q: expected %q, got %q", name, StatusOK, cr.Status)
		}
	}
}

func TestReadyzDBDown(t *testing.T) {
	checkers := []Checker{
		NewDBChecker(&fakePinger{err: errors.New("connection refused")}),
		NewMigrationChecker(&fakeMigrationQuerier{row: &fakeRow{val: 1}}),
		NewAuthChecker(&fakeProber{}),
		NewEmbeddingChecker(&fakeProber{}),
	}
	h := NewHealthHandler(checkers...)
	handler := h.ReadyzHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	handler(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}

	var resp healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Status != StatusUnavailable {
		t.Fatalf("expected status %q, got %q", StatusUnavailable, resp.Status)
	}
	if resp.Checks["database"].Status != StatusUnavailable {
		t.Fatalf("expected database check %q, got %q",
			StatusUnavailable, resp.Checks["database"].Status)
	}
}

func TestReadyzDegradedEmbedding(t *testing.T) {
	checkers := []Checker{
		NewDBChecker(&fakePinger{}),
		NewMigrationChecker(&fakeMigrationQuerier{row: &fakeRow{val: 1}}),
		NewAuthChecker(&fakeProber{}),
		NewEmbeddingChecker(&fakeProber{err: errors.New("timeout")}),
	}
	h := NewHealthHandler(checkers...)
	handler := h.ReadyzHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	handler(rec, req)

	// Embedding degraded but DB + auth healthy -> 200
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Status != StatusDegraded {
		t.Fatalf("expected status %q, got %q", StatusDegraded, resp.Status)
	}
	if resp.Checks["embedding"].Status != StatusDegraded {
		t.Fatalf("expected embedding check %q, got %q",
			StatusDegraded, resp.Checks["embedding"].Status)
	}
}

func TestReadyzNoAuth(t *testing.T) {
	checkers := []Checker{
		NewDBChecker(&fakePinger{}),
		NewMigrationChecker(&fakeMigrationQuerier{row: &fakeRow{val: 1}}),
		NewAuthChecker(&fakeProber{err: errors.New("OIDC unreachable")}),
		NewEmbeddingChecker(&fakeProber{}),
	}
	h := NewHealthHandler(checkers...)
	handler := h.ReadyzHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	handler(rec, req)

	// PRD: no readiness without auth -> 503
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}

	var resp healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Status != StatusUnavailable {
		t.Fatalf("expected status %q, got %q", StatusUnavailable, resp.Status)
	}
	if resp.Checks["auth"].Status != StatusUnavailable {
		t.Fatalf("expected auth check %q, got %q",
			StatusUnavailable, resp.Checks["auth"].Status)
	}
}

func TestCheckResultJSON(t *testing.T) {
	resp := healthResponse{
		Status: StatusDegraded,
		Checks: map[string]CheckResult{
			"database": {Status: StatusOK, Duration: 0},
			"embedding": {
				Status:  StatusDegraded,
				Message: "lexical-only mode",
			},
		},
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	status, ok := decoded["status"].(string)
	if !ok || status != StatusDegraded {
		t.Fatalf("expected top-level status %q, got %v", StatusDegraded, decoded["status"])
	}

	checks, ok := decoded["checks"].(map[string]any)
	if !ok {
		t.Fatal("expected checks map in response")
	}

	dbCheck, ok := checks["database"].(map[string]any)
	if !ok {
		t.Fatal("expected database check in response")
	}
	if dbCheck["status"] != StatusOK {
		t.Fatalf("expected database status %q, got %v", StatusOK, dbCheck["status"])
	}

	embCheck, ok := checks["embedding"].(map[string]any)
	if !ok {
		t.Fatal("expected embedding check in response")
	}
	if embCheck["status"] != StatusDegraded {
		t.Fatalf("expected embedding status %q, got %v", StatusDegraded, embCheck["status"])
	}
	if embCheck["message"] != "lexical-only mode" {
		t.Fatalf("expected embedding message %q, got %v", "lexical-only mode", embCheck["message"])
	}
}
