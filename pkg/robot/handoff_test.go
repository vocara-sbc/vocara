package robot

import "testing"

func TestFormatAndParseHandoffTarget(t *testing.T) {
	want := HandoffTarget{TenantID: 1, QueueID: 7, SkillGroupID: 3}
	destination := FormatHandoffTarget(want)
	if got, ok := ParseHandoffTarget(destination); !ok || got != want {
		t.Fatalf("ParseHandoffTarget(%q) = (%+v, %v), want (%+v, true)", destination, got, ok, want)
	}
}

func TestParseHandoffTargetRejectsInvalidValues(t *testing.T) {
	invalid := []string{
		"s1",
		"vocara_agent_6001",
		FormatHandoffTarget(HandoffTarget{TenantID: 0, QueueID: 1, SkillGroupID: 1}),
		FormatHandoffTarget(HandoffTarget{TenantID: 1, QueueID: 0, SkillGroupID: 1}),
		FormatHandoffTarget(HandoffTarget{TenantID: 1, QueueID: 1, SkillGroupID: 0}),
		"vocara_robot_handoff_t1_q1_s1_extra",
	}
	for _, destination := range invalid {
		if got, ok := ParseHandoffTarget(destination); ok {
			t.Errorf("ParseHandoffTarget(%q) unexpectedly succeeded: %+v", destination, got)
		}
	}
}

func TestFormatAndParseRouteHandoffTarget(t *testing.T) {
	want := RouteHandoffTarget{TenantID: 2, RouteID: 19}
	destination := FormatRouteHandoffTarget(want)
	if got, ok := ParseRouteHandoffTarget(destination); !ok || got != want {
		t.Fatalf("ParseRouteHandoffTarget(%q) = (%+v, %v), want (%+v, true)", destination, got, ok, want)
	}
	if _, ok := ParseHandoffTarget(destination); ok {
		t.Fatalf("route target %q must not parse as queue/skill target", destination)
	}

	invalid := []string{
		FormatRouteHandoffTarget(RouteHandoffTarget{TenantID: 0, RouteID: 1}),
		FormatRouteHandoffTarget(RouteHandoffTarget{TenantID: 1, RouteID: 0}),
		"vocara_robot_handoff_t1_r1_extra",
	}
	for _, raw := range invalid {
		if got, ok := ParseRouteHandoffTarget(raw); ok {
			t.Errorf("ParseRouteHandoffTarget(%q) unexpectedly succeeded: %+v", raw, got)
		}
	}
}

func TestIsHandoffDestinationIncludesMalformedReservedPrefix(t *testing.T) {
	if !IsHandoffDestination(HandoffPrefix + "bad") {
		t.Fatal("malformed handoff destination with reserved prefix must be recognized")
	}
	if IsHandoffDestination("s1") {
		t.Fatal("plain skill code is not a handoff destination")
	}
}
