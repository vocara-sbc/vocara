package service

import "testing"

func TestNormalizeSkillAssignItems(t *testing.T) {
	items, err := normalizeSkillAssignItems([]SkillAssignItem{
		{SkillGroupID: 2, SkillLevel: 0},
		{SkillGroupID: 1, SkillLevel: 3},
		{SkillGroupID: 2, SkillLevel: 5},
	})
	if err != nil {
		t.Fatalf("normalize returned error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2 after deduplication", len(items))
	}
	if items[0].SkillGroupID != 2 || items[0].SkillLevel != 5 {
		t.Fatalf("first item = %+v, want group 2 with default level 5", items[0])
	}
	if items[1].SkillGroupID != 1 || items[1].SkillLevel != 3 {
		t.Fatalf("second item = %+v, want group 1 level 3", items[1])
	}
}

func TestNormalizeSkillAssignItemsAllowsEmpty(t *testing.T) {
	items, err := normalizeSkillAssignItems(nil)
	if err != nil {
		t.Fatalf("empty assignment must be valid: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("len(items) = %d, want 0", len(items))
	}
}

func TestNormalizeSkillAssignItemsRejectsZeroID(t *testing.T) {
	if _, err := normalizeSkillAssignItems([]SkillAssignItem{{SkillLevel: 5}}); err == nil {
		t.Fatal("expected zero skill group ID to be rejected")
	}
}
