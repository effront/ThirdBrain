// Package observability provides health check endpoints and metrics
// for the Third Brain Sec server per PRD section 12.3.
package observability

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Status constants for health check results.
const (
	StatusOK          = "ok"
	StatusDegraded    = "degraded"
	StatusUnavailable = "unavailable"
)

// checkTimeout is the maximum duration for running all health checks.
const checkTimeout = 5 * time.Second

// Checker is the interface that health check components must implement.
type Checker interface {
	// Name returns a human-readable identifier for this checker.
	Name() string
	// Check performs the health check and returns its result.
	Check(ctx context.Context) CheckResult
}

// CheckResult holds the outcome of a single health check.
type CheckResult struct {
	Status   string        `json:"status"`
	Message  string        `json:"message,omitempty"`
	Duration time.Duration `json:"duration_ms"`
}

// MarshalJSON customises JSON encoding so Duration appears as milliseconds.
func (r CheckResult) MarshalJSON() ([]byte, error) {
	type alias struct {
		Status   string `json:"status"`
		Message  string `json:"message,omitempty"`
		Duration int64  `json:"duration_ms"`
	}
	return json.Marshal(alias{
		Status:   r.Status,
		Message:  r.Message,
		Duration: r.Duration.Milliseconds(),
	})
}

// healthResponse is the JSON envelope returned by health endpoints.
type healthResponse struct {
	Status string                 `json:"status"`
	Checks map[string]CheckResult `json:"checks,omitempty"`
}

// HealthHandler orchestrates a set of Checkers and exposes HTTP handlers.
type HealthHandler struct {
	checkers []Checker
}

// NewHealthHandler creates a HealthHandler that runs the given checkers.
func NewHealthHandler(checkers ...Checker) *HealthHandler {
	return &HealthHandler{checkers: checkers}
}

// LivezHandler returns an http.HandlerFunc that always responds 200.
// If the server is running, the process is alive.
func (h *HealthHandler) LivezHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		resp := healthResponse{Status: StatusOK}
		_ = json.NewEncoder(w).Encode(resp)
	}
}

// ReadyzHandler returns an http.HandlerFunc that runs every registered
// checker and reports aggregate readiness.
//
// Rules (PRD 12.3):
//   - Any critical checker returning StatusUnavailable -> 503
//   - Embedding checker returning StatusDegraded -> 200 with degraded warning
//   - Auth checker failing -> 503 (no readiness without auth)
func (h *HealthHandler) ReadyzHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), checkTimeout)
		defer cancel()

		results := h.runAll(ctx)

		aggregate := StatusOK
		for _, cr := range results {
			switch cr.Status {
			case StatusUnavailable:
				aggregate = StatusUnavailable
			case StatusDegraded:
				if aggregate == StatusOK {
					aggregate = StatusDegraded
				}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		if aggregate == StatusUnavailable {
			w.WriteHeader(http.StatusServiceUnavailable)
		} else {
			w.WriteHeader(http.StatusOK)
		}

		resp := healthResponse{
			Status: aggregate,
			Checks: results,
		}
		_ = json.NewEncoder(w).Encode(resp)
	}
}

// runAll executes every checker concurrently and collects results.
func (h *HealthHandler) runAll(ctx context.Context) map[string]CheckResult {
	type entry struct {
		name   string
		result CheckResult
	}

	var wg sync.WaitGroup
	ch := make(chan entry, len(h.checkers))

	for _, c := range h.checkers {
		wg.Add(1)
		go func(c Checker) {
			defer wg.Done()
			ch <- entry{name: c.Name(), result: c.Check(ctx)}
		}(c)
	}

	wg.Wait()
	close(ch)

	results := make(map[string]CheckResult, len(h.checkers))
	for e := range ch {
		results[e.name] = e.result
	}
	return results
}
