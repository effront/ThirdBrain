// Package mcp provides the MCP (Model Context Protocol) server for
// Third Brain Sec. This is a stub that will be filled with the actual
// MCP SDK integration in M1.07.
package mcp

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/policy"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Server is the MCP protocol server. It holds references to the database
// pool, policy enforcer, and auth configuration needed to serve MCP
// requests. The actual MCP SDK wiring will be added in M1.07.
type Server struct {
	pool     *pgxpool.Pool
	enforcer *policy.Enforcer
	auth     config.AuthConfig
}

// NewServer creates an MCP Server stub. The pool, enforcer, and auth
// config will be used by the M1.07 implementation to handle MCP tools
// and resources with proper authorization.
func NewServer(pool *pgxpool.Pool, enforcer *policy.Enforcer, auth config.AuthConfig) *Server {
	return &Server{
		pool:     pool,
		enforcer: enforcer,
		auth:     auth,
	}
}

// Handler returns an http.Handler that serves MCP requests.
// For now it returns 501 Not Implemented - the actual MCP SDK integration
// will replace this in M1.07.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.Info("MCP endpoint not yet wired (M1.07)",
			"method", r.Method,
			"path", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "MCP endpoint not yet implemented",
		})
	})
}
