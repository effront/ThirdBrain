// Package cvelist implements an incremental sync adapter for the cvelistV5
// repository (https://github.com/CVEProject/cvelistV5). It fetches CVE
// records via the GitHub API, parses them into advisory format, and tracks
// sync cursors for incremental updates.
//
// PRD: CVE List within 12h freshness from M2; incremental every 6h via
// repository delta.
package cvelist

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/effront/ThirdBrain/internal/knowledge"
)

const (
	defaultBaseURL = "https://api.github.com"
	repoOwner      = "CVEProject"
	repoName       = "cvelistV5"
	defaultBranch  = "main"
)

// SyncConfig holds configuration for the CVE List sync adapter.
type SyncConfig struct {
	BaseURL    string
	Token      string
	UserAgent  string
	RateLimit  time.Duration
	MaxPerSync int
}

// DefaultSyncConfig returns sensible defaults for CVE List sync.
func DefaultSyncConfig() SyncConfig {
	return SyncConfig{
		BaseURL:    defaultBaseURL,
		UserAgent:  "ThirdBrainSec-CVEList/0.1",
		RateLimit:  time.Second,
		MaxPerSync: 500,
	}
}

// Client is a CVE List sync adapter.
type Client struct {
	cfg  SyncConfig
	http *http.Client
}

// NewClient creates a new CVE List client.
func NewClient(cfg SyncConfig) *Client {
	return &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// CVERecord represents a parsed CVE record from cvelistV5.
type CVERecord struct {
	CVEID         string            `json:"cveId"`
	State         string            `json:"state"`
	DateUpdated   time.Time         `json:"dateUpdated"`
	DatePublished time.Time         `json:"datePublished"`
	Description   string            `json:"description"`
	Aliases       []string          `json:"aliases"`
	Affected      []AffectedProduct `json:"affected"`
	References    []Reference       `json:"references"`
}

// AffectedProduct from a CVE record.
type AffectedProduct struct {
	Vendor   string         `json:"vendor"`
	Product  string         `json:"product"`
	Versions []VersionRange `json:"versions"`
}

// VersionRange for an affected product.
type VersionRange struct {
	Version     string `json:"version"`
	VersionType string `json:"versionType"`
	LessThan    string `json:"lessThan"`
	Status      string `json:"status"`
}

// Reference from a CVE record.
type Reference struct {
	URL  string   `json:"url"`
	Tags []string `json:"tags"`
}

// SyncResult holds the outcome of a sync operation.
type SyncResult struct {
	NewRecords     int       `json:"new_records"`
	UpdatedRecords int       `json:"updated_records"`
	Errors         int       `json:"errors"`
	LastCommitSHA  string    `json:"last_commit_sha"`
	SyncedAt       time.Time `json:"synced_at"`
}

// FetchDelta retrieves CVE records that changed since the given commit SHA.
// If sinceCommit is empty, fetches the latest N records as a bootstrap.
func (c *Client) FetchDelta(ctx context.Context, sinceCommit string) ([]CVERecord, string, error) {
	if sinceCommit == "" {
		return c.fetchRecent(ctx)
	}
	return c.fetchSinceCommit(ctx, sinceCommit)
}

// ToAdvisory converts a CVERecord into the domain Advisory type.
func (r *CVERecord) ToAdvisory() knowledge.Advisory {
	// The CVE id is the canonical alias and must come first; r.Aliases may
	// already contain it (and other duplicates), so dedup while keeping order.
	aliases := make([]string, 0, len(r.Aliases)+1)
	seen := make(map[string]struct{}, len(r.Aliases)+1)
	for _, a := range append([]string{r.CVEID}, r.Aliases...) {
		if a == "" {
			continue
		}
		if _, ok := seen[a]; ok {
			continue
		}
		seen[a] = struct{}{}
		aliases = append(aliases, a)
	}

	var affected []map[string]any
	for _, a := range r.Affected {
		for _, v := range a.Versions {
			affected = append(affected, map[string]any{
				"vendor":       a.Vendor,
				"product":      a.Product,
				"version":      v.Version,
				"version_type": v.VersionType,
				"less_than":    v.LessThan,
				"status":       v.Status,
			})
		}
	}

	var refs []map[string]any
	for _, ref := range r.References {
		refs = append(refs, map[string]any{
			"url":  ref.URL,
			"tags": ref.Tags,
		})
	}

	pubAt := &r.DatePublished
	modAt := &r.DateUpdated

	return knowledge.Advisory{
		Aliases:        aliases,
		SourceRevision: r.CVEID,
		AffectedRanges: affected,
		PublishedAt:    pubAt,
		ModifiedAt:     modAt,
		Status:         mapCVEState(r.State),
		Refs:           refs,
		SchemaVersion:  "cvelistV5",
	}
}

func mapCVEState(state string) string {
	switch strings.ToLower(state) {
	case "published":
		return "active"
	case "rejected":
		return "rejected"
	default:
		return "active"
	}
}

func (c *Client) fetchRecent(ctx context.Context) ([]CVERecord, string, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/commits?sha=%s&per_page=1",
		c.cfg.BaseURL, repoOwner, repoName, defaultBranch)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("cvelist: build request: %w", err)
	}
	c.setHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("cvelist: fetch commits: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("cvelist: commits API returned %d", resp.StatusCode)
	}

	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&commits); err != nil {
		return nil, "", fmt.Errorf("cvelist: decode commits: %w", err)
	}
	if len(commits) == 0 {
		return nil, "", nil
	}

	return nil, commits[0].SHA, nil
}

