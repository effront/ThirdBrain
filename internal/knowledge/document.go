package knowledge

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrDocumentNotFound   = errors.New("knowledge: document not found")
	ErrDocumentTombstoned = errors.New("knowledge: document is tombstoned")
	ErrGenerationMismatch = errors.New("knowledge: generation mismatch")
)

type DocumentStore struct {
	pool *pgxpool.Pool
}

func NewDocumentStore(pool *pgxpool.Pool) *DocumentStore {
	return &DocumentStore{pool: pool}
}

type PublishRevisionOpts struct {
	DocumentID         string
	SHA256             string
	LicenseSnapshot    string
	RawObjectKey       string
	ParserVersion      string
	ExpectedGeneration int64
}

func (s *DocumentStore) CreateOrGetDocument(ctx context.Context, sourceID, canonicalKey string) (*Document, error) {
	var doc Document
	err := s.pool.QueryRow(ctx,
		`INSERT INTO documents (source_id, canonical_key)
		 VALUES ($1, $2)
		 ON CONFLICT (source_id, canonical_key) DO NOTHING
		 RETURNING id, source_id, canonical_key, current_revision_id,
		           generation, status, deleted_at, created_at, updated_at`,
		sourceID, canonicalKey,
	).Scan(
		&doc.ID, &doc.SourceID, &doc.CanonicalKey, &doc.CurrentRevisionID,
		&doc.Generation, &doc.Status, &doc.DeletedAt, &doc.CreatedAt, &doc.UpdatedAt,
	)
	if err == nil {
		return &doc, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	err = s.pool.QueryRow(ctx,
		`SELECT id, source_id, canonical_key, current_revision_id,
		        generation, status, deleted_at, created_at, updated_at
		 FROM documents
		 WHERE source_id = $1 AND canonical_key = $2`,
		sourceID, canonicalKey,
	).Scan(
		&doc.ID, &doc.SourceID, &doc.CanonicalKey, &doc.CurrentRevisionID,
		&doc.Generation, &doc.Status, &doc.DeletedAt, &doc.CreatedAt, &doc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *DocumentStore) GetDocument(ctx context.Context, id string) (*Document, error) {
	var doc Document
	err := s.pool.QueryRow(ctx,
		`SELECT id, source_id, canonical_key, current_revision_id,
		        generation, status, deleted_at, created_at, updated_at
		 FROM documents WHERE id = $1`,
		id,
	).Scan(
		&doc.ID, &doc.SourceID, &doc.CanonicalKey, &doc.CurrentRevisionID,
		&doc.Generation, &doc.Status, &doc.DeletedAt, &doc.CreatedAt, &doc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDocumentNotFound
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *DocumentStore) GetDocumentForUpdate(ctx context.Context, tx pgx.Tx, id string) (*Document, error) {
	var doc Document
	err := tx.QueryRow(ctx,
		`SELECT id, source_id, canonical_key, current_revision_id,
		        generation, status, deleted_at, created_at, updated_at
		 FROM documents WHERE id = $1 FOR UPDATE`,
		id,
	).Scan(
		&doc.ID, &doc.SourceID, &doc.CanonicalKey, &doc.CurrentRevisionID,
		&doc.Generation, &doc.Status, &doc.DeletedAt, &doc.CreatedAt, &doc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrDocumentNotFound
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *DocumentStore) TombstoneDocument(ctx context.Context, id string, actorID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	doc, err := s.GetDocumentForUpdate(ctx, tx, id)
	if err != nil {
		return err
	}
	if doc.Status == "tombstoned" {
		return ErrDocumentTombstoned
	}

	now := time.Now()
	_, err = tx.Exec(ctx,
		`UPDATE documents
		 SET status = 'tombstoned', deleted_at = $1,
		     generation = generation + 1, updated_at = $1
		 WHERE id = $2`,
		now, id,
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, action, actor_id, effective_at)
		 VALUES ('document', $1, 'tombstone', $2, $3)`,
		id, actorID, now,
	)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (s *DocumentStore) PublishRevision(ctx context.Context, opts PublishRevisionOpts) (*DocumentRevision, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	doc, err := s.GetDocumentForUpdate(ctx, tx, opts.DocumentID)
	if err != nil {
		return nil, err
	}
	if doc.Status == "tombstoned" {
		return nil, ErrDocumentTombstoned
	}
	if doc.Generation != opts.ExpectedGeneration {
		return nil, ErrGenerationMismatch
	}

	var existing DocumentRevision
	err = tx.QueryRow(ctx,
		`SELECT id, document_id, sha256, fetched_at, published_at,
		        license_snapshot, raw_object_key, parser_version, status, created_at
		 FROM document_revisions
		 WHERE document_id = $1 AND sha256 = $2 AND status = 'published'`,
		opts.DocumentID, opts.SHA256,
	).Scan(
		&existing.ID, &existing.DocumentID, &existing.SHA256,
		&existing.FetchedAt, &existing.PublishedAt, &existing.LicenseSnapshot,
		&existing.RawObjectKey, &existing.ParserVersion, &existing.Status,
		&existing.CreatedAt,
	)
	if err == nil {
		return &existing, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	now := time.Now()
	var rev DocumentRevision
	err = tx.QueryRow(ctx,
		`INSERT INTO document_revisions
		     (document_id, sha256, license_snapshot, raw_object_key,
		      parser_version, status, published_at, fetched_at)
		 VALUES ($1, $2, $3, $4, $5, 'published', $6, $6)
		 RETURNING id, document_id, sha256, fetched_at, published_at,
		           license_snapshot, raw_object_key, parser_version, status, created_at`,
		opts.DocumentID, opts.SHA256, opts.LicenseSnapshot,
		opts.RawObjectKey, opts.ParserVersion, now,
	).Scan(
		&rev.ID, &rev.DocumentID, &rev.SHA256, &rev.FetchedAt,
		&rev.PublishedAt, &rev.LicenseSnapshot, &rev.RawObjectKey,
		&rev.ParserVersion, &rev.Status, &rev.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx,
		`UPDATE documents
		 SET current_revision_id = $1, generation = generation + 1, updated_at = $2
		 WHERE id = $3`,
		rev.ID, now, opts.DocumentID,
	)
	if err != nil {
		return nil, err
	}

	return &rev, tx.Commit(ctx)
}
