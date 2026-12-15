package pgvector_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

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

type pgvectorInfo struct {
	Version      string            `json:"version"`
	DefaultType  string            `json:"default_type"`
	HalfvecAvail bool              `json:"halfvec_available"`
	GUCs         map[string]string `json:"gucs"`
}

func TestPgvectorVersion(t *testing.T) {
	db := testDB(t)
	defer db.Close()

	var version string
	err := db.QueryRow("SELECT extversion FROM pg_extension WHERE extname = 'vector'").Scan(&version)
	if err != nil {
		t.Fatalf("pgvector not installed: %v", err)
	}

	info := pgvectorInfo{
		Version: version,
		GUCs:    make(map[string]string),
	}

	var hvTest int
	err = db.QueryRow("SELECT 1 FROM pg_type WHERE typname = 'halfvec'").Scan(&hvTest)
	info.HalfvecAvail = err == nil

	gucs := []string{
		"ivfflat.probes",
		"hnsw.ef_search",
		"vector.hnsw_ef_search",
		"vector.ivfflat_probes",
	}
	for _, guc := range gucs {
		var val string
		err := db.QueryRow(fmt.Sprintf("SHOW %s", guc)).Scan(&val) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
		if err == nil {
			info.GUCs[guc] = val
		}
	}

	jsonInfo, _ := json.MarshalIndent(info, "", "  ")
	t.Logf("pgvector info:\n%s", string(jsonInfo))

	if strings.HasPrefix(version, "0.8") {
		t.Logf("pgvector 0.8.x detected - baseline version")
		info.DefaultType = "0.8.x"
	} else if strings.HasPrefix(version, "0.9") || strings.HasPrefix(version, "1.") {
		t.Logf("pgvector %s detected - newer version", version)
		info.DefaultType = version
	}
}

func randomVector(dim int) string {
	parts := make([]string, dim)
	for i := range parts {
		parts[i] = fmt.Sprintf("%.6f", rand.Float64()*2-1) // nosemgrep: go.lang.security.audit.crypto.math-rand
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func normalizeVector(v []float64) []float64 {
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	norm = math.Sqrt(norm)
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = x / norm
	}
	return out
}

func TestPgvectorCosineSearch(t *testing.T) {
	db := testDB(t)
	defer db.Close()

	ctx := context.Background()
	dim := 384

	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS m0_vector_test (
		id SERIAL PRIMARY KEY,
		label TEXT NOT NULL,
		embedding VECTOR(384)
	)`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}

	db.ExecContext(ctx, "TRUNCATE m0_vector_test")

	for i := 0; i < 100; i++ {
		label := fmt.Sprintf("doc-%03d", i)
		vec := randomVector(dim)
		_, err := db.ExecContext(ctx, "INSERT INTO m0_vector_test (label, embedding) VALUES ($1, $2::vector)", label, vec) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
		if err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	queryVec := randomVector(dim)

	// nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
	rows, err := db.QueryContext(ctx, `
		SELECT label, embedding <=> $1::vector AS distance
		FROM m0_vector_test
		ORDER BY embedding <=> $1::vector
		LIMIT 5`, queryVec)
	if err != nil {
		t.Fatalf("cosine search: %v", err)
	}
	defer rows.Close()

	count := 0
	var prevDist float64
	for rows.Next() {
		var label string
		var dist float64
		rows.Scan(&label, &dist)
		count++

		if dist < prevDist {
			t.Errorf("results not sorted: dist %.6f < prev %.6f", dist, prevDist)
		}
		prevDist = dist

		t.Logf("rank %d: %s distance=%.6f", count, label, dist)
	}

	if count != 5 {
		t.Errorf("expected 5 results, got %d", count)
	}
}

func TestPgvectorHNSWIndex(t *testing.T) {
	db := testDB(t)
	defer db.Close()

	ctx := context.Background()

	db.ExecContext(ctx, "DROP INDEX IF EXISTS idx_m0_vector_hnsw")
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS m0_vector_test (
		id SERIAL PRIMARY KEY,
		label TEXT NOT NULL,
		embedding VECTOR(384)
	)`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}

	var rowCount int
	db.QueryRow("SELECT count(*) FROM m0_vector_test").Scan(&rowCount)
	if rowCount < 10 {
		for i := 0; i < 100; i++ {
			vec := randomVector(384)
			// nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
			db.ExecContext(ctx, "INSERT INTO m0_vector_test (label, embedding) VALUES ($1, $2::vector)",
				fmt.Sprintf("doc-%03d", i), vec)
		}
	}

	start := time.Now()
	_, err = db.ExecContext(ctx,
		"CREATE INDEX idx_m0_vector_hnsw ON m0_vector_test USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 200)")
	buildTime := time.Since(start)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			t.Log("HNSW index already exists")
		} else {
			t.Fatalf("create HNSW: %v", err)
		}
	} else {
		t.Logf("HNSW index built in %v (100 vectors, 384d, m=16, ef_construction=200)", buildTime)
	}

	queryVec := randomVector(384)

	rows, err := db.QueryContext(ctx, "EXPLAIN (FORMAT TEXT) SELECT label FROM m0_vector_test ORDER BY embedding <=> $1::vector LIMIT 5", queryVec) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()

	var plan strings.Builder
	for rows.Next() {
		var line string
		rows.Scan(&line)
		plan.WriteString(line + "\n")
	}

	planStr := plan.String()
	if strings.Contains(planStr, "hnsw") || strings.Contains(planStr, "Index Scan") {
		t.Log("HNSW index used in query plan")
	} else {
		t.Logf("HNSW index not used (expected with small dataset):\n%s", planStr)
	}
}

