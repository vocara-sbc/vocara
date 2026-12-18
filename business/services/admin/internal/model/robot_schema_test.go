package model

import (
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestRobotTenantBusinessCodeSchema(t *testing.T) {
	tests := []struct {
		name      string
		model     interface{}
		codeField string
	}{
		{name: "robot", model: &Robot{}, codeField: "robot_code"},
		{name: "flow", model: &RobotFlow{}, codeField: "flow_id"},
		{name: "outbound task", model: &OutboundTask{}, codeField: "task_code"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := schema.Parse(tt.model, &sync.Map{}, schema.NamingStrategy{})
			if err != nil {
				t.Fatalf("parse schema: %v", err)
			}
			tenant := s.LookUpField("tenant_id")
			code := s.LookUpField(tt.codeField)
			if tenant == nil || code == nil {
				t.Fatalf("tenant_id or %s is missing", tt.codeField)
			}
			for _, field := range []*schema.Field{tenant, code} {
				if got := field.TagSettings["UNIQUEINDEX"]; !strings.Contains(got, "uk_tenant_business_code") {
					t.Fatalf("%s unique index = %q, want uk_tenant_business_code", field.DBName, got)
				}
			}
		})
	}
}
