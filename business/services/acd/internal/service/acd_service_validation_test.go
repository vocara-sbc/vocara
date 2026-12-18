package service

import (
	"context"
	"testing"
)

func TestEnqueueRequiresSkillGroup(t *testing.T) {
	svc := &acdService{}
	_, err := svc.Enqueue(context.Background(), &EnqueueRequest{
		CallID:  "call-without-skill",
		Caller:  "1000",
		QueueID: 2,
	})
	if err == nil {
		t.Fatal("enqueue with skillGroupId=0 must be rejected before reaching Redis")
	}
}
