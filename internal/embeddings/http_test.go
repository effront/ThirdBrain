package embeddings

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPProvider_Embed_Success(t *testing.T) {
	manifest := DefaultManifest()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/embed" {
			t.Errorf("expected /embed, got %s", r.URL.Path)
		}

		var req embedRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Prefix != manifest.DocumentPrefix {
			t.Errorf("expected prefix %q, got %q", manifest.DocumentPrefix, req.Prefix)
		}
		if len(req.Texts) != 2 {
			t.Fatalf("expected 2 texts, got %d", len(req.Texts))
		}

		vecs := make([][]float32, len(req.Texts))
		for i := range vecs {
			vecs[i] = make([]float32, manifest.Dimension)
			for j := range vecs[i] {
				vecs[i][j] = float32(i) * 0.01
			}
		}
		resp := embedResponse{Embeddings: vecs}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p, err := NewHTTPProvider(srv.URL, manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	vecs, err := p.Embed(context.Background(), []string{"hello", "world"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 2 {
		t.Fatalf("expected 2 vectors, got %d", len(vecs))
	}
	if len(vecs[0]) != manifest.Dimension {
		t.Fatalf("expected dimension %d, got %d", manifest.Dimension, len(vecs[0]))
	}
}

func TestHTTPProvider_Embed_DimensionMismatch(t *testing.T) {
	manifest := DefaultManifest()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := embedResponse{
			Embeddings: [][]float32{{0.1, 0.2, 0.3}},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p, err := NewHTTPProvider(srv.URL, manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	_, err = p.Embed(context.Background(), []string{"test"})
	if err == nil {
		t.Fatal("expected dimension mismatch error")
	}
}

func TestHTTPProvider_Embed_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))
	defer srv.Close()

	p, err := NewHTTPProvider(srv.URL, DefaultManifest())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	_, err = p.Embed(context.Background(), []string{"test"})
	if err == nil {
		t.Fatal("expected error on 500 response")
	}
}

func TestHTTPProvider_EmbedQuery_AppliesPrefix(t *testing.T) {
	manifest := DefaultManifest()
	var capturedPrefix string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req embedRequest
		json.Unmarshal(body, &req)
		capturedPrefix = req.Prefix

		vec := make([]float32, manifest.Dimension)
		resp := embedResponse{Embeddings: [][]float32{vec}}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p, err := NewHTTPProvider(srv.URL, manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	_, err = p.EmbedQuery(context.Background(), "search term")
	if err != nil {
		t.Fatal(err)
	}
	if capturedPrefix != manifest.QueryPrefix {
		t.Errorf("expected query prefix %q, got %q", manifest.QueryPrefix, capturedPrefix)
	}
}
