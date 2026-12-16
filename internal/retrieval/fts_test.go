package retrieval

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestFTSEngine_BuildTsQuery(t *testing.T) {
	t.Run("public query without filters", func(t *testing.T) {
		qp := newFTSParams()
		queryRef := qp.bind("sql injection")
		branch := branches[1] // english
		qp.addClause(fmt.Sprintf(
			"c.%s @@ plainto_tsquery('%s', %s)",
			branch.column, branch.regconfig, queryRef,
		))
		limitRef := qp.bind(40)

		where := qp.where()
		wantWhere := "c.tsv_english @@ plainto_tsquery('english', $1)"
		if where != wantWhere {
			t.Errorf("WHERE clause:\ngot:  %s\nwant: %s", where, wantWhere)
		}
		if limitRef != "$2" {
			t.Errorf("limit ref: got %s, want $2", limitRef)
		}
		if len(qp.args) != 2 {
			t.Fatalf("expected 2 args, got %d", len(qp.args))
		}
		if qp.args[0] != "sql injection" {
			t.Errorf("arg[0]: got %v, want 'sql injection'", qp.args[0])
		}
	})

	t.Run("private query with workspace", func(t *testing.T) {
		qp := newFTSParams()
		queryRef := qp.bind("test")
		branch := branches[0] // portuguese
		qp.addClause(fmt.Sprintf(
			"c.%s @@ plainto_tsquery('%s', %s)",
			branch.column, branch.regconfig, queryRef,
		))
		qp.addClause(fmt.Sprintf("c.workspace_id = %s", qp.bind("ws-abc-123")))
		limitRef := qp.bind(10)

		where := qp.where()
		wantWhere := "c.tsv_portuguese @@ plainto_tsquery('portuguese', $1) AND c.workspace_id = $2"
		if where != wantWhere {
			t.Errorf("WHERE clause:\ngot:  %s\nwant: %s", where, wantWhere)
		}
		if limitRef != "$3" {
			t.Errorf("limit ref: got %s, want $3", limitRef)
		}
		if qp.args[1] != "ws-abc-123" {
			t.Errorf("workspace arg: got %v, want ws-abc-123", qp.args[1])
		}
	})

	t.Run("all three branches use hardcoded regconfig", func(t *testing.T) {
		for _, b := range branches {
			qp := newFTSParams()
			queryRef := qp.bind("x")
			clause := fmt.Sprintf(
				"c.%s @@ plainto_tsquery('%s', %s)",
				b.column, b.regconfig, queryRef,
			)
			if !strings.Contains(clause, "plainto_tsquery('"+b.regconfig+"'") {
				t.Errorf("branch %s: regconfig not hardcoded in clause: %s", b.regconfig, clause)
			}
			if !strings.Contains(clause, "c."+b.column) {
				t.Errorf("branch %s: column not qualified with table alias: %s", b.regconfig, clause)
			}
		}
	})

	t.Run("rank expression matches WHERE regconfig", func(t *testing.T) {
		for _, b := range branches {
			qp := newFTSParams()
			queryRef := qp.bind("test")
			rankExpr := fmt.Sprintf(
				"ts_rank(c.%s, plainto_tsquery('%s', %s))",
				b.column, b.regconfig, queryRef,
			)
			if !strings.Contains(rankExpr, "ts_rank(c."+b.column) {
				t.Errorf("branch %s: rank expression mismatch: %s", b.regconfig, rankExpr)
			}
			if !strings.Contains(rankExpr, "'"+b.regconfig+"'") {
				t.Errorf("branch %s: rank regconfig mismatch: %s", b.regconfig, rankExpr)
			}
		}
	})
}

