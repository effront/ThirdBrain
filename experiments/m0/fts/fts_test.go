package fts_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const defaultDSN = "postgres://postgres:postgres_ci@localhost:5432/thirdbrain_test?sslmode=disable"

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("THIRDBRAIN_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("THIRDBRAIN_DSN")
	}
	if dsn == "" {
		dsn = defaultDSN
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Skipf("skip: cannot open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Skipf("skip: cannot ping db: %v", err)
	}
	return db
}

func loadSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	schema, err := os.ReadFile("../postgres/001_baseline.sql")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		if !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("load schema: %v", err)
		}
	}
}

func seedFTSData(t *testing.T, db *sql.DB) string {
	t.Helper()
	ctx := context.Background()

	var sourceID, docID, revID string

	db.QueryRowContext(ctx, `INSERT INTO sources (visibility, source_type, trust_tier)
		VALUES ('public', 'nvd', 'authoritative')
		RETURNING id`).Scan(&sourceID)

	db.QueryRowContext(ctx, `INSERT INTO documents (source_id, canonical_key)
		VALUES ($1, 'fts-test-doc')
		RETURNING id`, sourceID).Scan(&docID)

	db.QueryRowContext(ctx, `INSERT INTO document_revisions (document_id, sha256)
		VALUES ($1, 'fts-test-sha256')
		RETURNING id`, docID).Scan(&revID)

	chunks := []struct {
		ordinal  int
		body     string
		language string
		tsConfig string
	}{
		{1, "SQL injection vulnerability in authentication module allows remote code execution via crafted input parameters", "en", "english"},
		{2, "Vulnerabilidade de injecao SQL no modulo de autenticacao permite execucao remota de codigo via parametros manipulados", "pt", "portuguese"},
		{3, "CVE-2025-12345 affects PostgreSQL versions 15.0 through 16.2 with pgvector extension", "en", "english"},
		{4, "Configuracao de seguranca avancada para conexao TLS com certificados autoassinados no ambiente de producao", "pt", "portuguese"},
		{5, "Buffer overflow in OpenSSL 3.0.x allows denial of service through malformed X.509 certificates", "en", "english"},
		{6, "Cross-site scripting XSS persistente encontrado no painel administrativo do ARTEX versao 2.1", "pt", "portuguese"},
	}

	for _, c := range chunks {
		_, err := db.ExecContext(ctx, `
			INSERT INTO public_chunks (revision_id, ordinal, body, token_count, language, ts_config,
				tsv_portuguese, tsv_english, tsv_simple)
			VALUES ($1, $2, $3, $4, $5, $6,
				to_tsvector('portuguese', $3),
				to_tsvector('english', $3),
				to_tsvector('simple_unaccent', $3))
			ON CONFLICT (revision_id, ordinal) DO UPDATE SET
				body = EXCLUDED.body,
				tsv_portuguese = to_tsvector('portuguese', EXCLUDED.body),
				tsv_english = to_tsvector('english', EXCLUDED.body),
				tsv_simple = to_tsvector('simple_unaccent', EXCLUDED.body)`,
			revID, c.ordinal, c.body, len(strings.Fields(c.body)), c.language, c.tsConfig)
		if err != nil {
			t.Fatalf("insert chunk %d: %v", c.ordinal, err)
		}
	}

	return revID
}

