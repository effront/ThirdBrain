package ingestion

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"time"

	"github.com/effront/ThirdBrain/internal/embeddings"
	"github.com/effront/ThirdBrain/internal/knowledge"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Worker processes ingestion jobs: fetch, parse, chunk, embed, publish.
// PRD section 7.1: lease-based job claiming with SKIP LOCKED.
type Worker struct {
	pool       *pgxpool.Pool
	docStore   *knowledge.DocumentStore
	provider   embeddings.Provider
	chunkCfg   ChunkConfig
	leaseOwner string
}

// NewWorker creates an ingestion worker.
func NewWorker(pool *pgxpool.Pool, docStore *knowledge.DocumentStore, provider embeddings.Provider, leaseOwner string) *Worker {
	return &Worker{
		pool:       pool,
		docStore:   docStore,
		provider:   provider,
		chunkCfg:   DefaultChunkConfig(),
		leaseOwner: leaseOwner,
	}
}

// Job represents a pending ingestion job from the ingestion_jobs table.
type Job struct {
	ID              string
	SourceID        string
	Cursor          string
	LeaseGeneration int64
	Attempts        int
}

// ClaimJob acquires a pending job using SELECT ... FOR UPDATE SKIP LOCKED.
// Returns nil if no jobs are available.
func (w *Worker) ClaimJob(ctx context.Context) (*Job, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("ingestion: begin claim tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// codacy:ignore - parameterized query with $N placeholders
	query := `UPDATE ingestion_jobs SET
		lease_owner = $1,
		lease_generation = lease_generation + 1,
		lease_until = now() + interval '5 minutes',
		state = 'running',
		attempts = attempts + 1,
		updated_at = now()
		WHERE id = (
			SELECT id FROM ingestion_jobs
			WHERE state IN ('pending', 'retry')
			AND available_at <= now()
			ORDER BY available_at
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING id, source_id, cursor, lease_generation, attempts`

	var job Job
	err = tx.QueryRow(ctx, query, w.leaseOwner).Scan(
		&job.ID, &job.SourceID, &job.Cursor, &job.LeaseGeneration, &job.Attempts)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("ingestion: claim job: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("ingestion: commit claim: %w", err)
	}

	return &job, nil
}

// ProcessContent ingests raw content for a document within a source.
// It parses, chunks, embeds, and publishes atomically.
func (w *Worker) ProcessContent(ctx context.Context, sourceID, canonicalKey, content string) error {
	contentHash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))

	doc, err := w.docStore.CreateOrGetDocument(ctx, sourceID, canonicalKey)
	if err != nil {
		return fmt.Errorf("ingestion: create/get document: %w", err)
	}

	revision, err := w.docStore.PublishRevision(ctx, knowledge.PublishRevisionOpts{
		DocumentID:         doc.ID,
		SHA256:             contentHash,
		ParserVersion:      "v0.1.0",
		ExpectedGeneration: doc.Generation,
	})
	if err != nil {
		return fmt.Errorf("ingestion: publish revision: %w", err)
	}

	if revision == nil {
		slog.Info("ingestion: content unchanged, skipping",
			"document_id", doc.ID, "sha256", contentHash)
		return nil
	}

	sections := ParseMarkdown(content)
	chunks, err := ChunkSections(sections, w.chunkCfg)
	if err != nil {
		return fmt.Errorf("ingestion: chunk sections: %w", err)
	}

	source, err := w.getSourceVisibility(ctx, sourceID)
	if err != nil {
		return fmt.Errorf("ingestion: get source: %w", err)
	}

	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Body
	}

	var vecs [][]float32
	if w.provider != nil {
		vecs, err = w.provider.Embed(ctx, texts)
		if err != nil {
			slog.Warn("ingestion: embedding failed, publishing lexical-only",
				"error", err, "document_id", doc.ID)
		}
	}

	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ingestion: begin publish tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	manifest := embeddings.DefaultManifest()
	for i, chunk := range chunks {
		chunkID, err := w.insertChunk(ctx, source, revision.ID, chunk, i)
		if err != nil {
			return fmt.Errorf("ingestion: insert chunk %d: %w", i, err)
		}

		if vecs != nil && i < len(vecs) {
			if err := w.insertEmbedding(ctx, source, chunkID, manifest, vecs[i]); err != nil {
				return fmt.Errorf("ingestion: insert embedding %d: %w", i, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("ingestion: commit publish: %w", err)
	}

	slog.Info("ingestion: published",
		"document_id", doc.ID, "revision_id", revision.ID,
		"chunks", len(chunks), "embeddings", len(vecs))

	return nil
}

type sourceInfo struct {
	visibility  string
	workspaceID string
}

func (w *Worker) getSourceVisibility(ctx context.Context, sourceID string) (sourceInfo, error) {
	var visibility string
	var wsID *string
	err := w.pool.QueryRow(ctx,
		"SELECT visibility, workspace_id FROM sources WHERE id = $1", sourceID,
	).Scan(&visibility, &wsID)
	if err != nil {
		return sourceInfo{}, err
	}
	info := sourceInfo{visibility: visibility}
	if wsID != nil {
		info.workspaceID = *wsID
	}
	return info, nil
}

func (w *Worker) insertChunk(ctx context.Context, source sourceInfo, revisionID string, chunk knowledge.Chunk, ordinal int) (string, error) {
	lang := DetectLanguage(chunk.Body)
	tsConfig := LanguageToTsConfig(lang)

	var chunkID string
	if source.visibility == "public" {
		// codacy:ignore - parameterized query with $N placeholders
		err := w.pool.QueryRow(ctx, `INSERT INTO public_chunks
			(revision_id, ordinal, heading_path, body, token_count, language, ts_config,
			 tsv_portuguese, tsv_english, tsv_simple, classification)
			VALUES ($1, $2, $3, $4, $5, $6, $7,
				to_tsvector('portuguese', $4), to_tsvector('english', $4), to_tsvector('simple', $4), $8)
			RETURNING id`,
			revisionID, ordinal, chunk.HeadingPath, chunk.Body, chunk.TokenCount,
			lang, tsConfig, chunk.Classification,
		).Scan(&chunkID)
		if err != nil {
			return "", err
		}
	} else {
		// codacy:ignore - parameterized query with $N placeholders
		err := w.pool.QueryRow(ctx, `INSERT INTO private_chunks
			(workspace_id, revision_id, ordinal, heading_path, body, token_count, language, ts_config,
			 tsv_portuguese, tsv_english, tsv_simple, classification)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8,
				to_tsvector('portuguese', $5), to_tsvector('english', $5), to_tsvector('simple', $5), $9)
			RETURNING id`,
			source.workspaceID, revisionID, ordinal, chunk.HeadingPath, chunk.Body,
			chunk.TokenCount, lang, tsConfig, chunk.Classification,
		).Scan(&chunkID)
		if err != nil {
			return "", err
		}
	}
	return chunkID, nil
}

func (w *Worker) insertEmbedding(ctx context.Context, source sourceInfo, chunkID string, manifest embeddings.Manifest, vec []float32) error {
	vecStr := vectorToString(vec)
	modelRev := manifest.ManifestRevision()

	if source.visibility == "public" {
		// codacy:ignore - parameterized query with $N placeholders
		_, err := w.pool.Exec(ctx, `INSERT INTO public_embeddings
			(chunk_id, model_revision, vector_dimension, embedding, status)
			VALUES ($1, $2, $3, $4::vector, 'active')
			ON CONFLICT (chunk_id, model_revision) DO UPDATE SET embedding = EXCLUDED.embedding`,
			chunkID, modelRev, manifest.Dimension, vecStr,
		)
		return err
	}

	// codacy:ignore - parameterized query with $N placeholders
	_, err := w.pool.Exec(ctx, `INSERT INTO private_embeddings
		(chunk_id, workspace_id, model_revision, vector_dimension, embedding, status)
		VALUES ($1, $2, $3, $4, $5::vector, 'active')
		ON CONFLICT (chunk_id, model_revision) DO UPDATE SET embedding = EXCLUDED.embedding`,
		chunkID, source.workspaceID, modelRev, manifest.Dimension, vecStr,
	)
	return err
}

func vectorToString(vec []float32) string {
	buf := make([]byte, 0, len(vec)*10+2)
	buf = append(buf, '[')
	for i, v := range vec {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, []byte(fmt.Sprintf("%g", v))...)
	}
	buf = append(buf, ']')
	return string(buf)
}

// CompleteJob marks a job as completed with the given cursor.
func (w *Worker) CompleteJob(ctx context.Context, jobID string, leaseGen int64, cursor string) error {
	// codacy:ignore - parameterized query with $N placeholders
	tag, err := w.pool.Exec(ctx, `UPDATE ingestion_jobs
		SET state = 'completed', cursor = $1, updated_at = now()
		WHERE id = $2 AND lease_owner = $3 AND lease_generation = $4`,
		cursor, jobID, w.leaseOwner, leaseGen)
	if err != nil {
		return fmt.Errorf("ingestion: complete job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("ingestion: job %s lease expired or stolen", jobID)
	}
	return nil
}

// FailJob marks a job as failed and schedules retry with exponential backoff.
func (w *Worker) FailJob(ctx context.Context, jobID string, leaseGen int64, errCode string, maxAttempts int) error {
	attempts := w.getAttempts(ctx, jobID)
	shift := attempts
	if shift > 10 {
		shift = 10
	}
	backoff := time.Duration(1<<shift) * time.Second

	// codacy:ignore - parameterized query with $N placeholders
	_, err := w.pool.Exec(ctx, `UPDATE ingestion_jobs
		SET state = CASE WHEN attempts >= $1 THEN 'dead' ELSE 'retry' END,
			last_error_code = $2,
			available_at = now() + $3::interval,
			updated_at = now()
		WHERE id = $4 AND lease_owner = $5 AND lease_generation = $6`,
		maxAttempts, errCode, fmt.Sprintf("%d seconds", int(backoff.Seconds())),
		jobID, w.leaseOwner, leaseGen)
	return err
}

func (w *Worker) getAttempts(ctx context.Context, jobID string) int {
	var attempts int
	err := w.pool.QueryRow(ctx, "SELECT attempts FROM ingestion_jobs WHERE id = $1", jobID).Scan(&attempts)
	if err != nil {
		return 1
	}
	return attempts
}
