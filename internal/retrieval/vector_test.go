package retrieval

import (
	"math"
	"strings"
	"testing"
)

func TestVectorEngine_QueryConstruction(t *testing.T) {
	t.Run("FormatVector empty slice", func(t *testing.T) {
		got := FormatVector(nil)
		if got != "[]" {
			t.Errorf("FormatVector(nil) = %q, want %q", got, "[]")
		}
	})

	t.Run("FormatVector single element", func(t *testing.T) {
		got := FormatVector([]float32{0.5})
		if got != "[0.5]" {
			t.Errorf("FormatVector([0.5]) = %q, want %q", got, "[0.5]")
		}
	})

	t.Run("FormatVector multiple elements", func(t *testing.T) {
		got := FormatVector([]float32{0.1, 0.2, 0.3})
		if got != "[0.1,0.2,0.3]" {
			t.Errorf("got %q, want %q", got, "[0.1,0.2,0.3]")
		}
	})

	t.Run("FormatVector negative values", func(t *testing.T) {
		got := FormatVector([]float32{-0.5, 1.0})
		if got != "[-0.5,1]" {
			t.Errorf("got %q, want %q", got, "[-0.5,1]")
		}
	})

	t.Run("FormatVector high-dimension vector", func(t *testing.T) {
		vec := make([]float32, 384)
		for i := range vec {
			vec[i] = float32(i) * 0.001
		}
		got := FormatVector(vec)
		if !strings.HasPrefix(got, "[") || !strings.HasSuffix(got, "]") {
			t.Errorf("vector string must be bracketed, got prefix %q", got[:20])
		}
		commas := strings.Count(got, ",")
		if commas != 383 {
			t.Errorf("384-dim vector needs 383 commas, got %d", commas)
		}
	})

	t.Run("public query casts vector parameter", func(t *testing.T) {
		if !strings.Contains(publicSearchSQL, "$1::vector") {
			t.Error("public query must cast $1 to ::vector")
		}
	})

	t.Run("private query casts vector parameter", func(t *testing.T) {
		if !strings.Contains(privateSearchSQL, "$1::vector") {
			t.Error("private query must cast $1 to ::vector")
		}
	})

	t.Run("public query joins full provenance chain", func(t *testing.T) {
		for _, join := range []string{
			"public_chunks pc ON pc.id = pe.chunk_id",
			"document_revisions dr ON dr.id = pc.revision_id",
			"documents d ON d.id = dr.document_id",
			"sources s ON s.id = d.source_id",
		} {
			if !strings.Contains(publicSearchSQL, join) {
				t.Errorf("public query missing join: %s", join)
			}
		}
	})

	t.Run("private query joins full provenance chain", func(t *testing.T) {
		for _, join := range []string{
			"private_chunks pc ON pc.id = pre.chunk_id",
			"document_revisions dr ON dr.id = pc.revision_id",
			"documents d ON d.id = dr.document_id",
			"sources s ON s.id = d.source_id",
		} {
			if !strings.Contains(privateSearchSQL, join) {
				t.Errorf("private query missing join: %s", join)
			}
		}
	})

	t.Run("private query filters by workspace", func(t *testing.T) {
		if !strings.Contains(privateSearchSQL, "workspace_id = $2") {
			t.Error("private query must filter by workspace_id")
		}
	})
}

func TestVectorEngine_ScoreConversion(t *testing.T) {
	tests := []struct {
		name     string
		distance float64
		want     float64
	}{
		{"identical vectors", 0.0, 1.0},
		{"orthogonal vectors", 1.0, 0.0},
		{"opposite vectors", 2.0, -1.0},
		{"partial similarity 0.3", 0.3, 0.7},
		{"partial similarity 0.75", 0.75, 0.25},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DistanceToScore(tc.distance)
			if math.Abs(got-tc.want) > 1e-10 {
				t.Errorf("DistanceToScore(%v) = %v, want %v", tc.distance, got, tc.want)
			}
		})
	}
}

func TestVectorEngine_ModelRevisionFilter(t *testing.T) {
	t.Run("public query filters by model_revision", func(t *testing.T) {
		if !strings.Contains(publicSearchSQL, "model_revision = $2") {
			t.Error("public query must filter by model_revision as $2")
		}
	})

	t.Run("private query filters by model_revision", func(t *testing.T) {
		if !strings.Contains(privateSearchSQL, "model_revision = $3") {
			t.Error("private query must filter by model_revision as $3")
		}
	})

	t.Run("both queries filter active embeddings only", func(t *testing.T) {
		if !strings.Contains(publicSearchSQL, "status = 'active'") {
			t.Error("public query must filter status = 'active'")
		}
		if !strings.Contains(privateSearchSQL, "status = 'active'") {
			t.Error("private query must filter status = 'active'")
		}
	})

	t.Run("queries use cosine distance operator", func(t *testing.T) {
		if !strings.Contains(publicSearchSQL, "<=>") {
			t.Error("public query must use <=> cosine distance operator")
		}
		if !strings.Contains(privateSearchSQL, "<=>") {
			t.Error("private query must use <=> cosine distance operator")
		}
	})
}
