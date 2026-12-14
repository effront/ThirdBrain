# Third Brain Sec

Self-hosted security intelligence and context engine via MCP.

**Status:** M0 - Architecture Validation Spike

## What

Third Brain Sec (TBS) provides knowledge retrieval, persistent memory, verifiable evidence, and shared security context for the Effront ecosystem. It does not execute scans, run commands on targets, or act as an autonomous agent.

## Architecture

- **Core:** Go + MCP SDK
- **Storage:** PostgreSQL + pgvector + FTS
- **Embeddings:** Local ONNX Runtime (multilingual PT-BR/EN)
- **Transport:** MCP Streamable HTTP + stdio

See `docs/Third-Brain-Sec-PRD-v2.1.1.md` for the full specification.

## M0 Spike

```bash
# Build the MCP server experiment
make m0-mcp

# Run with Streamable HTTP
make m0-mcp-http

# Run with stdio
make m0-mcp-stdio

# Start PostgreSQL + pgvector
make compose-up
```

## Project Layout

```
docs/                   PRD and ADRs
experiments/m0/         Architecture validation spike code
evals/                  Benchmark corpus, queries, and relevance judgments
reports/m0/             Spike results and environment data
deploy/compose/         Docker Compose for dev infrastructure
```

## License

TBD - pending dependency and corpus license review.
