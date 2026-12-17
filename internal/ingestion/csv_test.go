package ingestion

import (
	"strings"
	"testing"
)

func TestParseCSV_ValidRows(t *testing.T) {
	input := `program,title,link,upvotes,bounty,vuln_type
PayPal,Stored XSS on paypal.com,hackerone.com/reports/488147,684,18900.0,Cross-site Scripting (XSS) - Reflected
GitLab,Stored XSS in Wiki pages,hackerone.com/reports/526325,629,0.0,Cross-site Scripting (XSS) - Reflected
Uber,SSRF in internal service,hackerone.com/reports/340431,376,4000.0,Server-Side Request Forgery (SSRF)`

	records, err := ParseCSV(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(records))
	}

	rec := records[0]
	if rec.Program != "PayPal" {
		t.Errorf("Program: got %q, want %q", rec.Program, "PayPal")
	}
	if rec.Upvotes != 684 {
		t.Errorf("Upvotes: got %d, want %d", rec.Upvotes, 684)
	}
	if rec.Bounty != 18900.0 {
		t.Errorf("Bounty: got %f, want %f", rec.Bounty, 18900.0)
	}
	if rec.Link != "hackerone.com/reports/488147" {
		t.Errorf("Link: got %q, want %q", rec.Link, "hackerone.com/reports/488147")
	}
}

func TestParseCSV_EmptyFields(t *testing.T) {
	input := `program,title,link,upvotes,bounty,vuln_type
TestProg,Test Title,test.com/1,0,,`

	records, err := ParseCSV(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Bounty != 0 {
		t.Errorf("Bounty: expected 0, got %f", records[0].Bounty)
	}
	if records[0].VulnType != "" {
		t.Errorf("VulnType: expected empty string, got %q", records[0].VulnType)
	}
}

func TestParseCSV_SkipsEmptyTitle(t *testing.T) {
	input := `program,title,link,upvotes,bounty,vuln_type
PayPal,,hackerone.com/reports/1,10,100,XSS
GitLab,Real title,hackerone.com/reports/2,5,50,XSS
`
	records, err := ParseCSV(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseCSV: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record (skip empty title), got %d", len(records))
	}
	if records[0].Title != "Real title" {
		t.Errorf("unexpected title: %q", records[0].Title)
	}
}

func TestParseCSV_MissingTitleColumn(t *testing.T) {
	input := `program,link,upvotes
PayPal,hackerone.com/reports/1,10
`
	_, err := ParseCSV(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for missing title column")
	}
}

func TestParseCSV_HeaderOnly(t *testing.T) {
	input := "program,title,link,upvotes,bounty,vuln_type\n"

	records, err := ParseCSV(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("expected 0 records, got %d", len(records))
	}
}

func TestGroupByVulnType(t *testing.T) {
	records := []CSVRecord{
		{VulnType: "XSS", Title: "xss1"},
		{VulnType: "SSRF", Title: "ssrf1"},
		{VulnType: "XSS", Title: "xss2"},
		{VulnType: "", Title: "empty"},
	}

	groups := GroupByVulnType(records)
	if len(groups) != 3 {
		t.Fatalf("expected 3 groups, got %d", len(groups))
	}
	if len(groups["XSS"]) != 2 {
		t.Errorf("XSS group: expected 2, got %d", len(groups["XSS"]))
	}
	if len(groups["uncategorized"]) != 1 {
		t.Errorf("uncategorized group: expected 1, got %d", len(groups["uncategorized"]))
	}
}

func TestRenderGroup_SortedByUpvotes(t *testing.T) {
	records := []CSVRecord{
		{Program: "B", Title: "Low", Link: "hackerone.com/2", Upvotes: 100, Bounty: 500},
		{Program: "A", Title: "High", Link: "hackerone.com/1", Upvotes: 900, Bounty: 10000},
		{Program: "C", Title: "Mid", Link: "hackerone.com/3", Upvotes: 400, Bounty: 2000},
	}

	out := RenderGroup("Test Type", records)

	if !strings.Contains(out, "# HackerOne Reports: Test Type") {
		t.Errorf("missing heading in output: %q", out[:60])
	}
	if !strings.Contains(out, "3 public reports") {
		t.Error("missing summary count")
	}
	if !strings.Contains(out, "$10000") {
		t.Error("missing top bounty")
	}

	highIdx := strings.Index(out, "High")
	midIdx := strings.Index(out, "Mid")
	lowIdx := strings.Index(out, "Low")

	if highIdx < 0 || midIdx < 0 || lowIdx < 0 {
		t.Fatalf("missing entries in output:\n%s", out)
	}
	if highIdx > midIdx || midIdx > lowIdx {
		t.Errorf("entries not sorted by upvotes desc: high=%d mid=%d low=%d", highIdx, midIdx, lowIdx)
	}
}

func TestRenderGroup_LinkPrefix(t *testing.T) {
	records := []CSVRecord{
		{Program: "P", Title: "T", Link: "hackerone.com/reports/1", Upvotes: 1, Bounty: 0},
		{Program: "Q", Title: "U", Link: "https://already.com/ok", Upvotes: 2, Bounty: 0},
	}

	out := RenderGroup("Links", records)

	if !strings.Contains(out, "https://hackerone.com/reports/1") {
		t.Error("expected https:// prefix to be added to bare link")
	}
	if !strings.Contains(out, "https://already.com/ok") {
		t.Error("expected already-prefixed link to be preserved")
	}
	if strings.Contains(out, "https://https://") {
		t.Error("link got double https:// prefix")
	}
}

func TestRenderGroup_Truncation(t *testing.T) {
	records := make([]CSVRecord, 150)
	for i := range records {
		records[i] = CSVRecord{
			Program: "Prog",
			Title:   "Title",
			Link:    "hackerone.com/reports/1",
			Upvotes: 150 - i,
		}
	}

	md := RenderGroup("XSS", records)
	if !strings.Contains(md, "Showing top 100 of 150 reports") {
		t.Error("missing truncation note")
	}
	tableRows := strings.Count(md, "\n| ") - 1
	if tableRows > 100 {
		t.Errorf("too many data rows: %d (expected 100)", tableRows)
	}
}

func TestSanitizeCanonicalKey(t *testing.T) {
	tests := []struct {
		prefix string
		input  string
		want   string
	}{
		{"hackerone", "Cross-site Scripting (XSS) - Reflected", "hackerone/cross-site-scripting-xss---reflected"},
		{"hackerone", "SSRF", "hackerone/ssrf"},
		{"hackerone", "", "hackerone/unknown"},
		{"hackerone", "uncategorized", "hackerone/uncategorized"},
	}

	for _, tc := range tests {
		got := SanitizeCanonicalKey(tc.prefix, tc.input)
		if got != tc.want {
			t.Errorf("SanitizeCanonicalKey(%q, %q) = %q, want %q",
				tc.prefix, tc.input, got, tc.want)
		}
	}
}

func TestEscapePipe(t *testing.T) {
	got := escapePipe("Title | with pipe")
	if got != "Title \\| with pipe" {
		t.Errorf("escapePipe = %q, want escaped", got)
	}
}

func TestEnsureHTTPS(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"hackerone.com/reports/1", "https://hackerone.com/reports/1"},
		{"https://hackerone.com/reports/1", "https://hackerone.com/reports/1"},
		{"http://hackerone.com/reports/1", "http://hackerone.com/reports/1"},
		{"", ""},
	}
	for _, tc := range tests {
		got := ensureHTTPS(tc.input)
		if got != tc.want {
			t.Errorf("ensureHTTPS(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
