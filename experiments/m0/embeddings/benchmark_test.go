package embeddings_test

import (
	"encoding/json"
	"os"
	"testing"
)

type ModelManifest struct {
	ID                  string   `json:"id"`
	HFRepo              string   `json:"hf_repo"`
	Revision            string   `json:"revision"`
	License             string   `json:"license"`
	Dimension           int      `json:"dimension"`
	Tokenizer           string   `json:"tokenizer"`
	MaxSeqLength        int      `json:"max_seq_length"`
	Pooling             string   `json:"pooling"`
	VectorNormalization string   `json:"vector_normalization"`
	DistanceMetric      string   `json:"distance_metric"`
	QueryPrefix         string   `json:"query_prefix"`
	DocumentPrefix      string   `json:"document_prefix"`
	Languages           []string `json:"languages"`
	ONNXAvailable       bool     `json:"onnx_available"`
	ParametersM         int      `json:"parameters_m"`
	EstimatedRAMMB      int      `json:"estimated_ram_mb"`
}

type Manifests struct {
	SchemaVersion string          `json:"schema_version"`
	Candidates    []ModelManifest `json:"candidates"`
}

func loadManifests(t *testing.T) Manifests {
	t.Helper()
	data, err := os.ReadFile("model_manifests.json")
	if err != nil {
		t.Fatalf("read manifests: %v", err)
	}
	var m Manifests
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse manifests: %v", err)
	}
	return m
}

func TestManifestCompleteness(t *testing.T) {
	m := loadManifests(t)

	if len(m.Candidates) != 3 {
		t.Fatalf("expected 3 candidates, got %d", len(m.Candidates))
	}

	required := map[string]bool{
		"multilingual-e5-small": false,
		"multilingual-e5-base":  false,
		"bge-m3":                false,
	}

	for _, c := range m.Candidates {
		if _, ok := required[c.ID]; ok {
			required[c.ID] = true
		}

		if c.ID == "" {
			t.Error("candidate with empty ID")
		}
		if c.Dimension <= 0 {
			t.Errorf("%s: invalid dimension %d", c.ID, c.Dimension)
		}
		if c.MaxSeqLength <= 0 {
			t.Errorf("%s: invalid max_seq_length %d", c.ID, c.MaxSeqLength)
		}
		if c.Tokenizer == "" {
			t.Errorf("%s: missing tokenizer", c.ID)
		}
		if c.Pooling == "" {
			t.Errorf("%s: missing pooling", c.ID)
		}
		if c.VectorNormalization == "" {
			t.Errorf("%s: missing vector_normalization", c.ID)
		}
		if c.DistanceMetric == "" {
			t.Errorf("%s: missing distance_metric", c.ID)
		}
		if !c.ONNXAvailable {
			t.Errorf("%s: ONNX not available (required for local inference)", c.ID)
		}
		if c.License == "" {
			t.Errorf("%s: missing license", c.ID)
		}

		hasPT := false
		hasEN := false
		for _, l := range c.Languages {
			if l == "pt" {
				hasPT = true
			}
			if l == "en" {
				hasEN = true
			}
		}
		if !hasPT || !hasEN {
			t.Errorf("%s: must support pt and en (multilingual requirement)", c.ID)
		}

		t.Logf("%s: %dd, %d max_seq, %s pooling, %s dist, %dM params, ~%dMB RAM",
			c.ID, c.Dimension, c.MaxSeqLength, c.Pooling, c.DistanceMetric,
			c.ParametersM, c.EstimatedRAMMB)
	}

	for id, found := range required {
		if !found {
			t.Errorf("missing required candidate: %s", id)
		}
	}
}

func TestManifestPrefixes(t *testing.T) {
	m := loadManifests(t)

	for _, c := range m.Candidates {
		switch c.ID {
		case "multilingual-e5-small", "multilingual-e5-base":
			if c.QueryPrefix != "query: " {
				t.Errorf("%s: expected query prefix 'query: ', got %q", c.ID, c.QueryPrefix)
			}
			if c.DocumentPrefix != "passage: " {
				t.Errorf("%s: expected document prefix 'passage: ', got %q", c.ID, c.DocumentPrefix)
			}
		case "bge-m3":
			if c.QueryPrefix != "" || c.DocumentPrefix != "" {
				t.Logf("%s: has prefixes (query=%q, doc=%q) - verify with model docs", c.ID, c.QueryPrefix, c.DocumentPrefix)
			}
		}
	}
}

func TestManifestVectorStorageEstimate(t *testing.T) {
	m := loadManifests(t)

	for _, c := range m.Candidates {
		bytesPerVector := c.Dimension * 4
		vectorsFor500k := 500_000
		storageGB := float64(bytesPerVector*vectorsFor500k) / (1024 * 1024 * 1024)

		t.Logf("%s: %dd x 500k chunks = %.2f GB raw vectors (float32), %.2f GB (halfvec float16)",
			c.ID, c.Dimension, storageGB, storageGB/2)

		if c.Dimension == 384 && storageGB > 1.0 {
			t.Errorf("%s: 384d x 500k should be < 1 GB, got %.2f GB", c.ID, storageGB)
		}
	}
}

func TestChunkSizeConstraints(t *testing.T) {
	m := loadManifests(t)

	for _, c := range m.Candidates {
		maxChunkTokens := c.MaxSeqLength - 62
		if maxChunkTokens > 450 {
			maxChunkTokens = 450
		}

		if maxChunkTokens < 250 {
			t.Errorf("%s: effective chunk size %d tokens below minimum 250", c.ID, maxChunkTokens)
		}

		t.Logf("%s: max_seq=%d, effective max chunk=%d tokens (after heading margin)",
			c.ID, c.MaxSeqLength, maxChunkTokens)
	}
}
