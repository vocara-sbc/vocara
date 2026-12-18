package flowdoc

import "testing"

func TestValidateGlobalHandoff(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Document)
		wantErr bool
	}{
		{name: "valid cross-section transfer target"},
		{name: "disabled stale target is ignored", mutate: func(doc *Document) {
			doc.GlobalHandoff.Enabled = false
			doc.GlobalHandoff.TargetNodeID = "deleted"
		}},
		{name: "missing keywords", mutate: func(doc *Document) {
			doc.GlobalHandoff.Keywords = []string{" ", ""}
		}, wantErr: true},
		{name: "missing target section", mutate: func(doc *Document) {
			doc.GlobalHandoff.TargetSubAgentID = "missing"
		}, wantErr: true},
		{name: "missing target node", mutate: func(doc *Document) {
			doc.GlobalHandoff.TargetNodeID = "missing"
		}, wantErr: true},
		{name: "target is not transfer", mutate: func(doc *Document) {
			doc.GlobalHandoff.TargetSubAgentID = "main"
			doc.GlobalHandoff.TargetNodeID = "greet"
		}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := Document{
				EntrySubAgentID: "main",
				GlobalHandoff: &GlobalHandoff{
					Enabled: true, Keywords: []string{"转人工", "人工客服"},
					TargetSubAgentID: "human", TargetNodeID: "agent",
				},
				SubAgents: []SubAgent{
					{
						ID: "main", EntryNodeID: "greet",
						Nodes: []Node{{ID: "greet", Kind: "normal"}},
					},
					{
						ID: "human", EntryNodeID: "agent",
						Nodes: []Node{{
							ID: "agent", Kind: "transfer",
							TransferTarget: "vocara_robot_handoff_t1_q4_s4",
						}},
					},
				},
			}
			if tt.mutate != nil {
				tt.mutate(&doc)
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
