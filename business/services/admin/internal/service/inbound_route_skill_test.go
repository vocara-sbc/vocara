package service

import (
	"reflect"
	"testing"

	"vocara/admin/internal/model"
)

func TestParseQueueSkillIDs(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    []uint64
		wantErr bool
	}{
		{name: "empty", raw: "", want: nil},
		{name: "json numbers with duplicates", raw: "[3, 5, 3]", want: []uint64{3, 5}},
		{name: "json strings", raw: `["3","5"]`, want: []uint64{3, 5}},
		{name: "comma separated legacy", raw: "3,5", want: []uint64{3, 5}},
		{name: "chinese comma and whitespace", raw: "3， 5", want: []uint64{3, 5}},
		{name: "zero rejected", raw: "[3,0]", wantErr: true},
		{name: "invalid token rejected", raw: "3,abc", wantErr: true},
		{name: "malformed json rejected", raw: "[3,", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseQueueSkillIDs(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error=%v, wantErr=%v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ids=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestResolveRouteSkillGroup(t *testing.T) {
	queue := &model.Queue{QueueName: "客服队列", SkillIDs: "[8]"}

	got, err := resolveRouteSkillGroup(queue, 9)
	if err != nil || got != 9 {
		t.Fatalf("explicit skill=(%d,%v), want 9,nil", got, err)
	}

	got, err = resolveRouteSkillGroup(queue, 0)
	if err != nil || got != 8 {
		t.Fatalf("unique queue skill=(%d,%v), want 8,nil", got, err)
	}

	for _, multi := range []*model.Queue{
		{QueueName: "empty", SkillIDs: "[]"},
		{QueueName: "multi", SkillIDs: "[8,9]"},
	} {
		if _, err := resolveRouteSkillGroup(multi, 0); err == nil {
			t.Fatalf("expected explicit skill requirement for queue %+v", multi)
		}
	}

	if _, err := resolveRouteSkillGroup(nil, 0); err == nil {
		t.Fatal("expected nil queue to fail")
	}
}
