package memory

import (
	"errors"
	"testing"
)

func TestValidTransitions(t *testing.T) {
	tests := []struct {
		from    string
		to      string
		allowed bool
	}{
		{"hypothesis", "triaged", true},
		{"hypothesis", "confirmed", false},
		{"hypothesis", "rejected", false},
		{"triaged", "confirmed", true},
		{"triaged", "rejected", true},
		{"triaged", "hypothesis", false},
		{"confirmed", "remediated", true},
		{"confirmed", "archived", true},
		{"confirmed", "hypothesis", false},
		{"rejected", "archived", true},
		{"rejected", "confirmed", false},
		{"remediated", "hypothesis", false},
		{"archived", "hypothesis", false},
	}

	for _, tt := range tests {
		t.Run(tt.from+"->"+tt.to, func(t *testing.T) {
			allowed := validTransitions[tt.from]
			got := containsStr(allowed, tt.to)
			if got != tt.allowed {
				t.Errorf("transition %s -> %s: got allowed=%v, want %v", tt.from, tt.to, got, tt.allowed)
			}
		})
	}
}

func TestValidSeverities(t *testing.T) {
	valid := []string{"critical", "high", "medium", "low", "informational"}
	for _, sev := range valid {
		if !validSeverities[sev] {
			t.Errorf("expected %q to be a valid severity", sev)
		}
	}

	invalid := []string{"unknown", "CRITICAL", "High", "", "urgent"}
	for _, sev := range invalid {
		if validSeverities[sev] {
			t.Errorf("expected %q to be an invalid severity", sev)
		}
	}
}

func TestContainsStr(t *testing.T) {
	if !containsStr([]string{"a", "b", "c"}, "b") {
		t.Error("expected containsStr to find 'b'")
	}
	if containsStr([]string{"a", "b", "c"}, "d") {
		t.Error("expected containsStr to not find 'd'")
	}
	if containsStr(nil, "a") {
		t.Error("expected containsStr on nil to return false")
	}
	if containsStr([]string{}, "a") {
		t.Error("expected containsStr on empty to return false")
	}
}

func TestCreateFindingRequestSeverityValidation(t *testing.T) {
	store := &FindingStore{pool: nil}

	bad := "bogus"
	_, err := store.CreateFinding(nil, "principal-1", CreateFindingRequest{
		WorkspaceID: "ws-1",
		Summary:     "test",
		Severity:    &bad,
	})
	if err == nil {
		t.Fatal("expected error for invalid severity")
	}
	if !errors.Is(err, ErrInvalidSeverity) {
		t.Errorf("expected ErrInvalidSeverity, got: %v", err)
	}
}

func TestFindingFiltersDefaults(t *testing.T) {
	f := FindingFilters{}
	if len(f.Status) != 0 {
		t.Error("expected empty Status filter by default")
	}
	if len(f.Severity) != 0 {
		t.Error("expected empty Severity filter by default")
	}
	if f.EngagementID != nil {
		t.Error("expected nil EngagementID by default")
	}
}

func TestFindingStructZeroValue(t *testing.T) {
	var f Finding
	if f.ID != "" {
		t.Error("expected empty ID on zero value")
	}
	if f.Status != "" {
		t.Error("expected empty Status on zero value")
	}
	if f.EngagementID != nil {
		t.Error("expected nil EngagementID on zero value")
	}
	if f.ReviewedBy != nil {
		t.Error("expected nil ReviewedBy on zero value")
	}
}

func TestAllTransitionsHaveEntries(t *testing.T) {
	statuses := []string{"hypothesis", "triaged", "confirmed", "rejected"}
	for _, s := range statuses {
		if _, exists := validTransitions[s]; !exists {
			t.Errorf("missing transition entry for status %q", s)
		}
	}

	terminal := []string{"remediated", "archived"}
	for _, s := range terminal {
		if targets, exists := validTransitions[s]; exists && len(targets) > 0 {
			t.Errorf("terminal status %q should have no transitions, got %v", s, targets)
		}
	}
}
