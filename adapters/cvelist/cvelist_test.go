package cvelist

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDefaultSyncConfig(t *testing.T) {
	cfg := DefaultSyncConfig()
	if cfg.BaseURL != defaultBaseURL {
		t.Errorf("BaseURL = %q, want %q", cfg.BaseURL, defaultBaseURL)
	}
	if cfg.MaxPerSync != 500 {
		t.Errorf("MaxPerSync = %d, want 500", cfg.MaxPerSync)
	}
	if cfg.RateLimit != time.Second {
		t.Errorf("RateLimit = %v, want 1s", cfg.RateLimit)
	}
}

func TestFetchDelta_Bootstrap(t *testing.T) {
	commitSHA := "abc123def456"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		commits := []map[string]string{{"sha": commitSHA}}
		_ = json.NewEncoder(w).Encode(commits)
	}))
	defer srv.Close()

	cfg := DefaultSyncConfig()
	cfg.BaseURL = srv.URL
	client := NewClient(cfg)

	records, sha, err := client.FetchDelta(context.Background(), "")
	if err != nil {
		t.Fatalf("FetchDelta bootstrap: %v", err)
	}
	if sha != commitSHA {
		t.Errorf("SHA = %q, want %q", sha, commitSHA)
	}
	if len(records) != 0 {
		t.Errorf("records = %d, want 0 (bootstrap returns no records)", len(records))
	}
}

func TestFetchDelta_SinceCommit(t *testing.T) {
	cveJSON := `{
		"cveMetadata": {
			"cveId": "CVE-2024-1234",
			"state": "PUBLISHED",
			"dateUpdated": "2024-06-15T10:00:00Z",
			"datePublished": "2024-06-01T08:00:00Z"
		},
		"containers": {
			"cna": {
				"descriptions": [{"lang": "en", "value": "Test vulnerability"}],
				"affected": [{
					"vendor": "testvendor",
					"product": "testproduct",
					"versions": [{"version": "1.0", "versionType": "semver", "lessThan": "1.5", "status": "affected"}]
				}],
				"references": [{"url": "https://example.com/advisory", "tags": ["vendor-advisory"]}]
			}
		}
	}`

	// Start the CVE content server first so we have its URL for raw_url
	cveSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(cveJSON))
	}))
	defer cveSrv.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/CVEProject/cvelistV5/compare/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"commits": []map[string]string{{"sha": "newsha456"}},
			"files": []map[string]string{
				{"filename": "cves/2024/1xxx/CVE-2024-1234.json", "status": "modified", "raw_url": cveSrv.URL + "/CVE-2024-1234.json"},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := DefaultSyncConfig()
	cfg.BaseURL = srv.URL
	client := NewClient(cfg)

	records, sha, err := client.FetchDelta(context.Background(), "oldsha123")
	if err != nil {
		t.Fatalf("FetchDelta since commit: %v", err)
	}
	if sha != "newsha456" {
		t.Errorf("SHA = %q, want %q", sha, "newsha456")
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}

	rec := records[0]
	if rec.CVEID != "CVE-2024-1234" {
		t.Errorf("CVEID = %q, want CVE-2024-1234", rec.CVEID)
	}
	if rec.Description != "Test vulnerability" {
		t.Errorf("Description = %q, want 'Test vulnerability'", rec.Description)
	}
	if len(rec.Affected) != 1 {
		t.Fatalf("Affected = %d, want 1", len(rec.Affected))
	}
	if rec.Affected[0].Product != "testproduct" {
		t.Errorf("Product = %q, want 'testproduct'", rec.Affected[0].Product)
	}
	if len(rec.References) != 1 {
		t.Fatalf("References = %d, want 1", len(rec.References))
	}
}

func TestFetchDelta_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	cfg := DefaultSyncConfig()
	cfg.BaseURL = srv.URL
	client := NewClient(cfg)

	_, _, err := client.FetchDelta(context.Background(), "")
	if err == nil {
		t.Fatal("expected error on 500 response")
	}
}

