package cvelist

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// maxLocalCVEFileBytes caps the size of a single local CVE JSON file read into
// memory. cvelistV5 records are small; this guards against a pathological file.
const maxLocalCVEFileBytes = 16 << 20 // 16 MiB

// LocalLoadOptions configures an offline load from a cvelistV5 clone.
type LocalLoadOptions struct {
	// Concurrency is the number of parallel upsert workers. <= 0 means 1.
	Concurrency int
	// MaxFiles, when > 0, stops after processing that many files (useful for
	// dry runs and smoke tests).
	MaxFiles int
	// Progress, when non-nil, is called periodically with the running count of
	// parsed files so callers can report progress.
	Progress func(parsed int)
	// ProgressEvery controls how often Progress fires. <= 0 defaults to 1000.
	ProgressEvery int
}

// LocalLoadResult summarises an offline load.
type LocalLoadResult struct {
	Files     int // CVE JSON files discovered and attempted
	Parsed    int // files parsed into a record successfully
	Upserted  int // records passed to the upsert function without error
	ParseErr  int // files that failed to parse
	UpsertErr int // records the upsert function rejected
}

// UpsertFunc persists a single parsed CVE record. The CLI passes
// AdvisoryStore.UpsertAdvisory; tests pass an in-memory collector.
type UpsertFunc func(ctx context.Context, record CVERecord) error

// ParseLocalFile reads one cvelistV5 JSON file from disk and parses it into a
// CVERecord using the same parser as the online sync path.
func ParseLocalFile(path string) (CVERecord, error) {
	info, err := os.Stat(path)
	if err != nil {
		return CVERecord{}, fmt.Errorf("cvelist: stat %s: %w", path, err)
	}
	if info.Size() > maxLocalCVEFileBytes {
		return CVERecord{}, fmt.Errorf("cvelist: file %s exceeds %d bytes", path, int64(maxLocalCVEFileBytes))
	}
	data, err := os.ReadFile(path) // #nosec G304 - operator-supplied local corpus path
	if err != nil {
		return CVERecord{}, fmt.Errorf("cvelist: read %s: %w", path, err)
	}
	return parseCVEv5(data)
}

// isLocalCVEFile reports whether a directory entry is a CVE record file.
func isLocalCVEFile(name string) bool {
	return strings.HasPrefix(name, "CVE-") && strings.HasSuffix(name, ".json")
}

// resolveCVERoot returns the directory to walk: <root>/cves when present (a
// full cvelistV5 clone), otherwise root itself (a bare cves tree).
func resolveCVERoot(root string) string {
	sub := filepath.Join(root, "cves")
	if info, err := os.Stat(sub); err == nil && info.IsDir() {
		return sub
	}
	return root
}

// DiscoverLocalFiles walks a cvelistV5 clone and returns the CVE file paths,
// skipping dot-directories (.git). When limit > 0 it stops after limit paths.
func DiscoverLocalFiles(root string, limit int) ([]string, error) {
	walkRoot := resolveCVERoot(root)
	var files []string
	err := filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != walkRoot {
				return filepath.SkipDir
			}
			return nil
		}
		if isLocalCVEFile(d.Name()) {
			files = append(files, path)
			if limit > 0 && len(files) >= limit {
				return fs.SkipAll
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("cvelist: walk %s: %w", walkRoot, err)
	}
	return files, nil
}

// LoadLocalDir parses every CVE file under a cvelistV5 clone and calls upsert
// for each parsed record, using a bounded pool of workers. It is deterministic
// in the set of files visited; per-record errors are counted, not fatal.
func LoadLocalDir(ctx context.Context, root string, opts LocalLoadOptions, upsert UpsertFunc) (LocalLoadResult, error) {
	files, err := DiscoverLocalFiles(root, opts.MaxFiles)
	if err != nil {
		return LocalLoadResult{}, err
	}

	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 1
	}
	progressEvery := opts.ProgressEvery
	if progressEvery <= 0 {
		progressEvery = 1000
	}

	var (
		parsed, upserted, parseErr, upsertErr int64
		wg                                    sync.WaitGroup
	)
	sem := make(chan struct{}, concurrency)

	for _, path := range files {
		select {
		case <-ctx.Done():
			wg.Wait()
			return result(len(files), &parsed, &upserted, &parseErr, &upsertErr), ctx.Err()
		default:
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(p string) {
			defer wg.Done()
			defer func() { <-sem }()

			record, perr := ParseLocalFile(p)
			if perr != nil || record.CVEID == "" {
				atomic.AddInt64(&parseErr, 1)
				return
			}
			n := atomic.AddInt64(&parsed, 1)
			if opts.Progress != nil && n%int64(progressEvery) == 0 {
				opts.Progress(int(n))
			}

			if uerr := upsert(ctx, record); uerr != nil {
				atomic.AddInt64(&upsertErr, 1)
				return
			}
			atomic.AddInt64(&upserted, 1)
		}(path)
	}

	wg.Wait()
	return result(len(files), &parsed, &upserted, &parseErr, &upsertErr), nil
}

func result(files int, parsed, upserted, parseErr, upsertErr *int64) LocalLoadResult {
	return LocalLoadResult{
		Files:     files,
		Parsed:    int(atomic.LoadInt64(parsed)),
		Upserted:  int(atomic.LoadInt64(upserted)),
		ParseErr:  int(atomic.LoadInt64(parseErr)),
		UpsertErr: int(atomic.LoadInt64(upsertErr)),
	}
}
