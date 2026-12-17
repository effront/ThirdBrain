package ingestion

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"

	"github.com/effront/ThirdBrain/internal/embeddings"
	"github.com/effront/ThirdBrain/internal/knowledge"
)

// IngestResult holds the outcome of ingesting a single file.
type IngestResult struct {
	Skipped bool
	Chunks  int
	Tokens  int
}

// IngestContent processes content for a document, returning stats about
// the operation. It strips YAML frontmatter before parsing if present.
// Returns Skipped=true when the content SHA-256 matches the current revision.
func (w *Worker) IngestContent(ctx context.Context, sourceID, canonicalKey, content string) (IngestResult, error) {
	_, body := ParseFrontmatter(content)

	contentHash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))

	doc, err := w.docStore.CreateOrGetDocument(ctx, sourceID, canonicalKey)
	if err != nil {
		return IngestResult{}, fmt.Errorf("ingestion: create/get document: %w", err)
	}

	if unchanged, checkErr := w.isContentUnchanged(ctx, doc, contentHash); checkErr == nil && unchanged {
		return IngestResult{Skipped: true}, nil
	}

	revision, err := w.docStore.PublishRevision(ctx, knowledge.PublishRevisionOpts{
		DocumentID:         doc.ID,
		SHA256:             contentHash,
		ParserVersion:      "v0.1.0",
		ExpectedGeneration: doc.Generation,
	})
	if err != nil {
		return IngestResult{}, fmt.Errorf("ingestion: publish revision: %w", err)
	}
	if revision == nil {
		return IngestResult{Skipped: true}, nil
	}

	sections := ParseMarkdown(body)
	chunks, err := ChunkSections(sections, w.chunkCfg)
	if err != nil {
		return IngestResult{}, fmt.Errorf("ingestion: chunk sections: %w", err)
	}

	totalTokens := w.sumTokens(chunks)

	if err := w.publishChunksAndEmbeddings(ctx, sourceID, doc.ID, revision.ID, chunks); err != nil {
		return IngestResult{}, err
	}

	slog.Info("ingestion: published",
		"document_id", doc.ID, "revision_id", revision.ID,
		"chunks", len(chunks), "tokens", totalTokens)

	return IngestResult{Chunks: len(chunks), Tokens: totalTokens}, nil
}

func (w *Worker) publishChunksAndEmbeddings(ctx context.Context, sourceID, docID, revisionID string, chunks []knowledge.Chunk) error {
	source, err := w.getSourceVisibility(ctx, sourceID)
	if err != nil {
		return fmt.Errorf("ingestion: get source: %w", err)
	}

	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Body
	}

	vecs := w.embedTexts(ctx, docID, texts)

	manifest := embeddings.DefaultManifest()
	for i, chunk := range chunks {
		chunkID, insertErr := w.insertChunk(ctx, source, revisionID, chunk, i)
		if insertErr != nil {
			return fmt.Errorf("ingestion: insert chunk %d: %w", i, insertErr)
		}
		if vecs != nil && i < len(vecs) {
			if embErr := w.insertEmbedding(ctx, source, chunkID, manifest, vecs[i]); embErr != nil {
				return fmt.Errorf("ingestion: insert embedding %d: %w", i, embErr)
			}
		}
	}
	return nil
}

func (w *Worker) embedTexts(ctx context.Context, docID string, texts []string) [][]float32 {
	if w.provider == nil {
		return nil
	}
	vecs, err := w.provider.Embed(ctx, texts)
	if err != nil {
		slog.Warn("ingestion: embedding failed, publishing lexical-only",
			"error", err, "document_id", docID)
		return nil
	}
	return vecs
}

func (w *Worker) sumTokens(chunks []knowledge.Chunk) int {
	total := 0
	for _, c := range chunks {
		total += c.TokenCount
	}
	return total
}

// isContentUnchanged checks if the document's current revision already
// has the given SHA-256 hash AND has chunks, meaning the content was
// fully processed. A revision without chunks indicates a prior failure
// after PublishRevision but before chunk insertion.
func (w *Worker) isContentUnchanged(ctx context.Context, doc *knowledge.Document, contentHash string) (bool, error) {
	if doc.CurrentRevisionID == nil {
		return false, nil
	}
	var existingSHA string
	var chunkCount int
	err := w.pool.QueryRow(ctx,
		`SELECT dr.sha256, COALESCE(
			(SELECT COUNT(*) FROM public_chunks WHERE revision_id = dr.id), 0)
		 FROM document_revisions dr WHERE dr.id = $1`,
		*doc.CurrentRevisionID,
	).Scan(&existingSHA, &chunkCount)
	if err != nil {
		return false, err
	}
	return existingSHA == contentHash && chunkCount > 0, nil
}
