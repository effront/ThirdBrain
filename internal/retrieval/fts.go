package retrieval

import (
	"context"
	"fmt"
	"strings"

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
	{regconfig: "simple_unaccent", column: "tsv_simple"},
}

func (e *PgFTSEngine) SearchPublic(ctx context.Context, query string, filters Filters, limit int) ([]FTSResult, error) {
	return e.searchCorpus(ctx, "public_chunks", "", query, filters, limit)
}

func (e *PgFTSEngine) SearchPrivate(ctx context.Context, workspaceID string, query string, filters Filters, limit int) ([]FTSResult, error) {
	return e.searchCorpus(ctx, "private_chunks", workspaceID, query, filters, limit)
}

func (e *PgFTSEngine) SearchIdentifiers(ctx context.Context, identifiers []string, limit int) ([]FTSResult, error) {
	if len(identifiers) == 0 {
		return nil, nil
	}

	var allResults []FTSResult

	advResults, err := e.matchAdvisoryAliases(ctx, identifiers, limit)
	if err != nil {
		return nil, err
	}
	allResults = append(allResults, advResults...)

	bodyResults, err := e.matchChunkBodies(ctx, "public_chunks", "", identifiers, limit)
	if err != nil {
		return nil, err
	}
	allResults = append(allResults, bodyResults...)

	return deduplicateFTS(allResults), nil
}

