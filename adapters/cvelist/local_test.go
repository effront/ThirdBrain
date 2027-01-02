package cvelist

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const sampleCVEv5 = `{
  "cveMetadata": {
    "cveId": "CVE-2023-37379",
    "state": "PUBLISHED",
    "datePublished": "2023-07-14T00:00:00.000Z",
    "dateUpdated": "2023-07-20T00:00:00.000Z"
  },
  "containers": {
    "cna": {
      "descriptions": [
        {"lang": "es", "value": "descripcion"},
        {"lang": "en", "value": "Example SSRF in ExampleApp"}
      ],
      "affected": [
        {"vendor": "Example", "product": "ExampleApp",
         "versions": [{"version": "1.0", "lessThan": "1.2", "status": "affected", "versionType": "semver"}]}
      ],
      "references": [
        {"url": "https://example.com/advisory", "tags": ["vendor-advisory"]}
      ]
    }
  }
}`

func writeCVE(t *testing.T, dir, rel, body string) string {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func TestParseLocalFile(t *testing.T) {
	dir := t.TempDir()
	path := writeCVE(t, dir, "cves/2023/37xxx/CVE-2023-37379.json", sampleCVEv5)

	rec, err := ParseLocalFile(path)
	if err != nil {
		t.Fatalf("ParseLocalFile: %v", err)
	}
	if rec.CVEID != "CVE-2023-37379" {
		t.Errorf("CVEID = %q, want CVE-2023-37379", rec.CVEID)
	}
	if rec.Description != "Example SSRF in ExampleApp" {
		t.Errorf("Description = %q, want the English value", rec.Description)
	}
	if len(rec.Affected) != 1 || rec.Affected[0].Product != "ExampleApp" {
		t.Errorf("Affected not parsed: %+v", rec.Affected)
	}
	if len(rec.References) != 1 || rec.References[0].URL != "https://example.com/advisory" {
		t.Errorf("References not parsed: %+v", rec.References)
	}
	adv := rec.ToAdvisory()
	if adv.Status != "active" {
		t.Errorf("Status = %q, want active (PUBLISHED)", adv.Status)
	}
}

func TestDiscoverLocalFilesSkipsDotDirsAndNonCVE(t *testing.T) {
	dir := t.TempDir()
	writeCVE(t, dir, "cves/2023/37xxx/CVE-2023-37379.json", sampleCVEv5)
	writeCVE(t, dir, "cves/2024/1xxx/CVE-2024-0001.json", sampleCVEv5)
	writeCVE(t, dir, "cves/delta.json", `{}`)                        // not a CVE file
	writeCVE(t, dir, ".git/objects/CVE-9999-9999.json", sampleCVEv5) // dot-dir, skipped

	files, err := DiscoverLocalFiles(dir, 0)
	if err != nil {
		t.Fatalf("DiscoverLocalFiles: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("discovered %d files, want 2: %v", len(files), files)
	}
	for _, f := range files {
		if filepath.Base(f) == "delta.json" {
			t.Errorf("non-CVE file included: %s", f)
		}
	}

	limited, err := DiscoverLocalFiles(dir, 1)
	if err != nil {
		t.Fatalf("DiscoverLocalFiles(max=1): %v", err)
	}
	if len(limited) != 1 {
		t.Errorf("max=1 returned %d files, want 1", len(limited))
	}
}

func TestLoadLocalDirUpsertsEachRecord(t *testing.T) {
	dir := t.TempDir()
	sampleTwo := strings.ReplaceAll(sampleCVEv5, "CVE-2023-37379", "CVE-2024-0001")
	writeCVE(t, dir, "cves/2023/37xxx/CVE-2023-37379.json", sampleCVEv5)
	writeCVE(t, dir, "cves/2024/1xxx/CVE-2024-0001.json", sampleTwo)
	writeCVE(t, dir, "cves/2024/2xxx/CVE-2024-0002.json", `{ not json `) // parse error

	var mu sync.Mutex
	seen := map[string]bool{}
	upsert := func(_ context.Context, rec CVERecord) error {
		mu.Lock()
		defer mu.Unlock()
		seen[rec.CVEID] = true
		return nil
	}

	res, err := LoadLocalDir(context.Background(), dir, LocalLoadOptions{Concurrency: 4}, upsert)
	if err != nil {
		t.Fatalf("LoadLocalDir: %v", err)
	}
	if res.Files != 3 {
		t.Errorf("Files = %d, want 3", res.Files)
	}
	if res.Parsed != 2 || res.Upserted != 2 {
		t.Errorf("Parsed/Upserted = %d/%d, want 2/2", res.Parsed, res.Upserted)
	}
	if res.ParseErr != 1 {
		t.Errorf("ParseErr = %d, want 1", res.ParseErr)
	}
	if !seen["CVE-2023-37379"] || !seen["CVE-2024-0001"] {
		t.Errorf("not all records upserted: %v", seen)
	}
}