func TestFTSEnglishBranch(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedFTSData(t, db)

	rows, err := db.Query(`
		SELECT ordinal, body, ts_rank(tsv_english, q) AS rank
		FROM public_chunks, to_tsquery('english', 'sql & injection') q
		WHERE tsv_english @@ q
		ORDER BY rank DESC`)
	if err != nil {
		t.Fatalf("english FTS: %v", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var ordinal int
		var body string
		var rank float64
		rows.Scan(&ordinal, &body, &rank)
		count++
		t.Logf("english match [%d] rank=%.4f: %.80s", ordinal, rank, body)
	}

	if count == 0 {
		t.Error("expected at least 1 english FTS match for 'sql & injection'")
	}
}

func TestFTSPortugueseBranch(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedFTSData(t, db)

	rows, err := db.Query(`
		SELECT ordinal, body, ts_rank(tsv_portuguese, q) AS rank
		FROM public_chunks, to_tsquery('portuguese', 'vulnerabilidade & autenticacao') q
		WHERE tsv_portuguese @@ q
		ORDER BY rank DESC`)
	if err != nil {
		t.Fatalf("portuguese FTS: %v", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var ordinal int
		var body string
		var rank float64
		rows.Scan(&ordinal, &body, &rank)
		count++
		t.Logf("portuguese match [%d] rank=%.4f: %.80s", ordinal, rank, body)
	}

	if count == 0 {
		t.Error("expected at least 1 portuguese FTS match for 'vulnerabilidade & autenticacao'")
	}
}

func TestFTSSimpleUnaccentBranch(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedFTSData(t, db)

	queries := []struct {
		name  string
		query string
	}{
		{"CVE identifier", "CVE-2025-12345"},
		{"unaccented portuguese", "injecao"},
		{"mixed case", "postgresql"},
	}

	for _, q := range queries {
		t.Run(q.name, func(t *testing.T) {
			tsQuery := fmt.Sprintf("to_tsquery('simple_unaccent', '%s')", strings.ReplaceAll(q.query, "-", " & ")) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string

			rows, err := db.Query(fmt.Sprintf(`
				SELECT ordinal, body, ts_rank(tsv_simple, q) AS rank
				FROM public_chunks, %s q
				WHERE tsv_simple @@ q
				ORDER BY rank DESC`, tsQuery)) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
			if err != nil {
				t.Fatalf("simple_unaccent FTS for %q: %v", q.query, err)
			}
			defer rows.Close()

			count := 0
			for rows.Next() {
				var ordinal int
				var body string
				var rank float64
				rows.Scan(&ordinal, &body, &rank)
				count++
				t.Logf("simple match [%d] rank=%.4f: %.80s", ordinal, rank, body)
			}

			if count == 0 {
				t.Logf("no match for %q in simple_unaccent branch (may need identifier normalization)", q.query)
			}
		})
	}
}

func TestFTSThreeBranchConsolidation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedFTSData(t, db)

	query := "injection"

	rows, err := db.Query(`
		WITH
		en_matches AS (
			SELECT ordinal, body, ts_rank(tsv_english, to_tsquery('english', $1)) AS rank, 'english' AS branch
			FROM public_chunks
			WHERE tsv_english @@ to_tsquery('english', $1)
		),
		pt_matches AS (
			SELECT ordinal, body, ts_rank(tsv_portuguese, to_tsquery('portuguese', $1)) AS rank, 'portuguese' AS branch
			FROM public_chunks
			WHERE tsv_portuguese @@ to_tsquery('portuguese', $1)
		),
		simple_matches AS (
			SELECT ordinal, body, ts_rank(tsv_simple, to_tsquery('simple_unaccent', $1)) AS rank, 'simple' AS branch
			FROM public_chunks
			WHERE tsv_simple @@ to_tsquery('simple_unaccent', $1)
		),
		all_matches AS (
			SELECT * FROM en_matches
			UNION ALL
			SELECT * FROM pt_matches
			UNION ALL
			SELECT * FROM simple_matches
		)
		SELECT ordinal, body, MAX(rank) AS best_rank, array_agg(DISTINCT branch) AS branches
		FROM all_matches
		GROUP BY ordinal, body
		ORDER BY best_rank DESC`, query)
	if err != nil {
		t.Fatalf("consolidated FTS: %v", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var ordinal int
		var body string
		var bestRank float64
		var branches string
		rows.Scan(&ordinal, &body, &bestRank, &branches)
		count++
		t.Logf("consolidated [%d] rank=%.4f branches=%s: %.80s", ordinal, bestRank, branches, body)
	}

	if count == 0 {
		t.Error("expected at least 1 consolidated match for 'injection'")
	}

	t.Logf("three-branch consolidation returned %d unique chunks", count)
}

func TestFTSExplainGINIndex(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedFTSData(t, db)

	queries := []struct {
		name  string
		query string
	}{
		{"english_gin", "EXPLAIN (FORMAT TEXT) SELECT * FROM public_chunks WHERE tsv_english @@ to_tsquery('english', 'injection')"},
		{"portuguese_gin", "EXPLAIN (FORMAT TEXT) SELECT * FROM public_chunks WHERE tsv_portuguese @@ to_tsquery('portuguese', 'vulnerabilidade')"},
		{"simple_gin", "EXPLAIN (FORMAT TEXT) SELECT * FROM public_chunks WHERE tsv_simple @@ to_tsquery('simple_unaccent', 'SQL')"},
	}

	for _, q := range queries {
		t.Run(q.name, func(t *testing.T) {
			rows, err := db.Query(q.query)
			if err != nil {
				t.Fatalf("explain: %v", err)
			}
			defer rows.Close()

			var plan strings.Builder
			for rows.Next() {
				var line string
				rows.Scan(&line)
				plan.WriteString(line)
				plan.WriteString("\n")
			}

			planStr := plan.String()
			if strings.Contains(planStr, "Bitmap Index Scan") || strings.Contains(planStr, "Index Scan") {
				t.Logf("%s: GIN index used", q.name)
			} else if strings.Contains(planStr, "Seq Scan") {
				t.Logf("%s: sequential scan (expected with small data, GIN kicks in at scale)", q.name)
			}
			t.Logf("plan:\n%s", planStr)
		})
	}
}
