// Command thirdbrain-worker runs ingestion and CVE sync jobs for Third Brain Sec.
//
// Usage:
//
//	thirdbrain-worker [-config path] [-concurrency 2]
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/effront/ThirdBrain/adapters/cvelist"
	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/embeddings"
	"github.com/effront/ThirdBrain/internal/ingestion"
	"github.com/effront/ThirdBrain/internal/knowledge"
	"github.com/effront/ThirdBrain/internal/storage/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	configPath := flag.String("config", "", "Path to config file (YAML)")
	concurrency := flag.Int("concurrency", 0, "Override ingestion concurrency (0 = use config)")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	slog.Info("thirdbrain-worker starting")

	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(ctx, *configPath)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	if cfg.ResolvedDSN == "" {
		slog.Error("no DSN configured")
		os.Exit(1)
	}

	pool, err := postgres.NewPool(ctx, cfg.ResolvedDSN)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := postgres.CheckReady(ctx, pool, 3); err != nil {
		slog.Warn("migration check failed", "error", err)
	}

	embProvider := setupEmbeddingProvider()
	defer embProvider.Close()

	docStore := knowledge.NewDocumentStore(pool)

	workers := cfg.Ingestion.Concurrency
	if *concurrency > 0 {
		workers = *concurrency
	}
	if workers <= 0 {
		workers = 2
	}

	hostname, _ := os.Hostname()

	slog.Info("starting workers",
		"concurrency", workers,
		"max_attempts", cfg.Ingestion.MaxAttempts)

	var wg sync.WaitGroup

	for i := range workers {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			leaseOwner := hostname + "-" + itoa(workerID)
			w := ingestion.NewWorker(pool, docStore, embProvider, leaseOwner)
			runWorkerLoop(ctx, w, cfg.Ingestion.MaxAttempts)
		}(i)
	}

	// CVE sync goroutine
	wg.Add(1)
	go func() {
		defer wg.Done()
		runCVESyncLoop(ctx, pool)
	}()

	wg.Wait()
	slog.Info("thirdbrain-worker stopped")
}

func runWorkerLoop(ctx context.Context, w *ingestion.Worker, maxAttempts int) {
	const pollInterval = 5 * time.Second

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		job, err := w.ClaimJob(ctx)
		if err != nil {
			slog.Error("claim job failed", "error", err)
			sleepCtx(ctx, pollInterval)
			continue
		}
		if job == nil {
			sleepCtx(ctx, pollInterval)
			continue
		}

		slog.Info("processing job",
			"job_id", job.ID,
			"source_id", job.SourceID,
			"attempt", job.Attempts)

		if err := w.ProcessContent(ctx, job.SourceID, job.Cursor, ""); err != nil {
			slog.Error("job failed",
				"job_id", job.ID,
				"error", err)
			_ = w.FailJob(ctx, job.ID, job.LeaseGeneration, err.Error(), maxAttempts)
			continue
		}

		if err := w.CompleteJob(ctx, job.ID, job.LeaseGeneration, job.Cursor); err != nil {
			slog.Error("complete job failed",
				"job_id", job.ID,
				"error", err)
		}
	}
}

func runCVESyncLoop(ctx context.Context, pool *pgxpool.Pool) {
	const syncInterval = 6 * time.Hour

	cfg := cvelist.DefaultSyncConfig()
	if token := os.Getenv("THIRDBRAIN_GITHUB_TOKEN"); token != "" {
		cfg.Token = token
	}

	client := cvelist.NewClient(cfg)
	_ = client

	slog.Info("CVE sync loop started", "interval", syncInterval)

	ticker := time.NewTicker(syncInterval)
	defer ticker.Stop()

	syncOnce(ctx, client, pool)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			syncOnce(ctx, client, pool)
		}
	}
}

func syncOnce(ctx context.Context, client *cvelist.Client, pool *pgxpool.Pool) {
	slog.Info("starting CVE sync")

	store := cvelist.NewAdvisoryStore(pool)

	cursor, _ := store.GetSyncCursor(ctx, "cvelist")
	sinceCommit := ""
	if cursor != nil {
		sinceCommit = cursor.LastSHA
	}

	records, latestSHA, err := client.FetchDelta(ctx, sinceCommit)
	if err != nil {
		slog.Error("CVE sync fetch failed", "error", err)
		return
	}

	var upserted, errCount int
	for _, rec := range records {
		if err := store.UpsertAdvisory(ctx, rec); err != nil {
			slog.Warn("CVE upsert failed", "cve_id", rec.CVEID, "error", err)
			errCount++
			continue
		}
		upserted++
	}

	if latestSHA != "" && latestSHA != sinceCommit {
		if err := store.UpdateSyncCursor(ctx, "cvelist", latestSHA); err != nil {
			slog.Error("update sync cursor failed", "error", err)
		}
	}

	slog.Info("CVE sync completed",
		"fetched", len(records),
		"upserted", upserted,
		"errors", errCount,
		"latest_sha", latestSHA)
}

func setupEmbeddingProvider() embeddings.Provider {
	if url := os.Getenv("THIRDBRAIN_EMBEDDING_URL"); url != "" {
		p, err := embeddings.NewHTTPProvider(url, embeddings.DefaultManifest())
		if err != nil {
			slog.Warn("embedding HTTP provider failed, using mock", "error", err)
			return embeddings.NewMockProvider()
		}
		return p
	}
	return embeddings.NewMockProvider()
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func itoa(n int) string {
	buf := [20]byte{}
	i := len(buf)
	if n == 0 {
		return "0"
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