func TestFetchDelta_SkipsNonCVEFiles(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/CVEProject/cvelistV5/compare/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"commits": []map[string]string{{"sha": "newsha"}},
			"files": []map[string]string{
				{"filename": "README.md", "status": "modified", "raw_url": "X"},
				{"filename": "cves/2024/1xxx/CVE-2024-9999.json", "status": "removed", "raw_url": "Y"},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := DefaultSyncConfig()
	cfg.BaseURL = srv.URL
	client := NewClient(cfg)

	records, sha, err := client.FetchDelta(context.Background(), "oldsha")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sha != "newsha" {
		t.Errorf("SHA = %q, want 'newsha'", sha)
	}
	if len(records) != 0 {
		t.Errorf("records = %d, want 0 (non-CVE and removed files skipped)", len(records))
	}
}

func TestParseCVEv5(t *testing.T) {
	raw := `{
		"cveMetadata": {
			"cveId": "CVE-2023-9999",
			"state": "PUBLISHED",
			"dateUpdated": "2023-12-01T12:00:00Z",
			"datePublished": "2023-11-01T08:00:00Z"
		},
		"containers": {
			"cna": {
				"descriptions": [
					{"lang": "en", "value": "English description"},
					{"lang": "es", "value": "Spanish description"}
				],
				"affected": [{
					"vendor": "acme",
					"product": "widget",
					"versions": [
						{"version": "2.0", "versionType": "semver", "lessThan": "2.5", "status": "affected"},
						{"version": "3.0", "versionType": "semver", "lessThan": "3.1", "status": "affected"}
					]
				}],
				"references": [
					{"url": "https://acme.example/advisory/123", "tags": ["vendor-advisory"]},
					{"url": "https://github.com/acme/widget/issues/42", "tags": ["issue-tracking"]}
				]
			}
		}
	}`

	record, err := parseCVEv5([]byte(raw))
	if err != nil {
		t.Fatalf("parseCVEv5: %v", err)
	}
	if record.CVEID != "CVE-2023-9999" {
		t.Errorf("CVEID = %q, want CVE-2023-9999", record.CVEID)
	}
	if record.State != "PUBLISHED" {
		t.Errorf("State = %q, want PUBLISHED", record.State)
	}
	if record.Description != "English description" {
		t.Errorf("Description = %q, want 'English description'", record.Description)
	}
	if len(record.Affected) != 1 {
		t.Fatalf("Affected = %d, want 1", len(record.Affected))
	}
	if len(record.Affected[0].Versions) != 2 {
		t.Errorf("Versions = %d, want 2", len(record.Affected[0].Versions))
	}
	if len(record.References) != 2 {
		t.Errorf("References = %d, want 2", len(record.References))
	}
}

func TestToAdvisory(t *testing.T) {
	now := time.Now()
	record := CVERecord{
		CVEID:         "CVE-2024-5555",
		State:         "PUBLISHED",
		DatePublished: now.Add(-24 * time.Hour),
		DateUpdated:   now,
		Aliases:       []string{"GHSA-xxxx-yyyy-zzzz"},
		Affected: []AffectedProduct{
			{Vendor: "v", Product: "p", Versions: []VersionRange{{Version: "1.0", LessThan: "2.0", Status: "affected"}}},
		},
		References: []Reference{
			{URL: "https://example.com", Tags: []string{"patch"}},
		},
	}

	adv := record.ToAdvisory()

	if len(adv.Aliases) != 2 {
		t.Fatalf("Aliases = %d, want 2 (CVE + GHSA)", len(adv.Aliases))
	}
	if adv.Aliases[0] != "CVE-2024-5555" {
		t.Errorf("Aliases[0] = %q, want CVE-2024-5555", adv.Aliases[0])
	}
	if adv.Aliases[1] != "GHSA-xxxx-yyyy-zzzz" {
		t.Errorf("Aliases[1] = %q, want GHSA-xxxx-yyyy-zzzz", adv.Aliases[1])
	}
	if adv.Status != "active" {
		t.Errorf("Status = %q, want 'active'", adv.Status)
	}
	if adv.SchemaVersion != "cvelistV5" {
		t.Errorf("SchemaVersion = %q, want 'cvelistV5'", adv.SchemaVersion)
	}

	affected, ok := adv.AffectedRanges.([]map[string]any)
	if !ok {
		t.Fatal("AffectedRanges is not []map[string]any")
	}
	if len(affected) != 1 {
		t.Fatalf("AffectedRanges = %d, want 1", len(affected))
	}
}

// TestToAdvisoryDedupsAliases guards against the CVE id appearing twice in the
// aliases slice: the v5 parser seeds Aliases with the CVE id, and ToAdvisory
// also prepends it, so without dedup the canonical id was duplicated.
func TestToAdvisoryDedupsAliases(t *testing.T) {
	record := CVERecord{
		CVEID:   "CVE-2024-5555",
		State:   "PUBLISHED",
		Aliases: []string{"CVE-2024-5555", "GHSA-xxxx-yyyy-zzzz", "CVE-2024-5555", ""},
	}

	adv := record.ToAdvisory()

	want := []string{"CVE-2024-5555", "GHSA-xxxx-yyyy-zzzz"}
	if len(adv.Aliases) != len(want) {
		t.Fatalf("Aliases = %v, want %v", adv.Aliases, want)
	}
	for i, a := range want {
		if adv.Aliases[i] != a {
			t.Errorf("Aliases[%d] = %q, want %q", i, adv.Aliases[i], a)
		}
	}
}

func TestMapCVEState(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"PUBLISHED", "active"},
		{"published", "active"},
		{"REJECTED", "rejected"},
		{"rejected", "rejected"},
		{"UNKNOWN", "active"},
		{"", "active"},
	}

	for _, tc := range tests {
		got := mapCVEState(tc.input)
		if got != tc.want {
			t.Errorf("mapCVEState(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestIsCVEFile(t *testing.T) {
	tests := []struct {
		filename string
		want     bool
	}{
		{"cves/2024/1xxx/CVE-2024-1234.json", true},
		{"cves/2023/0xxx/CVE-2023-0001.json", true},
		{"README.md", false},
		{"cves/delta.json", false},
		{"other/CVE-2024-1234.json", false},
	}

	for _, tc := range tests {
		got := isCVEFile(tc.filename)
		if got != tc.want {
			t.Errorf("isCVEFile(%q) = %v, want %v", tc.filename, got, tc.want)
		}
	}
}

func TestMaxPerSync_Limit(t *testing.T) {
	callCount := 0
	cveSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"cveMetadata": map[string]string{
				"cveId":         "CVE-2024-0000",
				"state":         "PUBLISHED",
				"dateUpdated":   "2024-01-01T00:00:00Z",
				"datePublished": "2024-01-01T00:00:00Z",
			},
			"containers": map[string]any{"cna": map[string]any{}},
		})
	}))
	defer cveSrv.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/CVEProject/cvelistV5/compare/", func(w http.ResponseWriter, r *http.Request) {
		files := make([]map[string]string, 10)
		for i := range 10 {
			files[i] = map[string]string{
				"filename": "cves/2024/1xxx/CVE-2024-" + itoa(i) + ".json",
				"status":   "modified",
				"raw_url":  cveSrv.URL + "/CVE-2024-" + itoa(i) + ".json",
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"commits": []map[string]string{{"sha": "latest"}},
			"files":   files,
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := DefaultSyncConfig()
	cfg.BaseURL = srv.URL
	cfg.MaxPerSync = 3
	client := NewClient(cfg)

	records, _, err := client.FetchDelta(context.Background(), "oldsha")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 3 {
		t.Errorf("records = %d, want 3 (capped by MaxPerSync)", len(records))
	}
	if callCount != 3 {
		t.Errorf("API calls = %d, want 3", callCount)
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
