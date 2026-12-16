package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/effront/ThirdBrain/internal/observability"
)

// TestHealthLivez verifies that /livez always responds 200 with status "ok".
func TestHealthLivez(t *testing.T) {
	handler := observability.NewHealthHandler()
	livez := handler.LivezHandler()

	req := httptest.NewRequest(http.MethodGet, "/livez", nil)
	rec := httptest.NewRecorder()
	livez.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("/livez: got status %d, want %d", rec.Code, http.StatusOK)
	}

	var resp struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("/livez: decode body: %v", err)
	}
	if resp.Status != observability.StatusOK {
		t.Errorf("/livez: status = %q, want %q", resp.Status, observability.StatusOK)
	}
}

// TestHealthReadyzWithDB verifies that /readyz returns 200 when the
// database is healthy, using a real pool from the test setup.
func TestHealthReadyzWithDB(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()

	dbChecker := observability.NewDBChecker(pool)
	handler := observability.NewHealthHandler(dbChecker)
	readyz := handler.ReadyzHandler()

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	readyz.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("/readyz: got status %d, want %d", rec.Code, http.StatusOK)
	}

	var resp struct {
		Status string                               `json:"status"`
		Checks map[string]observability.CheckResult `json:"checks"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("/readyz: decode body: %v", err)
	}
	if resp.Status != observability.StatusOK {
		t.Errorf("/readyz: status = %q, want %q", resp.Status, observability.StatusOK)
	}
	dbResult, ok := resp.Checks["database"]
	if !ok {
		t.Fatal("/readyz: missing 'database' check in response")
	}
	if dbResult.Status != observability.StatusOK {
		t.Errorf("/readyz: database check = %q, want %q", dbResult.Status, observability.StatusOK)
	}
}

// failingPinger implements observability.Pinger and always returns an error.
type failingPinger struct{}

func (f *failingPinger) Ping(_ context.Context) error {
	return context.DeadlineExceeded
}

// TestHealthReadyzDBDown verifies that /readyz returns 503 when the
// database checker reports unavailable.
func TestHealthReadyzDBDown(t *testing.T) {
	dbChecker := observability.NewDBChecker(&failingPinger{})
	handler := observability.NewHealthHandler(dbChecker)
	readyz := handler.ReadyzHandler()

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	readyz.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/readyz (db down): got status %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	var resp struct {
		Status string                               `json:"status"`
		Checks map[string]observability.CheckResult `json:"checks"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("/readyz: decode body: %v", err)
	}
	if resp.Status != observability.StatusUnavailable {
		t.Errorf("/readyz: status = %q, want %q", resp.Status, observability.StatusUnavailable)
	}
	dbResult, ok := resp.Checks["database"]
	if !ok {
		t.Fatal("/readyz: missing 'database' check in response")
	}
	if dbResult.Status != observability.StatusUnavailable {
		t.Errorf("/readyz: database check = %q, want %q", dbResult.Status, observability.StatusUnavailable)
	}
}