func TestPgvectorExactVsANN(t *testing.T) {
	db := testDB(t)
	defer db.Close()

	ctx := context.Background()

	var rowCount int
	db.QueryRow("SELECT count(*) FROM m0_vector_test").Scan(&rowCount)
	if rowCount < 10 {
		t.Skip("skip: need seeded m0_vector_test (run TestPgvectorCosineSearch first)")
	}

	queryVec := randomVector(384)

	// nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
	exactRows, err := db.QueryContext(ctx, `
		SET LOCAL hnsw.ef_search = 400;
		SELECT label, embedding <=> $1::vector AS distance
		FROM m0_vector_test
		ORDER BY embedding <=> $1::vector
		LIMIT 8`, queryVec)
	if err != nil {
		db.ExecContext(ctx, "SET hnsw.ef_search = 400")
		// nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
		exactRows, err = db.QueryContext(ctx, `
			SELECT label, embedding <=> $1::vector AS distance
			FROM m0_vector_test
			ORDER BY embedding <=> $1::vector
			LIMIT 8`, queryVec)
		if err != nil {
			t.Fatalf("exact search: %v", err)
		}
	}
	defer exactRows.Close()

	var exactLabels []string
	for exactRows.Next() {
		var label string
		var dist float64
		exactRows.Scan(&label, &dist)
		exactLabels = append(exactLabels, label)
	}

	t.Logf("exact top-8: %v", exactLabels)
	t.Logf("ANN Recall@8 measurement needs HNSW index with ef_search tuning - full comparison in benchmark stage 2")
}

func TestPgvectorHalfvec(t *testing.T) {
	db := testDB(t)
	defer db.Close()

	ctx := context.Background()

	var hasHalfvec bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_type WHERE typname = 'halfvec')").Scan(&hasHalfvec)
	if err != nil {
		t.Fatalf("check halfvec: %v", err)
	}

	if !hasHalfvec {
		t.Log("halfvec type not available in this pgvector version")
		return
	}

	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS m0_halfvec_test (
		id SERIAL PRIMARY KEY,
		embedding HALFVEC(384)
	)`)
	if err != nil {
		t.Fatalf("create halfvec table: %v", err)
	}

	vec := randomVector(384)
	_, err = db.ExecContext(ctx, "INSERT INTO m0_halfvec_test (embedding) VALUES ($1::halfvec)", vec) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
	if err != nil {
		t.Fatalf("insert halfvec: %v", err)
	}

	t.Log("halfvec (float16) storage available - halves vector storage footprint")

	db.ExecContext(ctx, "DROP TABLE IF EXISTS m0_halfvec_test")
}