func (e *PgFTSEngine) searchCorpus(ctx context.Context, table, workspaceID, query string, filters Filters, limit int) ([]FTSResult, error) {
	seen := make(map[string]int)
	var allResults []FTSResult

	for _, branch := range branches {
		results, err := e.searchBranch(ctx, table, workspaceID, query, branch, filters, limit)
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

func (e *PgFTSEngine) searchBranch(
	ctx context.Context,
	table, workspaceID, query string,
	branch ftsQueryBranch,
	filters Filters,
	limit int,
) ([]FTSResult, error) {
	qp := newFTSParams()

	queryRef := qp.bind(prepareFTSQuery(query))
	qp.addClause(fmt.Sprintf(
		"c.%s @@ websearch_to_tsquery('%s', %s)",
		branch.column, branch.regconfig, queryRef,
	))

	if workspaceID != "" {
		qp.addClause(fmt.Sprintf("c.workspace_id = %s", qp.bind(workspaceID)))
	}

	qp.applyFilters(filters)
	limitRef := qp.bind(limit)

	rankExpr := fmt.Sprintf(
		"ts_rank(c.%s, websearch_to_tsquery('%s', %s))",
		branch.column, branch.regconfig, queryRef,
	)

	// codacy:ignore - table/column from hardcoded constants, user values via $N
	sql := fmt.Sprintf(`SELECT c.id, c.body, COALESCE(c.heading_path, ''), c.revision_id,
		d.id, COALESCE(s.origin_uri, ''), s.source_type, s.trust_tier,
		%s AS rank
	FROM %s c
	JOIN document_revisions dr ON dr.id = c.revision_id
	JOIN documents d ON d.id = dr.document_id
	JOIN sources s ON s.id = d.source_id
	WHERE %s
	ORDER BY rank DESC
	LIMIT %s`, rankExpr, table, qp.where(), limitRef)

	rows, err := e.pool.Query(ctx, sql, qp.args...)
	if err != nil {
		return nil, fmt.Errorf("retrieval: FTS %s/%s: %w", table, branch.regconfig, err)
	}
	defer rows.Close()

	return scanFTSResults(rows)
}

// matchAdvisoryAliases searches the advisories table using the GIN index
// on aliases for any of the given identifiers.
func (e *PgFTSEngine) matchAdvisoryAliases(ctx context.Context, identifiers []string, limit int) ([]FTSResult, error) {
	rows, err := e.pool.Query(ctx,
		`SELECT a.id, a.aliases, a.source_revision, a.status
		FROM advisories a WHERE a.aliases && $1 LIMIT $2`,
		identifiers, limit)
	if err != nil {
		return nil, fmt.Errorf("retrieval: advisory alias search: %w", err)
	}
	defer rows.Close()

	var results []FTSResult
	for rows.Next() {
		var id string
		var aliases []string
		var sourceRev *string
		var status string
		if err := rows.Scan(&id, &aliases, &sourceRev, &status); err != nil {
			return nil, fmt.Errorf("retrieval: scan advisory result: %w", err)
		}
		excerpt := ""
		if sourceRev != nil {
			excerpt = *sourceRev
		}
		for _, alias := range aliases {
			results = append(results, FTSResult{
				ChunkID:    id,
				DocumentID: id,
				Excerpt:    excerpt,
				Title:      alias,
				FTSRank:    1.0,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("retrieval: advisory rows: %w", err)
	}
	return results, nil
}

// matchChunkBodies searches chunk body text for exact identifier occurrences
// using ILIKE with parameterized values.
func (e *PgFTSEngine) matchChunkBodies(ctx context.Context, table, workspaceID string, identifiers []string, limit int) ([]FTSResult, error) {
	var allResults []FTSResult

	for _, ident := range identifiers {
		results, err := e.matchSingleBody(ctx, table, workspaceID, ident, limit)
		if err != nil {
			return nil, err
		}
		allResults = append(allResults, results...)
	}

	return allResults, nil
}

func (e *PgFTSEngine) matchSingleBody(ctx context.Context, table, workspaceID, identifier string, limit int) ([]FTSResult, error) {
	qp := newFTSParams()
	qp.addClause(fmt.Sprintf("c.body ILIKE %s", qp.bind("%"+escapeLike(identifier)+"%")))

	if workspaceID != "" {
		qp.addClause(fmt.Sprintf("c.workspace_id = %s", qp.bind(workspaceID)))
	}

	limitRef := qp.bind(limit)

	// codacy:ignore - table from hardcoded constant, user values via $N
	sql := fmt.Sprintf(`SELECT c.id, c.body, COALESCE(c.heading_path, ''), c.revision_id,
		d.id, COALESCE(s.origin_uri, ''), s.source_type, s.trust_tier,
		1.0 AS rank
	FROM %s c
	JOIN document_revisions dr ON dr.id = c.revision_id
	JOIN documents d ON d.id = dr.document_id
	JOIN sources s ON s.id = d.source_id
	WHERE %s
	LIMIT %s`, table, qp.where(), limitRef)

	rows, err := e.pool.Query(ctx, sql, qp.args...)
	if err != nil {
		return nil, fmt.Errorf("retrieval: chunk body match %q: %w", identifier, err)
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

// deduplicateFTS merges results by ChunkID, keeping the highest FTSRank.
func deduplicateFTS(results []FTSResult) []FTSResult {
	seen := make(map[string]int)
	var out []FTSResult
	for _, r := range results {
		if idx, exists := seen[r.ChunkID]; exists {
			if r.FTSRank > out[idx].FTSRank {
				out[idx] = r
			}
			continue
		}
		seen[r.ChunkID] = len(out)
		out = append(out, r)
	}
	return out
}

// prepareFTSQuery converts a natural-language query for websearch_to_tsquery.
// Short queries (1-2 words) keep AND semantics for precision.
// Longer queries insert OR between terms so partial matches surface,
// with ts_rank ordering by how many terms match.
func prepareFTSQuery(query string) string {
	words := strings.Fields(query)
	if len(words) <= 2 {
		return query
	}
	return strings.Join(words, " or ")
}

// escapeLike escapes LIKE/ILIKE wildcards in a user-provided value.
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// ftsParams builds parameterized SQL WHERE clauses with auto-incrementing
// $N placeholders. Table and column names come from hardcoded Go constants;
// all user-provided values go through bind().
type ftsParams struct {
	clauses []string
	args    []any
	idx     int
}

func newFTSParams() *ftsParams {
	return &ftsParams{idx: 1}
}

func (p *ftsParams) bind(val any) string {
	ref := fmt.Sprintf("$%d", p.idx)
	p.args = append(p.args, val)
	p.idx++
	return ref
}

func (p *ftsParams) addClause(clause string) {
	p.clauses = append(p.clauses, clause)
}

func (p *ftsParams) where() string {
	return strings.Join(p.clauses, " AND ")
}

func (p *ftsParams) applyFilters(filters Filters) {
	if len(filters.SourceTypes) > 0 {
		p.addClause(fmt.Sprintf("s.source_type = ANY(%s)", p.bind(filters.SourceTypes)))
	}
	if len(filters.TrustTiers) > 0 {
		p.addClause(fmt.Sprintf("s.trust_tier = ANY(%s)", p.bind(filters.TrustTiers)))
	}
	if len(filters.Languages) > 0 {
		p.addClause(fmt.Sprintf("c.language = ANY(%s)", p.bind(filters.Languages)))
	}
	if filters.DateAfter != nil {
		p.addClause(fmt.Sprintf("dr.published_at >= %s", p.bind(*filters.DateAfter)))
	}
	if filters.DateBefore != nil {
		p.addClause(fmt.Sprintf("dr.published_at <= %s", p.bind(*filters.DateBefore)))
	}
}
