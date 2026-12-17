package memory

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestObsContentDigest(t *testing.T) {
	data := json.RawMessage(`{"component":"lib","version":"1.0"}`)
	d1 := contentDigest(data)
	d2 := contentDigest(data)
	if d1 != d2 {
		t.Fatalf("digest not deterministic: %s vs %s", d1, d2)
	}
	if len(d1) != 64 {
		t.Fatalf("expected SHA-256 hex (64 chars), got %d chars", len(d1))
	}

	different := json.RawMessage(`{"component":"lib","version":"2.0"}`)
	d3 := contentDigest(different)
	if d1 == d3 {
		t.Fatal("different data produced same digest")
	}
}

func TestValidateRequiredFields(t *testing.T) {
	base := ImportRequest{
		WorkspaceID:   "ws-1",
		Producer:      "test",
		ExternalID:    "ext-1",
		SchemaVersion: "1.0",
		ObservedAt:    time.Now(),
		Data:          json.RawMessage(`{}`),
	}

	if err := validateRequiredFields(base); err != nil {
		t.Fatalf("valid request should not error: %v", err)
	}

	tests := []struct {
		name  string
		tweak func(r *ImportRequest)
	}{
		{"missing workspace_id", func(r *ImportRequest) { r.WorkspaceID = "" }},
		{"missing producer", func(r *ImportRequest) { r.Producer = "" }},
		{"missing external_id", func(r *ImportRequest) { r.ExternalID = "" }},
		{"missing schema_version", func(r *ImportRequest) { r.SchemaVersion = "" }},
		{"missing observed_at", func(r *ImportRequest) { r.ObservedAt = time.Time{} }},
		{"missing data", func(r *ImportRequest) { r.Data = nil }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := base
			tc.tweak(&r)
			err := validateRequiredFields(r)
			if err == nil {
				t.Fatal("expected error for missing field")
			}
			if !errors.Is(err, ErrMissingField) {
				t.Fatalf("expected ErrMissingField, got: %v", err)
			}
		})
	}
}

func TestImportResultStatus(t *testing.T) {
	r := ImportResult{
		ObservationID:  "obs-1",
		RevisionNumber: 1,
		Status:         "created",
	}
	if r.Status != "created" {
		t.Fatalf("expected created, got %s", r.Status)
	}
	if r.ObservationID != "obs-1" {
		t.Fatalf("expected obs-1, got %s", r.ObservationID)
	}
}

func TestObservationStructFields(t *testing.T) {
	now := time.Now()
	engID := "eng-1"
	assetID := "asset-1"
	revID := "rev-1"

	obs := Observation{
		ID:                "obs-1",
		WorkspaceID:       "ws-1",
		EngagementID:      &engID,
		AssetID:           &assetID,
		Producer:          "scanner",
		ExternalID:        "scan-001",
		CurrentRevisionID: &revID,
		Status:            "active",
		CreatedAt:         now,
	}

	if obs.ID != "obs-1" {
		t.Fatalf("expected obs-1, got %s", obs.ID)
	}
	if obs.EngagementID == nil || *obs.EngagementID != "eng-1" {
		t.Fatal("engagement_id mismatch")
	}
	if obs.AssetID == nil || *obs.AssetID != "asset-1" {
		t.Fatal("asset_id mismatch")
	}
}

func TestObservationRevisionStruct(t *testing.T) {
	now := time.Now()
	rev := ObservationRevision{
		ID:              "rev-1",
		ObservationID:   "obs-1",
		WorkspaceID:     "ws-1",
		RevisionNumber:  1,
		ContentDigest:   "abc123",
		Payload:         json.RawMessage(`{"key":"val"}`),
		ProducerVersion: strPtr("0.1.0"),
		ObservedAt:      now,
		ImportedAt:      now,
		ReviewStatus:    "unreviewed",
	}

	if rev.RevisionNumber != 1 {
		t.Fatalf("expected revision 1, got %d", rev.RevisionNumber)
	}
	if rev.ReviewStatus != "unreviewed" {
		t.Fatalf("expected unreviewed, got %s", rev.ReviewStatus)
	}
	if rev.ProducerVersion == nil || *rev.ProducerVersion != "0.1.0" {
		t.Fatal("producer_version mismatch")
	}
}

func TestImportRequestJsonTags(t *testing.T) {
	raw := `{"workspace_id":"ws","producer":"p","external_id":"e","observed_at":"2026-12-17T00:00:00Z","data":{},"idempotency_key":"k","schema_version":"1.0"}`
	var req ImportRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.WorkspaceID != "ws" {
		t.Fatalf("expected ws, got %s", req.WorkspaceID)
	}
	if req.IdempotencyKey != "k" {
		t.Fatalf("expected k, got %s", req.IdempotencyKey)
	}
}

func TestObservationFiltersStruct(t *testing.T) {
	status := "active"
	producer := "scanner"
	filters := ObservationFilters{
		Status:   &status,
		Producer: &producer,
	}
	if filters.Status == nil || *filters.Status != "active" {
		t.Fatal("status filter mismatch")
	}
	if filters.EngagementID != nil {
		t.Fatal("expected nil engagement_id")
	}
}

func TestNilIfEmpty(t *testing.T) {
	if nilIfEmpty("") != nil {
		t.Fatal("expected nil for empty string")
	}
	result := nilIfEmpty("hello")
	if result == nil || *result != "hello" {
		t.Fatal("expected pointer to hello")
	}
}

func TestCollectWarnings(t *testing.T) {
	req := ImportRequest{
		WorkspaceID:   "ws-1",
		Producer:      "test",
		ExternalID:    "ext-1",
		SchemaVersion: "1.0",
		ObservedAt:    time.Now(),
		Data:          json.RawMessage(`{}`),
	}
	w := collectWarnings(req)
	if len(w) != 0 {
		t.Fatalf("expected no warnings, got %d", len(w))
	}
}

func TestContentDigestConsistency(t *testing.T) {
	data1 := json.RawMessage(`{"a":1,"b":2}`)
	data2 := json.RawMessage(`{"a":1,"b":2}`)
	data3 := json.RawMessage(`{"b":2,"a":1}`)

	d1 := contentDigest(data1)
	d2 := contentDigest(data2)
	d3 := contentDigest(data3)

	if d1 != d2 {
		t.Fatal("same JSON bytes should produce same digest")
	}
	if d1 == d3 {
		t.Log("note: different key order produces different digest (expected for raw bytes)")
	}
}

func TestImportResultWarnings(t *testing.T) {
	r := ImportResult{
		ObservationID:  "obs-1",
		RevisionNumber: 1,
		Status:         "created",
		Warnings:       []string{"field ignored"},
	}
	if len(r.Warnings) != 1 || r.Warnings[0] != "field ignored" {
		t.Fatal("warnings mismatch")
	}
}

func TestImportResultJsonRoundtrip(t *testing.T) {
	r := ImportResult{
		ObservationID:  "obs-1",
		RevisionNumber: 2,
		Status:         "updated",
		Warnings:       []string{"w1"},
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var r2 ImportResult
	if err := json.Unmarshal(data, &r2); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if r2.Status != "updated" || r2.RevisionNumber != 2 {
		t.Fatalf("roundtrip mismatch: %+v", r2)
	}
}

func strPtr(s string) *string {
	return &s
}
