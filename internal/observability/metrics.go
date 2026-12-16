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
	MetricDBPoolInUse               = "db_pool_in_use"
	MetricEmbeddingRequestsTotal    = "embedding_requests_total"
	MetricEmbeddingLatencySeconds   = "embedding_latency_seconds"
	MetricRetrievalDurationSeconds  = "retrieval_duration_seconds"
	MetricRetrievalDegradedTotal    = "retrieval_degraded_total"
	MetricIngestJobsTotal           = "ingest_jobs_total"
	MetricIngestQueueAgeSeconds     = "ingest_queue_age_seconds"
	MetricSourceLastSuccessTS       = "source_last_success_timestamp"
	MetricPolicyDenialsTotal        = "policy_denials_total"
	MetricBackupLastSuccessTS       = "backup_last_success_timestamp"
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
	"# HELP " + MetricDBPoolInUse + " Database pool connections in use\n" +
	"# TYPE " + MetricDBPoolInUse + " gauge\n" +
	"# HELP " + MetricEmbeddingRequestsTotal + " Total embedding requests\n" +
	"# TYPE " + MetricEmbeddingRequestsTotal + " counter\n" +
	"# HELP " + MetricEmbeddingLatencySeconds + " Embedding request latency in seconds\n" +
	"# TYPE " + MetricEmbeddingLatencySeconds + " histogram\n" +
	"# HELP " + MetricRetrievalDurationSeconds + " Retrieval latency in seconds\n" +
	"# TYPE " + MetricRetrievalDurationSeconds + " histogram\n" +
	"# HELP " + MetricRetrievalDegradedTotal + " Total degraded mode retrieval fallbacks\n" +
	"# TYPE " + MetricRetrievalDegradedTotal + " counter\n" +
	"# HELP " + MetricIngestJobsTotal + " Total ingestion jobs by state\n" +
	"# TYPE " + MetricIngestJobsTotal + " counter\n" +
	"# HELP " + MetricIngestQueueAgeSeconds + " Age of oldest unclaimed ingestion job\n" +
	"# TYPE " + MetricIngestQueueAgeSeconds + " gauge\n" +
	"# HELP " + MetricSourceLastSuccessTS + " Timestamp of last successful source sync\n" +
	"# TYPE " + MetricSourceLastSuccessTS + " gauge\n" +
	"# HELP " + MetricPolicyDenialsTotal + " Total policy denials by reason\n" +
	"# TYPE " + MetricPolicyDenialsTotal + " counter\n" +
	"# HELP " + MetricBackupLastSuccessTS + " Timestamp of last successful backup\n" +
	"# TYPE " + MetricBackupLastSuccessTS + " gauge\n"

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
