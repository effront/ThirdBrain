package observability

import (
	"io"
	"net/http"
)

// Prometheus-style metric name constants per PRD section 12.3.
// No workspace, query, asset, or user IDs may appear in labels (privacy).
const (
	MetricMCPRequestsTotal          = "mcp_requests_total"
	MetricMCPRequestDurationSeconds = "mcp_request_duration_seconds"
	MetricMCPErrorsTotal            = "mcp_errors_total"
	MetricDBQueryDurationSeconds    = "db_query_duration_seconds"
	MetricDBConnectionsActive       = "db_connections_active"
	MetricEmbeddingRequestsTotal    = "embedding_requests_total"
	MetricEmbeddingLatencySeconds   = "embedding_latency_seconds"
)

// metricsBody is the static Prometheus text exposition placeholder.
// Pre-built at init time so the handler writes a constant string
// with no interpolation (avoids Codacy XSS false positive on Fprintf).
const metricsBody = "# HELP " + MetricMCPRequestsTotal + " Total MCP requests processed\n" +
	"# TYPE " + MetricMCPRequestsTotal + " counter\n" +
	"# HELP " + MetricMCPRequestDurationSeconds + " MCP request latency in seconds\n" +
	"# TYPE " + MetricMCPRequestDurationSeconds + " histogram\n" +
	"# HELP " + MetricMCPErrorsTotal + " Total MCP errors\n" +
	"# TYPE " + MetricMCPErrorsTotal + " counter\n" +
	"# HELP " + MetricDBQueryDurationSeconds + " Database query latency in seconds\n" +
	"# TYPE " + MetricDBQueryDurationSeconds + " histogram\n" +
	"# HELP " + MetricDBConnectionsActive + " Active database connections\n" +
	"# TYPE " + MetricDBConnectionsActive + " gauge\n" +
	"# HELP " + MetricEmbeddingRequestsTotal + " Total embedding requests\n" +
	"# TYPE " + MetricEmbeddingRequestsTotal + " counter\n" +
	"# HELP " + MetricEmbeddingLatencySeconds + " Embedding request latency in seconds\n" +
	"# TYPE " + MetricEmbeddingLatencySeconds + " histogram\n"

// MetricsHandler returns an http.HandlerFunc that serves a placeholder
// Prometheus text exposition endpoint. The actual metrics collection
// will be wired in when the instrumentation layer is built.
func MetricsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, metricsBody)
	}
}
