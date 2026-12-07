package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"vocara/services/agentcenter/internal/model"
)

// newTestAgentService constructs an AgentService that uses only Redis paths; repositories are nil, so tests must not access DB paths.
func newTestAgentService(t *testing.T) (*AgentService, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	sessionSvc := NewSessionService(rdb, 120)
	svc := NewAgentService(nil, nil, nil, nil, sessionSvc, "test-secret", "test", 24, nil, nil)
	return svc, mr
}

// TestInternalEstablishSession_RecoverExisting verifies that recovering an existing session preserves its state and renews its TTL.
func TestInternalEstablishSession_RecoverExisting(t *testing.T) {
	svc, mr := newTestAgentService(t)
	ctx := context.Background()

	existing := &model.AgentSession{
		AgentID:   "1001",
		AgentName: "测试座席",
		TenantID:  "1",
		Status:    int(model.StatusReady),
		DnNumber:  "1001",
	}
	if err := svc.sessionSvc.SetSession(ctx, existing); err != nil {
		t.Fatalf("set session: %v", err)
	}
	mr.FastForward(30 * time.Second)

	got, err := svc.InternalEstablishSession(ctx, "1", "1001", "1001")
	if err != nil {
		t.Fatalf("establish: %v", err)
	}
	if got.GetStatus() != model.StatusReady {
		t.Fatalf("status = %v, want READY（幂等恢复不得重置状态）", got.GetStatus())
	}
	// The renewal should bring the TTL close to 120s rather than 90s.
	ttl := mr.TTL(svc.sessionSvc.SessionKey("1", "1001"))
	if ttl < 100*time.Second {
		t.Fatalf("ttl = %v, want >= 100s（应被续期）", ttl)
	}
}

// TestInternalRefreshSession_NotFound verifies that renewing a missing session returns a session-expired error.
func TestInternalRefreshSession_NotFound(t *testing.T) {
	svc, _ := newTestAgentService(t)
	err := svc.InternalRefreshSession(context.Background(), "1", "9999")
	if err == nil {
		t.Fatal("expect error for missing session")
	}
}

// TestInternalDeleteSession_Idempotent verifies that checkout succeeds idempotently when no session exists.
func TestInternalDeleteSession_Idempotent(t *testing.T) {
	svc, _ := newTestAgentService(t)
	if err := svc.InternalDeleteSession(context.Background(), "1", "9999"); err != nil {
		t.Fatalf("delete should be idempotent: %v", err)
	}
}

func TestApplySkillGroupsMovesReadyAgentBetweenIdleQueues(t *testing.T) {
	svc, mr := newTestAgentService(t)
	ctx := context.Background()
	const agentID = "1001"

	session := &model.AgentSession{
		AgentID:       agentID,
		TenantID:      "1",
		Status:        int(model.StatusReady),
		DnNumber:      "1001",
		SkillGroups:   []string{"1", "2"},
		LastReadyTime: 1700000000,
		CurrentCallID: "call-preserved",
	}
	if err := svc.sessionSvc.SetSession(ctx, session); err != nil {
		t.Fatalf("set session: %v", err)
	}
	for _, skillID := range []string{"1", "2"} {
		if err := svc.sessionSvc.AddIdle(ctx, skillID, agentID, session.LastReadyTime); err != nil {
			t.Fatalf("add idle %s: %v", skillID, err)
		}
	}
	if err := svc.sessionSvc.SetAgentSkills(ctx, agentID, []string{"1", "2"}); err != nil {
		t.Fatalf("set cached skills: %v", err)
	}

	// Duplicate, invalid and zero IDs must not create additional idle queues.
	if err := svc.ApplySkillGroups(ctx, "1", agentID, []string{"2", "3", "3", "0", "bad"}); err != nil {
		t.Fatalf("apply skills: %v", err)
	}

	assertIdleMembers(t, mr, "1", nil)
	assertIdleMembers(t, mr, "2", []string{agentID})
	assertIdleMembers(t, mr, "3", []string{agentID})
	score, err := mr.ZScore(PrefixAgentIdle+"3", agentID)
	if err != nil {
		t.Fatalf("read new idle score: %v", err)
	}
	if int64(score) != session.LastReadyTime {
		t.Fatalf("idle score=%v, want %d", score, session.LastReadyTime)
	}

	latest, err := svc.sessionSvc.GetSession(ctx, "1", agentID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	assertSortedStrings(t, latest.SkillGroups, []string{"2", "3"})
	if latest.CurrentCallID != "call-preserved" {
		t.Fatalf("currentCallId=%q, want call-preserved", latest.CurrentCallID)
	}
	cached, err := svc.sessionSvc.GetAgentSkills(ctx, agentID)
	if err != nil {
		t.Fatalf("get cached skills: %v", err)
	}
	assertSortedStrings(t, cached, []string{"2", "3"})
}

func TestApplySkillGroupsCanClearAllSkills(t *testing.T) {
	svc, mr := newTestAgentService(t)
	ctx := context.Background()
	const agentID = "1002"

	session := &model.AgentSession{
		AgentID:       agentID,
		TenantID:      "1",
		Status:        int(model.StatusReady),
		DnNumber:      "1002",
		SkillGroups:   []string{"8"},
		LastReadyTime: 1700000000,
	}
	if err := svc.sessionSvc.SetSession(ctx, session); err != nil {
		t.Fatalf("set session: %v", err)
	}
	if err := svc.sessionSvc.AddIdle(ctx, "8", agentID, session.LastReadyTime); err != nil {
		t.Fatalf("add idle: %v", err)
	}
	if err := svc.sessionSvc.SetAgentSkills(ctx, agentID, []string{"8"}); err != nil {
		t.Fatalf("set cached skills: %v", err)
	}

	if err := svc.ApplySkillGroups(ctx, "1", agentID, []string{}); err != nil {
		t.Fatalf("clear skills: %v", err)
	}
	assertIdleMembers(t, mr, "8", nil)
	latest, err := svc.sessionSvc.GetSession(ctx, "1", agentID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if len(latest.SkillGroups) != 0 {
		t.Fatalf("session skills=%v, want empty", latest.SkillGroups)
	}
	cached, err := svc.sessionSvc.GetAgentSkills(ctx, agentID)
	if err != nil {
		t.Fatalf("get cached skills: %v", err)
	}
	if len(cached) != 0 || mr.Exists(PrefixAgentSkills+agentID) {
		t.Fatalf("skill cache should be empty and removed, members=%v exists=%v", cached, mr.Exists(PrefixAgentSkills+agentID))
	}
}

func assertIdleMembers(t *testing.T, mr *miniredis.Miniredis, skillID string, want []string) {
	t.Helper()
	key := PrefixAgentIdle + skillID
	if !mr.Exists(key) {
		if len(want) != 0 {
			t.Fatalf("idle set %s missing, want %v", skillID, want)
		}
		return
	}
	got, err := mr.ZMembers(key)
	if err != nil {
		t.Fatalf("read idle set %s: %v", skillID, err)
	}
	assertSortedStrings(t, got, want)
}

func assertSortedStrings(t *testing.T, got, want []string) {
	t.Helper()
	got = slices.Clone(got)
	want = slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("values=%v, want %v", got, want)
	}
}
