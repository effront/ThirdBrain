package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/embeddings"
	"github.com/effront/ThirdBrain/internal/ingestion"
	"github.com/effront/ThirdBrain/internal/knowledge"
)

type ingestFlags struct {
	sourceID    string
	extList     string
	csvPath     string
	dryRun      bool
	concurrency int
	targetPath  string
}

func parseIngestFlags(args []string) ingestFlags {
	flagSet := flag.NewFlagSet("ingest", flag.ExitOnError)
	sourceID := flagSet.String("source-id", "", "Source UUID (required)")
	extList := flagSet.String("ext", "md", "Comma-separated file extensions to process")
	csvPath := flagSet.String("csv", "", "Path to CSV file (HackerOne format) to ingest")
	dryRun := flagSet.Bool("dry-run", false, "List files without ingesting")
	concurrency := flagSet.Int("concurrency", 4, "Parallel ingestion goroutines")
	if err := flagSet.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *sourceID == "" {
		fmt.Fprintln(os.Stderr, "error: -source-id is required")
		os.Exit(1)
	}
	if *csvPath == "" && flagSet.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "error: path argument or -csv is required")
		fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl ingest -source-id <uuid> [flags] <path>")
		fmt.Fprintln(os.Stderr, "       thirdbrainctl ingest -source-id <uuid> -csv <file.csv>")
		os.Exit(1)
	}

	return ingestFlags{
		sourceID:    *sourceID,
		extList:     *extList,
		csvPath:     *csvPath,
		dryRun:      *dryRun,
		concurrency: *concurrency,
		targetPath:  flagSet.Arg(0),
	}
}

func runIngest(ctx context.Context, cfg *config.Config, args []string) {
	flags := parseIngestFlags(args)

	if flags.csvPath != "" {
		runCSVIngest(ctx, cfg, flags)
		return
	}

	extensions := parseExtensions(flags.extList)
	files, err := discoverFiles(flags.targetPath, extensions)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error discovering files: %v\n", err)
		os.Exit(1)
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "no matching files found")
		os.Exit(1)
	}

	basePath := resolveBasePath(flags.targetPath)

	if flags.dryRun {
		runDryRun(files, basePath)
		return
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	embProvider := setupIngestEmbeddingProvider()
	defer embProvider.Close()

	docStore := knowledge.NewDocumentStore(pool)
	worker := ingestion.NewWorker(pool, docStore, embProvider, "thirdbrainctl-ingest")

	runBatchIngest(ctx, worker, flags.sourceID, files, basePath, flags.concurrency)
}

