package retrieval

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/effront/ThirdBrain/internal/embeddings"
)

// PgVectorEngine implements VectorEngine using pgvector cosine distance
// (exact scan). It queries public_embeddings and private_embeddings,
// filtering by model_revision to avoid comparing incompatible embeddings.
type PgVectorEngine struct {
	pool     *pgxpool.Pool
	provider embeddings.Provider
}

// NewPgVectorEngine creates a PgVectorEngine bound to the given pool and
// embedding provider. The provider's manifest determines which
// model_revision rows are queried.
func NewPgVectorEngine(pool *pgxpool.Pool, provider embeddings.Provider) *PgVectorEngine {
	return &PgVectorEngine{pool: pool, provider: provider}
}

// compile-time interface check
var _ VectorEngine = (*PgVectorEngine)(nil)

const publicSearchSQL = `
SELECT pe.chunk_id, pe.embedding <=> $1::vector AS distance,
       pc.body, COALESCE(pc.heading_path, ''), pc.revision_id,
       d.id, COALESCE(s.origin_uri, ''), s.source_type, s.trust_tier
  FROM public_embeddings pe
  JOIN public_chunks pc ON pc.id = pe.chunk_id
  JOIN document_revisions dr ON dr.id = pc.revision_id
  JOIN documents d ON d.id = dr.document_id
  JOIN sources s ON s.id = d.source_id
 WHERE pe.model_revision = $2 AND pe.status = 'active'
 ORDER BY pe.embedding <=> $1::vector
 LIMIT $3`

const privateSearchSQL = `
SELECT pre.chunk_id, pre.embedding <=> $1::vector AS distance,
       pc.body, COALESCE(pc.heading_path, ''), pc.revision_id,
       d.id, COALESCE(s.origin_uri, ''), s.source_type, s.trust_tier
  FROM private_embeddings pre
  JOIN private_chunks pc ON pc.id = pre.chunk_id
  JOIN document_revisions dr ON dr.id = pc.revision_id
  JOIN documents d ON d.id = dr.document_id
  JOIN sources s ON s.id = d.source_id
 WHERE pre.workspace_id = $2 AND pre.model_revision = $3 AND pre.status = 'active'
 ORDER BY pre.embedding <=> $1::vector
 LIMIT $4`

func (e *PgVectorEngine) SearchPublic(ctx context.Context, vector []float32, _ Filters, limit int) ([]VectorResult, error) {
	vecStr := FormatVector(vector)
	modelRev := e.provider.ModelManifest().ManifestRevision()

	rows, err := e.pool.Query(ctx, publicSearchSQL, vecStr, modelRev, limit)
	if err != nil {
		return nil, fmt.Errorf("retrieval: public vector search: %w", err)
	}
	defer rows.Close()

	return scanVectorResults(rows)
}

func (e *PgVectorEngine) SearchPrivate(ctx context.Context, workspaceID string, vector []float32, _ Filters, limit int) ([]VectorResult, error) {
	vecStr := FormatVector(vector)
	modelRev := e.provider.ModelManifest().ManifestRevision()

	rows, err := e.pool.Query(ctx, privateSearchSQL, vecStr, workspaceID, modelRev, limit)
	if err != nil {
		return nil, fmt.Errorf("retrieval: private vector search: %w", err)
	}
	defer rows.Close()

	return scanVectorResults(rows)
}

func scanVectorResults(rows pgx.Rows) ([]VectorResult, error) {
	var results []VectorResult
	for rows.Next() {
		var r VectorResult
		if err := rows.Scan(
			&r.ChunkID, &r.Distance,
			&r.Excerpt, &r.Title, &r.RevisionID,
			&r.DocumentID, &r.SourceURI, &r.SourceKind, &r.TrustTier,
		); err != nil {
			return nil, fmt.Errorf("retrieval: scan vector result: %w", err)
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("retrieval: vector rows iteration: %w", err)
	}
	return results, nil
}

// DistanceToScore converts pgvector cosine distance to similarity.
// Cosine distance: 0 = identical, 2 = opposite.
// Similarity:      1 = identical, -1 = opposite.
func DistanceToScore(distance float64) float64 {
	return 1 - distance
}

// FormatVector serializes a float32 slice to pgvector text format: [0.1,0.2,0.3]
func FormatVector(v []float32) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.FormatFloat(float64(f), 'f', -1, 32))
	}
	sb.WriteByte(']')
	return sb.String()
}
