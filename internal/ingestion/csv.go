package ingestion

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// CSVRecord represents one row from a HackerOne-style reports CSV.
type CSVRecord struct {
	Program  string
	Title    string
	Link     string
	Upvotes  int
	Bounty   float64
	VulnType string
}

// IngestCSVResult summarises the outcome of a CSV ingest run.
type IngestCSVResult struct {
	Groups    int
	Documents int
	Skipped   int
	Records   int
}

const maxReportsPerGroup = 100

var canonicalKeySanitizer = regexp.MustCompile(`[^a-z0-9-]+`)

// ParseCSV reads a CSV file and returns records.
// Expects header row: program,title,link,upvotes,bounty,vuln_type.
func ParseCSV(r io.Reader) ([]CSVRecord, error) {
	reader := csv.NewReader(r)
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("csv: read header: %w", err)
	}
	idx := mapColumns(header)
	if idx.title < 0 {
		return nil, fmt.Errorf("csv: missing required column 'title'")
	}

	var records []CSVRecord
	lineNum := 1
	for {
		lineNum++
		row, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			slog.Warn("csv: skipping malformed row", "line", lineNum, "error", readErr)
			continue
		}
		rec, ok := parseRow(row, idx, lineNum)
		if ok {
			records = append(records, rec)
		}
	}
	return records, nil
}

// GroupByVulnType groups records by vuln_type.
// Records with empty vuln_type go under "uncategorized".
func GroupByVulnType(records []CSVRecord) map[string][]CSVRecord {
	groups := make(map[string][]CSVRecord)
	for _, rec := range records {
		key := rec.VulnType
		if key == "" {
			key = "uncategorized"
		}
		groups[key] = append(groups[key], rec)
	}
	return groups
}

// RenderGroup formats a group of records as a markdown document
// suitable for ingestion into the chunking pipeline.
func RenderGroup(vulnType string, records []CSVRecord) string {
	sorted := make([]CSVRecord, len(records))
	copy(sorted, records)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Upvotes > sorted[j].Upvotes
	})

	topBounty := topBountyValue(sorted)
	total := len(sorted)

	var b strings.Builder
	fmt.Fprintf(&b, "# HackerOne Reports: %s\n\n", vulnType)
	fmt.Fprintf(&b, "Summary: %d public reports.", total)
	if topBounty > 0 {
		fmt.Fprintf(&b, " Top bounty: $%s.", formatBounty(topBounty))
	}
	b.WriteString("\n\n")

	shown := total
	if shown > maxReportsPerGroup {
		shown = maxReportsPerGroup
		fmt.Fprintf(&b, "Showing top %d of %d reports by upvotes.\n\n", shown, total)
	}

	b.WriteString("## Top Reports\n\n")
	b.WriteString("| # | Title | Program | Bounty | Upvotes |\n")
	b.WriteString("|---|-------|---------|--------|---------|\n")

	for i := 0; i < shown; i++ {
		rec := sorted[i]
		link := ensureHTTPS(rec.Link)
		bountyStr := "-"
		if rec.Bounty > 0 {
			bountyStr = "$" + formatBounty(rec.Bounty)
		}
		fmt.Fprintf(&b, "| %d | [%s](%s) | %s | %s | %d |\n",
			i+1, escapePipe(rec.Title), link, escapePipe(rec.Program), bountyStr, rec.Upvotes)
	}

	return b.String()
}

// SanitizeCanonicalKey converts a vuln_type string into a URL-safe canonical key.
func SanitizeCanonicalKey(prefix, vulnType string) string {
	lower := strings.ToLower(vulnType)
	lower = strings.ReplaceAll(lower, " ", "-")
	sanitized := canonicalKeySanitizer.ReplaceAllString(lower, "")
	sanitized = strings.Trim(sanitized, "-")
	if sanitized == "" {
		sanitized = "unknown"
	}
	return prefix + "/" + sanitized
}

// IngestCSV processes a CSV file, grouping reports by vuln_type and
// ingesting each group as a separate document.
func IngestCSV(ctx context.Context, w *Worker, sourceID string, csvPath string, dryRun bool) (IngestCSVResult, error) {
	f, err := os.Open(csvPath)
	if err != nil {
		return IngestCSVResult{}, fmt.Errorf("csv ingest: open %s: %w", csvPath, err)
	}
	defer f.Close()

	records, err := ParseCSV(f)
	if err != nil {
		return IngestCSVResult{}, fmt.Errorf("csv ingest: parse: %w", err)
	}

	groups := GroupByVulnType(records)
	result := IngestCSVResult{
		Groups:  len(groups),
		Records: len(records),
	}

	keys := sortedKeys(groups)
	for _, vulnType := range keys {
		recs := groups[vulnType]
		canonKey := SanitizeCanonicalKey("hackerone", vulnType)
		content := RenderGroup(vulnType, recs)

		if dryRun {
			slog.Info("csv dry-run",
				"vuln_type", vulnType, "records", len(recs),
				"canonical_key", canonKey, "content_bytes", len(content))
			result.Documents++
			continue
		}

		if _, err := w.IngestContent(ctx, sourceID, canonKey, content); err != nil {
			slog.Warn("csv ingest: failed to ingest group",
				"vuln_type", vulnType, "error", err)
			result.Skipped++
			continue
		}
		result.Documents++
	}

	return result, nil
}

type colIndex struct {
	program  int
	title    int
	link     int
	upvotes  int
	bounty   int
	vulnType int
}

func mapColumns(header []string) colIndex {
	idx := colIndex{
		program: -1, title: -1, link: -1,
		upvotes: -1, bounty: -1, vulnType: -1,
	}
	for i, col := range header {
		switch strings.TrimSpace(strings.ToLower(col)) {
		case "program":
			idx.program = i
		case "title":
			idx.title = i
		case "link":
			idx.link = i
		case "upvotes":
			idx.upvotes = i
		case "bounty":
			idx.bounty = i
		case "vuln_type":
			idx.vulnType = i
		}
	}
	return idx
}

func parseRow(row []string, idx colIndex, lineNum int) (CSVRecord, bool) {
	colAt := func(i int) string {
		if i < 0 || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	title := colAt(idx.title)
	if title == "" {
		slog.Warn("csv: skipping row with empty title", "line", lineNum)
		return CSVRecord{}, false
	}

	upvotes, _ := strconv.Atoi(colAt(idx.upvotes))
	bounty, _ := strconv.ParseFloat(colAt(idx.bounty), 64)

	return CSVRecord{
		Program:  colAt(idx.program),
		Title:    title,
		Link:     colAt(idx.link),
		Upvotes:  upvotes,
		Bounty:   bounty,
		VulnType: colAt(idx.vulnType),
	}, true
}

func topBountyValue(records []CSVRecord) float64 {
	top := 0.0
	for _, r := range records {
		if r.Bounty > top {
			top = r.Bounty
		}
	}
	return top
}

func formatBounty(val float64) string {
	if val == float64(int(val)) {
		return strconv.Itoa(int(val))
	}
	return strconv.FormatFloat(val, 'f', 2, 64)
}

func ensureHTTPS(link string) string {
	if link == "" {
		return ""
	}
	if !strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "https://") {
		return "https://" + link
	}
	return link
}

func escapePipe(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}

func sortedKeys(m map[string][]CSVRecord) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
