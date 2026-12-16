package retrieval

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PgFTSEngine implements FTSEngine using PostgreSQL full-text search
// across three fixed regconfig branches (portuguese, english, simple).
// PRD section 7.2: consolidate 3 branches into one deduplicated list.
type PgFTSEngine struct {
	pool *pgxpool.Pool
}

// NewPgFTSEngine creates an FTS engine backed by the given pool.
func NewPgFTSEngine(pool *pgxpool.Pool) *PgFTSEngine {
	return &PgFTSEngine{pool: pool}
}

var _ FTSEngine = (*PgFTSEngine)(nil)

type ftsQueryBranch struct {
	regconfig string
	column    string
}

var branches = []ftsQueryBranch{
	{regconfig: "portuguese", column: "tsv_portuguese"},
	{regconfig: "english", column: "tsv_english"},
	{regconfig: "simple", column: "tsv_simple"},
}

func (e *PgFTSEngine) SearchPublic(ctx context.Context, query string, _ Filters, limit int) ([]FTSResult, error) {
	return e.searchCorpus(ctx, "public_chunks", "", query, limit)
}

func (e *PgFTSEngine) SearchPrivate(ctx context.Context, workspaceID string, query string, _ Filters, limit int) ([]FTSResult, error) {
	return e.searchCorpus(ctx, "private_chunks", workspaceID, query, limit)
}

func (e *PgFTSEngine) SearchIdentifiers(ctx context.Context, identifiers []string, limit int) ([]FTSResult, error) {
	if len(identifiers) == 0 {
		return nil, nil
	}

	query := `SELECT a.id, a.aliases, a.source_revision, a.status
		FROM advisories a WHERE a.aliases && $1 LIMIT $2`

	rows, err := e.pool.Query(ctx, query, identifiers, limit)
	if err != nil {
		return nil, fmt.Errorf("retrieval: identifier search: %w", err)
	}
	defer rows.Close()

	var results []FTSResult
	for rows.Next() {
		var id string
		var aliases []string
		var sourceRev *string
		var status string
		if err := rows.Scan(&id, &aliases, &sourceRev, &status); err != nil {
			return nil, fmt.Errorf("retrieval: scan identifier result: %w", err)
		}
		excerpt := ""
		if sourceRev != nil {
			excerpt = *sourceRev
		}
		for _, alias := range aliases {
			results = append(results, FTSResult{
				ChunkID:    id,
				DocumentID: id,
				RevisionID: "",
				Excerpt:    excerpt,
				Title:      alias,
				FTSRank:    1.0,
			})
		}
	}
	return results, nil
}

func (e *PgFTSEngine) searchCorpus(ctx context.Context, table, workspaceID, query string, limit int) ([]FTSResult, error) {
	seen := make(map[string]int)
	var allResults []FTSResult

	for _, branch := range branches {
		results, err := e.searchBranch(ctx, table, workspaceID, query, branch, limit)
		if err != nil {
			return nil, err
		}
		for _, r := range results {
			if idx, ok := seen[r.ChunkID]; ok {
				if r.FTSRank > allResults[idx].FTSRank {
					allResults[idx] = r
				}
			} else {
				seen[r.ChunkID] = len(allResults)
				allResults = append(allResults, r)
			}
		}
	}

	if len(allResults) > limit {
		allResults = allResults[:limit]
	}
	return allResults, nil
}

func (e *PgFTSEngine) searchBranch(ctx context.Context, table, workspaceID, query string, branch ftsQueryBranch, limit int) ([]FTSResult, error) {
	var sql string
	var args []any

	if table == "public_chunks" {
		sql = fmt.Sprintf(`SELECT c.id, c.body, COALESCE(c.heading_path, ''), c.revision_id,
				d.id, COALESCE(s.origin_uri, ''), s.source_type, s.trust_tier,
				ts_rank(%s, plainto_tsquery('%s', $1)) AS rank
			FROM %s c
			JOIN document_revisions dr ON dr.id = c.revision_id
			JOIN documents d ON d.id = dr.document_id
			JOIN sources s ON s.id = d.source_id
			WHERE %s @@ plainto_tsquery('%s', $1)
			ORDER BY rank DESC
			LIMIT $2`,
			branch.column, branch.regconfig, table,
			branch.column, branch.regconfig)
		args = []any{query, limit}
	} else {
		sql = fmt.Sprintf(`SELECT c.id, c.body, COALESCE(c.heading_path, ''), c.revision_id,
				d.id, COALESCE(s.origin_uri, ''), s.source_type, s.trust_tier,
				ts_rank(%s, plainto_tsquery('%s', $1)) AS rank
			FROM %s c
			JOIN document_revisions dr ON dr.id = c.revision_id
			JOIN documents d ON d.id = dr.document_id
			JOIN sources s ON s.id = d.source_id
			WHERE c.workspace_id = $2 AND %s @@ plainto_tsquery('%s', $1)
			ORDER BY rank DESC
			LIMIT $3`,
			branch.column, branch.regconfig, table,
			branch.column, branch.regconfig)
		args = []any{query, workspaceID, limit}
	}

	rows, err := e.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("retrieval: FTS %s/%s: %w", table, branch.regconfig, err)
	}
	defer rows.Close()

	return scanFTSResults(rows)
}

func scanFTSResults(rows pgx.Rows) ([]FTSResult, error) {
	var results []FTSResult
	for rows.Next() {
		var r FTSResult
		if err := rows.Scan(
			&r.ChunkID, &r.Excerpt, &r.Title, &r.RevisionID,
			&r.DocumentID, &r.SourceURI, &r.SourceKind, &r.TrustTier,
			&r.FTSRank,
		); err != nil {
			return nil, fmt.Errorf("retrieval: scan FTS result: %w", err)
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("retrieval: FTS rows: %w", err)
	}
	return results, nil
}
