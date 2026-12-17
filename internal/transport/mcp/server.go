// Package mcp provides the MCP (Model Context Protocol) server for
// Third Brain Sec. It bridges the official MCP Go SDK to the domain
// services implemented in M2.
package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/intelligence"
	"github.com/effront/ThirdBrain/internal/knowledge"
	"github.com/effront/ThirdBrain/internal/policy"
	"github.com/effront/ThirdBrain/internal/retrieval"
	"github.com/jackc/pgx/v5/pgxpool"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Server is the MCP protocol server. It holds the MCP SDK server and
// the domain services needed to handle tool calls.
type Server struct {
	pool        *pgxpool.Pool
	enforcer    *policy.Enforcer
	auth        config.AuthConfig
	tools       *ToolHandler
	memoryTools *MemoryToolHandler
	sdk         *mcpsdk.Server
	handler     *mcpsdk.StreamableHTTPHandler
}

// NewServer creates a fully wired MCP server with M2 and M3 tool handlers.
func NewServer(
	pool *pgxpool.Pool,
	cfg *config.Config,
	enforcer *policy.Enforcer,
	auth config.AuthConfig,
	advisory *intelligence.AdvisoryService,
	docStore *knowledge.DocumentStore,
	hybrid *retrieval.HybridEngine,
) *Server {
	s := &Server{
		pool:     pool,
		enforcer: enforcer,
		auth:     auth,
	}

	s.tools = NewToolHandler(pool, advisory, docStore, hybrid)
	s.memoryTools = NewMemoryToolHandler(pool, cfg)

	s.sdk = mcpsdk.NewServer(
		&mcpsdk.Implementation{
			Name:    "thirdbrain",
			Version: "0.2.0",
		},
		&mcpsdk.ServerOptions{
			Instructions: "Third Brain Sec - Self-hosted Security Intelligence Engine",
			Logger:       slog.Default(),
		},
	)

	s.registerTools()

	s.handler = mcpsdk.NewStreamableHTTPHandler(
		func(_ *http.Request) *mcpsdk.Server { return s.sdk },
		&mcpsdk.StreamableHTTPOptions{
			Stateless: true,
			Logger:    slog.Default(),
		},
	)

	return s
}

// Handler returns an http.Handler that serves MCP requests via
// streamable HTTP transport.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// SDKServer returns the underlying MCP SDK server for stdio transport.
func (s *Server) SDKServer() *mcpsdk.Server {
	return s.sdk
}

func (s *Server) registerTools() {
	for _, def := range ToolDefinitions() {
		toolDef := &mcpsdk.Tool{
			Name:        def.Name,
			Description: def.Description,
			InputSchema: def.InputSchema,
		}

		switch def.Name {
		case "thirdbrain_search":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.tools.HandleSearch))
		case "thirdbrain_get_document":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.tools.HandleGetDocument))
		case "thirdbrain_get_advisory":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.tools.HandleGetAdvisory))
		}
	}

	for _, def := range MemoryToolDefinitions() {
		toolDef := &mcpsdk.Tool{
			Name:        def.Name,
			Description: def.Description,
			InputSchema: def.InputSchema,
		}

		switch def.Name {
		case "thirdbrain_save_note":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.memoryTools.HandleSaveNote))
		case "thirdbrain_import_observation":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.memoryTools.HandleImportObservation))
		case "thirdbrain_list_observations":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.memoryTools.HandleListObservations))
		case "thirdbrain_get_context":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.memoryTools.HandleGetContext))
		case "thirdbrain_get_evidence_metadata":
			s.sdk.AddTool(toolDef, s.wrapHandler(s.memoryTools.HandleGetEvidenceMetadata))
		}
	}
}

type domainHandler func(ctx context.Context, input json.RawMessage) (any, error)

func (s *Server) wrapHandler(h domainHandler) mcpsdk.ToolHandler {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
		result, err := h(ctx, req.Params.Arguments)
		if err != nil {
			if toolErr, ok := err.(*ToolError); ok {
				return &mcpsdk.CallToolResult{
					Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: toolErr.Message}},
					IsError: true,
				}, nil
			}
			return nil, err
		}

		data, marshalErr := json.Marshal(result)
		if marshalErr != nil {
			return nil, marshalErr
		}

		return &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: string(data)}},
		}, nil
	}
}
