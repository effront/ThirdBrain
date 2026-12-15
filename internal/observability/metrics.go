package observability

import (
	"fmt"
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

// MetricsHandler returns an http.HandlerFunc that serves a placeholder
// Prometheus text exposition endpoint. The actual metrics collection
// will be wired in when the instrumentation layer is built.
func MetricsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		// Placeholder TYPE/HELP lines - no values emitted yet.
		fmt.Fprintf(w, "# HELP %s Total MCP requests processed\n", MetricMCPRequestsTotal)
		fmt.Fprintf(w, "# TYPE %s counter\n", MetricMCPRequestsTotal)
		fmt.Fprintf(w, "# HELP %s MCP request latency in seconds\n", MetricMCPRequestDurationSeconds)
		fmt.Fprintf(w, "# TYPE %s histogram\n", MetricMCPRequestDurationSeconds)
		fmt.Fprintf(w, "# HELP %s Total MCP errors\n", MetricMCPErrorsTotal)
		fmt.Fprintf(w, "# TYPE %s counter\n", MetricMCPErrorsTotal)
		fmt.Fprintf(w, "# HELP %s Database query latency in seconds\n", MetricDBQueryDurationSeconds)
		fmt.Fprintf(w, "# TYPE %s histogram\n", MetricDBQueryDurationSeconds)
		fmt.Fprintf(w, "# HELP %s Active database connections\n", MetricDBConnectionsActive)
		fmt.Fprintf(w, "# TYPE %s gauge\n", MetricDBConnectionsActive)
		fmt.Fprintf(w, "# HELP %s Total embedding requests\n", MetricEmbeddingRequestsTotal)
		fmt.Fprintf(w, "# TYPE %s counter\n", MetricEmbeddingRequestsTotal)
		fmt.Fprintf(w, "# HELP %s Embedding request latency in seconds\n", MetricEmbeddingLatencySeconds)
		fmt.Fprintf(w, "# TYPE %s histogram\n", MetricEmbeddingLatencySeconds)
	}
}
