package knowledge

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestStore(t *testing.T) (*DocumentStore, *pgxpool.Pool) {
	t.Helper()
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("skipping integration test: cannot connect to postgres: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping integration test: cannot ping postgres: %v", err)
	}

	return NewDocumentStore(pool), pool
}

func testDSN(t *testing.T) string {
	t.Helper()
	return "postgres://localhost:5432/thirdbrain_test?sslmode=disable"
}

func createTestSource(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO sources (source_type, trust_tier) VALUES ('test', 'unreviewed') RETURNING id`,
	).Scan(&id)
	if err != nil {
		t.Fatalf("create test source: %v", err)
	}
	return id
}

func TestCreateOrGetDocument_New(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	doc, err := store.CreateOrGetDocument(ctx, sourceID, "test/new-doc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.ID == "" {
		t.Fatal("expected non-empty document ID")
	}
	if doc.SourceID != sourceID {
		t.Errorf("source_id = %q, want %q", doc.SourceID, sourceID)
	}
	if doc.CanonicalKey != "test/new-doc" {
		t.Errorf("canonical_key = %q, want %q", doc.CanonicalKey, "test/new-doc")
	}
	if doc.Status != "active" {
		t.Errorf("status = %q, want %q", doc.Status, "active")
	}
	if doc.Generation != 1 {
		t.Errorf("generation = %d, want 1", doc.Generation)
	}
}

func TestCreateOrGetDocument_Existing(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	first, err := store.CreateOrGetDocument(ctx, sourceID, "test/existing-doc")
	if err != nil {
		t.Fatalf("first create: %v", err)
	}

	second, err := store.CreateOrGetDocument(ctx, sourceID, "test/existing-doc")
	if err != nil {
		t.Fatalf("second create: %v", err)
	}

	if first.ID != second.ID {
		t.Errorf("expected same ID, got %q and %q", first.ID, second.ID)
	}
}

func TestGetDocument(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	created, err := store.CreateOrGetDocument(ctx, sourceID, "test/get-doc")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	fetched, err := store.GetDocument(ctx, created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if fetched.ID != created.ID {
		t.Errorf("ID = %q, want %q", fetched.ID, created.ID)
	}
}

func TestGetDocument_NotFound(t *testing.T) {
	store, _ := setupTestStore(t)
	ctx := context.Background()

	_, err := store.GetDocument(ctx, "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, ErrDocumentNotFound) {
		t.Errorf("err = %v, want ErrDocumentNotFound", err)
	}
}

func TestPublishRevision_Success(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	doc, err := store.CreateOrGetDocument(ctx, sourceID, "test/publish-success")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	rev, err := store.PublishRevision(ctx, PublishRevisionOpts{
		DocumentID:         doc.ID,
		SHA256:             "abc123def456abc123def456abc123def456abc123def456abc123def456aabb",
		LicenseSnapshot:    "MIT",
		RawObjectKey:       "s3://bucket/key",
		ParserVersion:      "1.0.0",
		ExpectedGeneration: doc.Generation,
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if rev.ID == "" {
		t.Fatal("expected non-empty revision ID")
	}
	if rev.Status != "published" {
		t.Errorf("status = %q, want %q", rev.Status, "published")
	}
	if rev.PublishedAt == nil {
		t.Error("expected non-nil published_at")
	}

	updated, err := store.GetDocument(ctx, doc.ID)
	if err != nil {
		t.Fatalf("get after publish: %v", err)
	}
	if updated.CurrentRevisionID == nil || *updated.CurrentRevisionID != rev.ID {
		t.Errorf("current_revision_id = %v, want %q", updated.CurrentRevisionID, rev.ID)
	}
	if updated.Generation != doc.Generation+1 {
		t.Errorf("generation = %d, want %d", updated.Generation, doc.Generation+1)
	}
}

func TestPublishRevision_Dedup(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	doc, err := store.CreateOrGetDocument(ctx, sourceID, "test/publish-dedup")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	sha := "dedup123dedup123dedup123dedup123dedup123dedup123dedup123dedup1234"
	opts := PublishRevisionOpts{
		DocumentID:         doc.ID,
		SHA256:             sha,
		LicenseSnapshot:    "MIT",
		RawObjectKey:       "s3://bucket/dedup",
		ParserVersion:      "1.0.0",
		ExpectedGeneration: doc.Generation,
	}

	first, err := store.PublishRevision(ctx, opts)
	if err != nil {
		t.Fatalf("first publish: %v", err)
	}

	docAfter, err := store.GetDocument(ctx, doc.ID)
	if err != nil {
		t.Fatalf("get after first publish: %v", err)
	}
	opts.ExpectedGeneration = docAfter.Generation

	second, err := store.PublishRevision(ctx, opts)
	if err != nil {
		t.Fatalf("second publish: %v", err)
	}

	if first.ID != second.ID {
		t.Errorf("expected same revision ID on dedup, got %q and %q", first.ID, second.ID)
	}
}

func TestPublishRevision_Tombstoned(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	doc, err := store.CreateOrGetDocument(ctx, sourceID, "test/publish-tombstoned")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := store.TombstoneDocument(ctx, doc.ID, "actor-test"); err != nil {
		t.Fatalf("tombstone: %v", err)
	}

	_, err = store.PublishRevision(ctx, PublishRevisionOpts{
		DocumentID:         doc.ID,
		SHA256:             "tomb123tomb123tomb123tomb123tomb123tomb123tomb123tomb123tomb1234",
		ExpectedGeneration: doc.Generation + 1,
	})
	if !errors.Is(err, ErrDocumentTombstoned) {
		t.Errorf("err = %v, want ErrDocumentTombstoned", err)
	}
}

func TestPublishRevision_GenerationMismatch(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	doc, err := store.CreateOrGetDocument(ctx, sourceID, "test/publish-genmismatch")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err = store.PublishRevision(ctx, PublishRevisionOpts{
		DocumentID:         doc.ID,
		SHA256:             "gen123gen123gen123gen123gen123gen123gen123gen123gen123gen123gen1",
		ExpectedGeneration: 999,
	})
	if !errors.Is(err, ErrGenerationMismatch) {
		t.Errorf("err = %v, want ErrGenerationMismatch", err)
	}
}

func TestTombstoneDocument(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	doc, err := store.CreateOrGetDocument(ctx, sourceID, "test/tombstone-doc")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := store.TombstoneDocument(ctx, doc.ID, "actor-test"); err != nil {
		t.Fatalf("tombstone: %v", err)
	}

	updated, err := store.GetDocument(ctx, doc.ID)
	if err != nil {
		t.Fatalf("get after tombstone: %v", err)
	}
	if updated.Status != "tombstoned" {
		t.Errorf("status = %q, want %q", updated.Status, "tombstoned")
	}
	if updated.DeletedAt == nil {
		t.Error("expected non-nil deleted_at")
	}
	if updated.Generation != doc.Generation+1 {
		t.Errorf("generation = %d, want %d", updated.Generation, doc.Generation+1)
	}

	var count int
	err = pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM deletion_ledger
		 WHERE object_id = $1 AND object_kind = 'document' AND action = 'tombstone'`,
		doc.ID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count deletion_ledger: %v", err)
	}
	if count != 1 {
		t.Errorf("deletion_ledger entries = %d, want 1", count)
	}
}

func TestTombstoneDocument_AlreadyTombstoned(t *testing.T) {
	store, pool := setupTestStore(t)
	ctx := context.Background()
	sourceID := createTestSource(t, pool)

	doc, err := store.CreateOrGetDocument(ctx, sourceID, "test/tombstone-twice")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := store.TombstoneDocument(ctx, doc.ID, "actor-test"); err != nil {
		t.Fatalf("first tombstone: %v", err)
	}

	err = store.TombstoneDocument(ctx, doc.ID, "actor-test")
	if !errors.Is(err, ErrDocumentTombstoned) {
		t.Errorf("err = %v, want ErrDocumentTombstoned", err)
	}
}

// Suppress unused import warnings for integration test helpers.
var (
	_ = time.Now
	_ pgx.Tx
)
