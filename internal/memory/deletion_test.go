package memory

import (
	"testing"
	"time"
)

func TestDeletionEntryFields(t *testing.T) {
	now := time.Now().UTC()
	wsID := "ws-001"
	actorID := "actor-001"

	entry := DeletionEntry{
		ID:          "del-001",
		ObjectKind:  "note",
		ObjectID:    "note-001",
		WorkspaceID: &wsID,
		Action:      "tombstone",
		EffectiveAt: now,
		ActorID:     &actorID,
		Sequence:    1,
		CreatedAt:   now,
	}

	if entry.ObjectKind != "note" {
		t.Errorf("expected ObjectKind 'note', got %q", entry.ObjectKind)
	}
	if entry.Action != "tombstone" {
		t.Errorf("expected Action 'tombstone', got %q", entry.Action)
	}
	if *entry.WorkspaceID != wsID {
		t.Errorf("expected WorkspaceID %q, got %q", wsID, *entry.WorkspaceID)
	}
	if *entry.ActorID != actorID {
		t.Errorf("expected ActorID %q, got %q", actorID, *entry.ActorID)
	}
}

func TestDeletionEntryNilOptionals(t *testing.T) {
	entry := DeletionEntry{
		ObjectKind:  "evidence",
		ObjectID:    "ev-001",
		WorkspaceID: nil,
		Action:      "key_destroyed",
		EffectiveAt: time.Now().UTC(),
		ActorID:     nil,
	}

	if entry.WorkspaceID != nil {
		t.Error("expected nil WorkspaceID")
	}
	if entry.ActorID != nil {
		t.Error("expected nil ActorID")
	}
}

func TestDeletionFiltersAllNil(t *testing.T) {
	filters := DeletionFilters{}
	if filters.ObjectKind != nil {
		t.Error("expected nil ObjectKind filter")
	}
	if filters.Action != nil {
		t.Error("expected nil Action filter")
	}
	if filters.After != nil {
		t.Error("expected nil After filter")
	}
}

func TestDeletionFiltersWithValues(t *testing.T) {
	kind := "note"
	action := "tombstone"
	after := time.Now().UTC()

	filters := DeletionFilters{
		ObjectKind: &kind,
		Action:     &action,
		After:      &after,
	}

	if *filters.ObjectKind != "note" {
		t.Errorf("expected ObjectKind 'note', got %q", *filters.ObjectKind)
	}
	if *filters.Action != "tombstone" {
		t.Errorf("expected Action 'tombstone', got %q", *filters.Action)
	}
	if !filters.After.Equal(after) {
		t.Errorf("expected After %v, got %v", after, *filters.After)
	}
}

func TestDeletionEntryAllActions(t *testing.T) {
	validActions := []string{"tombstone", "purge", "grant_revoked", "key_destroyed"}
	for _, action := range validActions {
		entry := DeletionEntry{
			ObjectKind:  "note",
			ObjectID:    "obj-001",
			Action:      action,
			EffectiveAt: time.Now().UTC(),
		}
		if entry.Action != action {
			t.Errorf("expected action %q, got %q", action, entry.Action)
		}
	}
}

func TestDeletionEntryAllObjectKinds(t *testing.T) {
	validKinds := []string{"note", "observation", "finding", "evidence", "grant", "key"}
	for _, kind := range validKinds {
		entry := DeletionEntry{
			ObjectKind:  kind,
			ObjectID:    "obj-001",
			Action:      "tombstone",
			EffectiveAt: time.Now().UTC(),
		}
		if entry.ObjectKind != kind {
			t.Errorf("expected kind %q, got %q", kind, entry.ObjectKind)
		}
	}
}