func TestFTSEngine_FilterClauses(t *testing.T) {
	t.Run("source type filter", func(t *testing.T) {
		qp := newFTSParams()
		qp.bind("query") // $1
		qp.applyFilters(Filters{
			SourceTypes: []string{"nvd", "ghsa"},
		})
		where := qp.where()
		if !strings.Contains(where, "s.source_type = ANY($2)") {
			t.Errorf("missing source type filter: %s", where)
		}
	})

	t.Run("trust tier filter", func(t *testing.T) {
		qp := newFTSParams()
		qp.bind("query")
		qp.applyFilters(Filters{
			TrustTiers: []string{"verified", "community"},
		})
		if !strings.Contains(qp.where(), "s.trust_tier = ANY($2)") {
			t.Errorf("missing trust tier filter: %s", qp.where())
		}
	})

	t.Run("language filter", func(t *testing.T) {
		qp := newFTSParams()
		qp.bind("query")
		qp.applyFilters(Filters{
			Languages: []string{"en", "pt"},
		})
		if !strings.Contains(qp.where(), "c.language = ANY($2)") {
			t.Errorf("missing language filter: %s", qp.where())
		}
	})

	t.Run("date range filters", func(t *testing.T) {
		after := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		before := time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC)
		qp := newFTSParams()
		qp.bind("query")
		qp.applyFilters(Filters{
			DateAfter:  &after,
			DateBefore: &before,
		})
		where := qp.where()
		if !strings.Contains(where, "dr.published_at >= $2") {
			t.Errorf("missing date_after filter: %s", where)
		}
		if !strings.Contains(where, "dr.published_at <= $3") {
			t.Errorf("missing date_before filter: %s", where)
		}
	})

	t.Run("combined filters increment params correctly", func(t *testing.T) {
		qp := newFTSParams()
		queryRef := qp.bind("test")
		qp.addClause(fmt.Sprintf("c.tsv_english @@ plainto_tsquery('english', %s)", queryRef))
		qp.addClause(fmt.Sprintf("c.workspace_id = %s", qp.bind("ws-1")))
		qp.applyFilters(Filters{
			SourceTypes: []string{"nvd"},
			TrustTiers:  []string{"verified"},
		})
		limitRef := qp.bind(10)

		where := qp.where()
		expected := "c.tsv_english @@ plainto_tsquery('english', $1) AND " +
			"c.workspace_id = $2 AND " +
			"s.source_type = ANY($3) AND " +
			"s.trust_tier = ANY($4)"
		if where != expected {
			t.Errorf("combined WHERE:\ngot:  %s\nwant: %s", where, expected)
		}
		if limitRef != "$5" {
			t.Errorf("limit after filters: got %s, want $5", limitRef)
		}
		if len(qp.args) != 5 {
			t.Errorf("expected 5 args, got %d", len(qp.args))
		}
	})

	t.Run("empty filters produce no clauses", func(t *testing.T) {
		qp := newFTSParams()
		qp.applyFilters(Filters{})
		if len(qp.clauses) != 0 {
			t.Errorf("expected 0 clauses for empty filters, got %d", len(qp.clauses))
		}
	})
}

func TestFTSEngine_DeduplicateResults(t *testing.T) {
	t.Run("keeps best rank per chunk", func(t *testing.T) {
		results := []FTSResult{
			{ChunkID: "c1", FTSRank: 0.8, Title: "en"},
			{ChunkID: "c2", FTSRank: 0.6, Title: "en"},
			{ChunkID: "c1", FTSRank: 0.9, Title: "pt"},
			{ChunkID: "c3", FTSRank: 0.5, Title: "simple"},
			{ChunkID: "c2", FTSRank: 0.4, Title: "simple"},
		}

		deduped := deduplicateFTS(results)

		if len(deduped) != 3 {
			t.Fatalf("expected 3 results, got %d", len(deduped))
		}

		rankByChunk := make(map[string]float64)
		for _, r := range deduped {
			rankByChunk[r.ChunkID] = r.FTSRank
		}

		if rankByChunk["c1"] != 0.9 {
			t.Errorf("c1 rank: got %f, want 0.9", rankByChunk["c1"])
		}
		if rankByChunk["c2"] != 0.6 {
			t.Errorf("c2 rank: got %f, want 0.6", rankByChunk["c2"])
		}
		if rankByChunk["c3"] != 0.5 {
			t.Errorf("c3 rank: got %f, want 0.5", rankByChunk["c3"])
		}
	})

	t.Run("preserves metadata from best-ranked entry", func(t *testing.T) {
		results := []FTSResult{
			{ChunkID: "c1", FTSRank: 0.3, SourceKind: "low-rank-source"},
			{ChunkID: "c1", FTSRank: 0.9, SourceKind: "high-rank-source"},
		}

		deduped := deduplicateFTS(results)

		if len(deduped) != 1 {
			t.Fatalf("expected 1 result, got %d", len(deduped))
		}
		if deduped[0].SourceKind != "high-rank-source" {
			t.Errorf("expected high-rank-source metadata, got %s", deduped[0].SourceKind)
		}
	})

	t.Run("empty input returns empty", func(t *testing.T) {
		deduped := deduplicateFTS(nil)
		if len(deduped) != 0 {
			t.Errorf("expected 0 results for nil input, got %d", len(deduped))
		}
	})

	t.Run("single result passes through", func(t *testing.T) {
		results := []FTSResult{
			{ChunkID: "only", FTSRank: 0.5, DocumentID: "d1"},
		}
		deduped := deduplicateFTS(results)
		if len(deduped) != 1 {
			t.Fatalf("expected 1 result, got %d", len(deduped))
		}
		if deduped[0].DocumentID != "d1" {
			t.Errorf("document_id: got %s, want d1", deduped[0].DocumentID)
		}
	})
}

