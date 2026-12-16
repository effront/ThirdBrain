package embeddings

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"math"
)

// MockProvider produces deterministic embeddings derived from SHA-256 of the
// input text. It uses the DefaultManifest and is intended for unit and
// integration tests only - not for production quality evaluation.
type MockProvider struct {
	manifest Manifest
}

// NewMockProvider returns a mock provider with the default manifest.
func NewMockProvider() *MockProvider {
	return &MockProvider{manifest: DefaultManifest()}
}

func (m *MockProvider) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	result := make([][]float32, len(texts))
	for i, t := range texts {
		result[i] = deterministicVector(m.manifest.DocumentPrefix+t, m.manifest.Dimension)
	}
	return result, nil
}

func (m *MockProvider) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	return deterministicVector(m.manifest.QueryPrefix+query, m.manifest.Dimension), nil
}

func (m *MockProvider) ModelManifest() Manifest { return m.manifest }
func (m *MockProvider) Close() error            { return nil }

// deterministicVector generates a unit-length float32 vector from the SHA-256
// of the input. The hash is expanded by re-hashing to fill the requested
// dimension, then L2-normalized.
func deterministicVector(input string, dim int) []float32 {
	vec := make([]float32, dim)
	hash := sha256.Sum256([]byte(input))
	seed := hash[:]

	for i := 0; i < dim; i++ {
		idx := (i * 4) % len(seed)
		if idx+4 > len(seed) {
			next := sha256.Sum256(seed)
			seed = next[:]
			idx = 0
		}
		bits := binary.LittleEndian.Uint32(seed[idx : idx+4])
		vec[i] = float32(bits)/float32(math.MaxUint32)*2 - 1
	}

	var norm float64
	for _, v := range vec {
		norm += float64(v) * float64(v)
	}
	norm = math.Sqrt(norm)
	if norm > 0 {
		for i := range vec {
			vec[i] = float32(float64(vec[i]) / norm)
		}
	}
	return vec
}
