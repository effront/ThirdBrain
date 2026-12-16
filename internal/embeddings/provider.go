package embeddings

import "context"

// Manifest fixes every property of the embedding model per PRD ADR-004.
// Embeddings with different manifests are never compared.
type Manifest struct {
	ID             string `json:"id"`
	Revision       string `json:"revision"`
	License        string `json:"license"`
	Dimension      int    `json:"dimension"`
	Tokenizer      string `json:"tokenizer"`
	MaxSeqLength   int    `json:"max_seq_length"`
	Pooling        string `json:"pooling"`
	Normalization  string `json:"normalization"`
	DistanceMetric string `json:"distance_metric"`
	QueryPrefix    string `json:"query_prefix"`
	DocumentPrefix string `json:"document_prefix"`
}

// DefaultManifest returns the multilingual-e5-small manifest chosen as
// baseline in M0 ADR-004 (384 dimensions, 512 token window).
func DefaultManifest() Manifest {
	return Manifest{
		ID:             "intfloat/multilingual-e5-small",
		Revision:       "e4ce9877abf3edfe10b0d82785e83c24f0e8f52",
		License:        "MIT",
		Dimension:      384,
		Tokenizer:      "xlm-roberta",
		MaxSeqLength:   512,
		Pooling:        "mean",
		Normalization:  "L2",
		DistanceMetric: "cosine",
		QueryPrefix:    "query: ",
		DocumentPrefix: "passage: ",
	}
}

// ManifestRevision returns a compact identifier for grouping compatible
// embeddings: "model_id@dimension".
func (m Manifest) ManifestRevision() string {
	return m.ID + "@" + itoa(m.Dimension)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// Provider generates embeddings for text using a fixed model.
type Provider interface {
	// Embed returns one embedding vector per input text. The dimension of
	// each vector must equal ModelManifest().Dimension. Callers must not
	// pass texts exceeding MaxSeqLength tokens (quality check is upstream).
	Embed(ctx context.Context, texts []string) ([][]float32, error)

	// EmbedQuery applies the model's query prefix before embedding.
	EmbedQuery(ctx context.Context, query string) ([]float32, error)

	// ModelManifest returns the fixed manifest for this provider instance.
	ModelManifest() Manifest

	// Close releases resources held by the provider.
	Close() error
}