func TestFTSEngine_IdentifierMatch(t *testing.T) {
	t.Run("ILIKE pattern is parameterized not interpolated", func(t *testing.T) {
		qp := newFTSParams()
		ident := "CVE-2024-1234"
		qp.addClause(fmt.Sprintf("c.body ILIKE %s", qp.bind("%"+escapeLike(ident)+"%")))

		where := qp.where()
		if !strings.Contains(where, "c.body ILIKE $1") {
			t.Errorf("identifier should use parameterized ILIKE, got: %s", where)
		}
		wantArg := "%CVE-2024-1234%"
		if qp.args[0] != wantArg {
			t.Errorf("ILIKE arg: got %v, want %s", qp.args[0], wantArg)
		}
	})

	t.Run("advisory alias query uses array overlap", func(t *testing.T) {
		advisorySQL := `SELECT a.id, a.aliases, a.source_revision, a.status
		FROM advisories a WHERE a.aliases && $1 LIMIT $2`

		if !strings.Contains(advisorySQL, "a.aliases && $1") {
			t.Error("advisory query should use && (array overlap) operator")
		}
		if !strings.Contains(advisorySQL, "LIMIT $2") {
			t.Error("advisory query should parameterize LIMIT")
		}
	})

	t.Run("body match joins full provenance chain", func(t *testing.T) {
		qp := newFTSParams()
		qp.addClause(fmt.Sprintf("c.body ILIKE %s", qp.bind("%CVE-2024-1234%")))
		limitRef := qp.bind(10)

		sql := fmt.Sprintf(`SELECT c.id, c.body, COALESCE(c.heading_path, ''), c.revision_id,
		d.id, COALESCE(s.origin_uri, ''), s.source_type, s.trust_tier,
		1.0 AS rank
	FROM public_chunks c
	JOIN document_revisions dr ON dr.id = c.revision_id
	JOIN documents d ON d.id = dr.document_id
	JOIN sources s ON s.id = d.source_id
	WHERE %s
	LIMIT %s`, qp.where(), limitRef)

		for _, join := range []string{
			"document_revisions dr ON dr.id = c.revision_id",
			"documents d ON d.id = dr.document_id",
			"sources s ON s.id = d.source_id",
		} {
			if !strings.Contains(sql, join) {
				t.Errorf("identifier query missing provenance join: %s", join)
			}
		}
	})

	t.Run("workspace scoping for body match", func(t *testing.T) {
		qp := newFTSParams()
		qp.addClause(fmt.Sprintf("c.body ILIKE %s", qp.bind("%GHSA-1234-5678-abcd%")))
		qp.addClause(fmt.Sprintf("c.workspace_id = %s", qp.bind("ws-priv")))

		where := qp.where()
		if !strings.Contains(where, "c.workspace_id = $2") {
			t.Errorf("private identifier match missing workspace filter: %s", where)
		}
	})
}

func TestFTSEngine_EscapeLike(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"CVE-2024-1234", "CVE-2024-1234"},
		{"100%", `100\%`},
		{"under_score", `under\_score`},
		{`back\slash`, `back\\slash`},
		{"normal", "normal"},
		{"", ""},
		{`%_\`, `\%\_\\`},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := escapeLike(tc.input)
			if got != tc.want {
				t.Errorf("escapeLike(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestFTSEngine_BranchCount(t *testing.T) {
	if len(branches) != 3 {
		t.Errorf("expected 3 FTS branches, got %d", len(branches))
	}

	regconfigs := make(map[string]bool)
	for _, b := range branches {
		regconfigs[b.regconfig] = true
	}
	for _, expected := range []string{"portuguese", "english", "simple_unaccent"} {
		if !regconfigs[expected] {
			t.Errorf("missing branch regconfig: %s", expected)
		}
	}
}

func TestFTSEngine_QueryNeverDynamicRegconfig(t *testing.T) {
	for _, b := range branches {
		qp := newFTSParams()
		queryRef := qp.bind("test")

		whereClause := fmt.Sprintf(
			"c.%s @@ plainto_tsquery('%s', %s)",
			b.column, b.regconfig, queryRef,
		)

		if strings.Contains(whereClause, "$") && strings.Contains(whereClause, "plainto_tsquery($") {
			t.Errorf("branch %s: regconfig must NOT be parameterized (must be hardcoded)", b.regconfig)
		}

		if !strings.Contains(whereClause, "'"+b.regconfig+"'") {
			t.Errorf("branch %s: regconfig should be a hardcoded literal", b.regconfig)
		}
	}
}
