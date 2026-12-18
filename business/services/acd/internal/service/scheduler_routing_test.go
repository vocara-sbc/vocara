package service

import (
	"testing"

	"vocara/services/acd/internal/repository"
)

func TestResolveCallRoutingUsesEachCall(t *testing.T) {
	call := &repository.AllocateResult{
		CallID:       "call-1",
		TenantID:     3,
		SkillGroupID: 42,
		QueueID:      9,
	}
	tenantID, skillGroupID, err := resolveCallRouting(call)
	if err != nil {
		t.Fatalf("resolveCallRouting: %v", err)
	}
	if tenantID != "3" || skillGroupID != "42" {
		t.Fatalf("routing=(%q,%q), want (3,42)", tenantID, skillGroupID)
	}

	call.TenantID = 0
	tenantID, _, err = resolveCallRouting(call)
	if err != nil {
		t.Fatalf("zero tenant should default: %v", err)
	}
	if tenantID != "1" {
		t.Fatalf("tenantID=%q, want default 1", tenantID)
	}
}

func TestResolveCallRoutingRejectsMissingSkillGroup(t *testing.T) {
	for _, call := range []*repository.AllocateResult{
		nil,
		{CallID: "call-0", TenantID: 1, SkillGroupID: 0},
		{CallID: "call-negative", TenantID: 1, SkillGroupID: -1},
	} {
		if _, _, err := resolveCallRouting(call); err == nil {
			t.Fatalf("expected error for call %+v", call)
		}
	}
}