func runCSVIngest(ctx context.Context, cfg *config.Config, flags ingestFlags) {
	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	embProvider := setupIngestEmbeddingProvider()
	defer embProvider.Close()

	docStore := knowledge.NewDocumentStore(pool)
	worker := ingestion.NewWorker(pool, docStore, embProvider, "thirdbrainctl-csv-ingest")

	result, err := ingestion.IngestCSV(ctx, worker, flags.sourceID, flags.csvPath, flags.dryRun)
	if err != nil {
		slog.Error("csv ingest", "error", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "\nCSV Done: %d records parsed, %d groups, %d documents ingested, %d skipped\n",
		result.Records, result.Groups, result.Documents, result.Skipped)
}

func resolveBasePath(targetPath string) string {
	info, err := os.Stat(targetPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if !info.IsDir() {
		return filepath.Dir(targetPath)
	}
	return targetPath
}

func runDryRun(files []string, basePath string) {
	fmt.Fprintf(os.Stdout, "[DRY RUN] Would ingest %d files from %s\n", len(files), basePath)

	totalTokens := 0
	for _, f := range files {
		content, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(os.Stdout, "  %s (read error: %v)\n", relPath(f, basePath), err)
			continue
		}

		fm, body := ingestion.ParseFrontmatter(string(content))
		tokens := ingestion.EstimateTokens(body)
		totalTokens += tokens
		key := canonicalKeyFromPath(f, basePath, fm)

		extra := ""
		if fm != nil {
			parts := []string{}
			if fm.CWEID != "" {
				parts = append(parts, "cwe="+fm.CWEID)
			}
			if fm.Severity != "" {
				parts = append(parts, "severity="+fm.Severity)
			}
			if len(parts) > 0 {
				extra = ", frontmatter: " + strings.Join(parts, " ")
			}
		}

		fmt.Fprintf(os.Stdout, "  %s -> %s (est. %d tokens%s)\n",
			relPath(f, basePath), key, tokens, extra)
	}
	fmt.Fprintf(os.Stdout, "Total: %d files, est. %d tokens\n", len(files), totalTokens)
}

func runBatchIngest(ctx context.Context, worker *ingestion.Worker, sourceID string, files []string, basePath string, concurrency int) {
	total := len(files)
	var ingested, skipped, errCount int64
	var totalChunks, totalTokens int64

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for idx, filePath := range files {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "interrupted")
			return
		default:
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(fileIdx int, fp string) {
			defer wg.Done()
			defer func() { <-sem }()

			content, readErr := os.ReadFile(fp)
			if readErr != nil {
				atomic.AddInt64(&errCount, 1)
				mu.Lock()
				fmt.Fprintf(os.Stderr, "[%d/%d] error %s: %v\n", fileIdx+1, total, relPath(fp, basePath), readErr)
				mu.Unlock()
				return
			}

			fm, _ := ingestion.ParseFrontmatter(string(content))
			key := canonicalKeyFromPath(fp, basePath, fm)

			result, ingestErr := worker.IngestContent(ctx, sourceID, key, string(content))
			if ingestErr != nil {
				atomic.AddInt64(&errCount, 1)
				mu.Lock()
				fmt.Fprintf(os.Stderr, "[%d/%d] error %s: %v\n", fileIdx+1, total, relPath(fp, basePath), ingestErr)
				mu.Unlock()
				return
			}

			if result.Skipped {
				atomic.AddInt64(&skipped, 1)
				mu.Lock()
				fmt.Fprintf(os.Stdout, "[%d/%d] skipped %s (unchanged)\n", fileIdx+1, total, key)
				mu.Unlock()
				return
			}

			atomic.AddInt64(&ingested, 1)
			atomic.AddInt64(&totalChunks, int64(result.Chunks))
			atomic.AddInt64(&totalTokens, int64(result.Tokens))
			mu.Lock()
			fmt.Fprintf(os.Stdout, "[%d/%d] ingested %s (%d chunks, %d tokens)\n",
				fileIdx+1, total, key, result.Chunks, result.Tokens)
			mu.Unlock()
		}(idx, filePath)
	}

	wg.Wait()

	fmt.Fprintf(os.Stdout, "\nDone: ingested %d files (%d chunks, %d tokens), skipped %d unchanged, %d errors\n",
		ingested, totalChunks, totalTokens, skipped, errCount)
}

func parseExtensions(extList string) map[string]bool {
	exts := make(map[string]bool)
	for _, ext := range strings.Split(extList, ",") {
		ext = strings.TrimSpace(ext)
		ext = strings.ToLower(ext)
		if ext != "" {
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			exts[ext] = true
		}
	}
	return exts
}

func discoverFiles(targetPath string, extensions map[string]bool) ([]string, error) {
	info, err := os.Stat(targetPath)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", targetPath, err)
	}

	if !info.IsDir() {
		return discoverSingleFile(targetPath, extensions)
	}

	return walkDirectory(targetPath, extensions)
}

func discoverSingleFile(path string, extensions map[string]bool) ([]string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if extensions[ext] {
		return []string{path}, nil
	}
	return nil, fmt.Errorf("file %s does not match extensions %v", path, extensionList(extensions))
}

func walkDirectory(root string, extensions map[string]bool) ([]string, error) {
	var files []string
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if !d.IsDir() && matchesExtension(d.Name(), extensions) {
			files = append(files, path)
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	sort.Strings(files)
	return files, nil
}

func matchesExtension(name string, extensions map[string]bool) bool {
	return extensions[strings.ToLower(filepath.Ext(name))]
}

func canonicalKeyFromPath(filePath, basePath string, fm *ingestion.Frontmatter) string {
	if fm != nil && fm.ID != "" {
		return fm.ID
	}
	rel, err := filepath.Rel(basePath, filePath)
	if err != nil {
		rel = filepath.Base(filePath)
	}
	ext := filepath.Ext(rel)
	if ext != "" {
		rel = rel[:len(rel)-len(ext)]
	}
	return filepath.ToSlash(rel)
}

func relPath(filePath, basePath string) string {
	rel, err := filepath.Rel(basePath, filePath)
	if err != nil {
		return filePath
	}
	return rel
}

func extensionList(extensions map[string]bool) []string {
	result := make([]string, 0, len(extensions))
	for ext := range extensions {
		result = append(result, ext)
	}
	sort.Strings(result)
	return result
}

func setupIngestEmbeddingProvider() embeddings.Provider {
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