func (c *Client) fetchSinceCommit(ctx context.Context, sinceCommit string) ([]CVERecord, string, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/compare/%s...%s",
		c.cfg.BaseURL, repoOwner, repoName, sinceCommit, defaultBranch)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("cvelist: build compare request: %w", err)
	}
	c.setHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("cvelist: fetch compare: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, "", fmt.Errorf("cvelist: compare API returned %d: %s", resp.StatusCode, body)
	}

	var comparison struct {
		Commits []struct {
			SHA string `json:"sha"`
		} `json:"commits"`
		Files []struct {
			Filename string `json:"filename"`
			Status   string `json:"status"`
			RawURL   string `json:"raw_url"`
		} `json:"files"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&comparison); err != nil {
		return nil, "", fmt.Errorf("cvelist: decode compare: %w", err)
	}

	latestSHA := sinceCommit
	if len(comparison.Commits) > 0 {
		latestSHA = comparison.Commits[len(comparison.Commits)-1].SHA
	}

	var records []CVERecord
	count := 0
	for _, f := range comparison.Files {
		if count >= c.cfg.MaxPerSync {
			break
		}
		if !isCVEFile(f.Filename) {
			continue
		}
		if f.Status == "removed" {
			continue
		}

		record, err := c.fetchAndParseCVE(ctx, f.RawURL)
		if err != nil {
			continue
		}
		records = append(records, record)
		count++
	}

	return records, latestSHA, nil
}

func (c *Client) fetchAndParseCVE(ctx context.Context, rawURL string) (CVERecord, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return CVERecord{}, err
	}
	c.setHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return CVERecord{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return CVERecord{}, fmt.Errorf("fetch CVE file returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return CVERecord{}, err
	}

	return parseCVEv5(body)
}

func parseCVEv5(data []byte) (CVERecord, error) {
	var raw struct {
		CveMetadata struct {
			CveID         string `json:"cveId"`
			State         string `json:"state"`
			DateUpdated   string `json:"dateUpdated"`
			DatePublished string `json:"datePublished"`
		} `json:"cveMetadata"`
		Containers struct {
			CNA struct {
				Descriptions []struct {
					Lang  string `json:"lang"`
					Value string `json:"value"`
				} `json:"descriptions"`
				Affected []struct {
					Vendor   string `json:"vendor"`
					Product  string `json:"product"`
					Versions []struct {
						Version     string `json:"version"`
						VersionType string `json:"versionType"`
						LessThan    string `json:"lessThan"`
						Status      string `json:"status"`
					} `json:"versions"`
				} `json:"affected"`
				References []struct {
					URL  string   `json:"url"`
					Tags []string `json:"tags"`
				} `json:"references"`
			} `json:"cna"`
		} `json:"containers"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		return CVERecord{}, fmt.Errorf("parse CVE v5 JSON: %w", err)
	}

	record := CVERecord{
		CVEID:   raw.CveMetadata.CveID,
		State:   raw.CveMetadata.State,
		Aliases: []string{raw.CveMetadata.CveID},
	}

	if t, err := time.Parse(time.RFC3339, raw.CveMetadata.DateUpdated); err == nil {
		record.DateUpdated = t
	}
	if t, err := time.Parse(time.RFC3339, raw.CveMetadata.DatePublished); err == nil {
		record.DatePublished = t
	}

	for _, d := range raw.Containers.CNA.Descriptions {
		if d.Lang == "en" || record.Description == "" {
			record.Description = d.Value
		}
	}

	for _, a := range raw.Containers.CNA.Affected {
		ap := AffectedProduct{
			Vendor:  a.Vendor,
			Product: a.Product,
		}
		for _, v := range a.Versions {
			ap.Versions = append(ap.Versions, VersionRange{
				Version:     v.Version,
				VersionType: v.VersionType,
				LessThan:    v.LessThan,
				Status:      v.Status,
			})
		}
		record.Affected = append(record.Affected, ap)
	}

	for _, r := range raw.Containers.CNA.References {
		record.References = append(record.References, Reference{
			URL:  r.URL,
			Tags: r.Tags,
		})
	}

	return record, nil
}

func isCVEFile(filename string) bool {
	return strings.HasPrefix(filename, "cves/") &&
		strings.HasSuffix(filename, ".json") &&
		strings.Contains(filename, "CVE-")
}

func (c *Client) setHeaders(req *http.Request) {
	if c.cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	}
	if c.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", c.cfg.UserAgent)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
}
