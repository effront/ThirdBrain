package intelligence

import (
	"testing"
	"time"
)

func TestApplyStaleness_Current(t *testing.T) {
	detail := &AdvisoryDetail{Status: "active"}
	now := time.Now()
	ApplyStaleness(detail, &now)

	if detail.UpdateState != "current" {
		t.Errorf("UpdateState = %q, want 'current' for recent update", detail.UpdateState)
	}
}

func TestApplyStaleness_Stale(t *testing.T) {
	detail := &AdvisoryDetail{Status: "active"}
	old := time.Now().Add(-24 * time.Hour)
	ApplyStaleness(detail, &old)

	if detail.UpdateState != "stale" {
		t.Errorf("UpdateState = %q, want 'stale' for 24h-old update", detail.UpdateState)
	}
}

func TestApplyStaleness_NilTime(t *testing.T) {
	detail := &AdvisoryDetail{Status: "active"}
	ApplyStaleness(detail, nil)

	if detail.UpdateState != "current" {
		t.Errorf("UpdateState = %q, want 'current' for nil timestamp", detail.UpdateState)
	}
}

func TestApplyStaleness_ExactThreshold(t *testing.T) {
	detail := &AdvisoryDetail{Status: "active"}
	threshold := time.Now().Add(-StalenessThreshold - time.Second)
	ApplyStaleness(detail, &threshold)

	if detail.UpdateState != "stale" {
		t.Errorf("UpdateState = %q, want 'stale' at threshold+1s", detail.UpdateState)
	}
}

func TestApplyStaleness_JustBelowThreshold(t *testing.T) {
	detail := &AdvisoryDetail{Status: "active"}
	belowThreshold := time.Now().Add(-StalenessThreshold + time.Minute)
	ApplyStaleness(detail, &belowThreshold)

	if detail.UpdateState != "current" {
		t.Errorf("UpdateState = %q, want 'current' just below threshold", detail.UpdateState)
	}
}

func TestAdvisoryDetailFields(t *testing.T) {
	now := time.Now()
	detail := &AdvisoryDetail{
		ID:      "test-id",
		Aliases: []string{"CVE-2024-1234", "GHSA-xxxx"},
		AffectedRanges: []AffectedRange{
			{Vendor: "acme", Product: "widget", Version: "1.0", LessThan: "2.0", Status: "affected"},
		},
		PublishedAt:    &now,
		ModifiedAt:     &now,
		Status:         "active",
		References:     []AdvisoryRef{{URL: "https://example.com", Tags: []string{"patch"}}},
		SourceRevision: "CVE-2024-1234",
		SchemaVersion:  "cvelistV5",
	}

	if detail.ID != "test-id" {
		t.Errorf("ID = %q", detail.ID)
	}
	if len(detail.Aliases) != 2 {
		t.Errorf("Aliases = %d, want 2", len(detail.Aliases))
	}
	if len(detail.AffectedRanges) != 1 {
		t.Errorf("AffectedRanges = %d, want 1", len(detail.AffectedRanges))
	}
	if detail.AffectedRanges[0].Vendor != "acme" {
		t.Errorf("Vendor = %q, want 'acme'", detail.AffectedRanges[0].Vendor)
	}
	if len(detail.References) != 1 {
		t.Errorf("References = %d, want 1", len(detail.References))
	}
	if detail.References[0].URL != "https://example.com" {
		t.Errorf("URL = %q", detail.References[0].URL)
	}
}

func TestStalenessThreshold(t *testing.T) {
	if StalenessThreshold != 12*time.Hour {
		t.Errorf("StalenessThreshold = %v, want 12h", StalenessThreshold)
	}
}
