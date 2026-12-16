package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// HTTPProvider calls a sidecar embedding service over HTTP.
type HTTPProvider struct {
	baseURL  string
	manifest Manifest
	client   *http.Client
}

type embedRequest struct {
	Texts  []string `json:"texts"`
	Prefix string   `json:"prefix"`
}

type embedResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
}

func NewHTTPProvider(baseURL string, manifest Manifest) (*HTTPProvider, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("embeddings: baseURL must not be empty")
	}
	return &HTTPProvider{
		baseURL:  baseURL,
		manifest: manifest,
		client:   &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (h *HTTPProvider) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return h.embed(ctx, texts, h.manifest.DocumentPrefix)
}

func (h *HTTPProvider) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	vecs, err := h.embed(ctx, []string{query}, h.manifest.QueryPrefix)
	if err != nil {
		return nil, err
	}
	return vecs[0], nil
}

func (h *HTTPProvider) ModelManifest() Manifest { return h.manifest }

func (h *HTTPProvider) Close() error {
	h.client.CloseIdleConnections()
	return nil
}

func (h *HTTPProvider) embed(ctx context.Context, texts []string, prefix string) ([][]float32, error) {
	body, err := json.Marshal(embedRequest{Texts: texts, Prefix: prefix})
	if err != nil {
		return nil, fmt.Errorf("embeddings: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("embeddings: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embeddings: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("embeddings: server returned %d: %s", resp.StatusCode, string(respBody))
	}

	var result embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("embeddings: decode response: %w", err)
	}

	if len(result.Embeddings) != len(texts) {
		return nil, fmt.Errorf("embeddings: expected %d vectors, got %d", len(texts), len(result.Embeddings))
	}

	for i, vec := range result.Embeddings {
		if len(vec) != h.manifest.Dimension {
			return nil, fmt.Errorf("embeddings: vector %d has dimension %d, expected %d", i, len(vec), h.manifest.Dimension)
		}
	}

	return result.Embeddings, nil
}
