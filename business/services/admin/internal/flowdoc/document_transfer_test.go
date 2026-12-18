package flowdoc

import "testing"

func TestValidateTransferTarget(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		wantErr bool
	}{
		{name: "complete queue and skill", target: "vocara_robot_handoff_t1_q4_s4"},
		{name: "empty", target: "", wantErr: true},
		{name: "route handoff is no longer an editor target", target: "vocara_robot_handoff_t1_r4", wantErr: true},
		{name: "direct extension", target: "6001", wantErr: true},
		{name: "missing skill", target: "vocara_robot_handoff_t1_q4_s0", wantErr: true},
		{name: "malformed", target: "vocara_robot_handoff_t1_q4", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := Document{
				EntrySubAgentID: "main",
				SubAgents: []SubAgent{{
					ID:          "main",
					EntryNodeID: "transfer",
					Nodes: []Node{{
						ID:             "transfer",
						Name:           "转人工",
						Kind:           "transfer",
						TransferTarget: tt.target,
					}},
				}},
			}
			err := validate(&doc)
			if tt.wantErr && err == nil {
				t.Fatal("expected validation error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}
