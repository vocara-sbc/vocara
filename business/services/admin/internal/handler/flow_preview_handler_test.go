package handler

import (
	"testing"
	"time"
)

func TestPreviewBindingIsScopedByTenantAndFlow(t *testing.T) {
	h := NewFlowPreviewHandler(nil, nil, time.Hour, "robot")
	h.rememberPreviewCall("call-1", previewBinding{
		TenantID: 1, FlowID: "flow-a", PreviewFlowID: "preview-a", CreatedAt: time.Now(),
	})

	if _, ok := h.previewBinding(1, "flow-a", "call-1"); !ok {
		t.Fatal("expected matching tenant and flow to find binding")
	}
	if _, ok := h.previewBinding(2, "flow-a", "call-1"); ok {
		t.Fatal("tenant mismatch must not expose preview call")
	}
	if _, ok := h.previewBinding(1, "flow-b", "call-1"); ok {
		t.Fatal("flow mismatch must not expose preview call")
	}
	if _, ok := h.previewBinding(1, "flow-a", "call-other"); ok {
		t.Fatal("unknown call must not be found")
	}

	h.forgetPreviewCall("call-1")
	if _, ok := h.previewBinding(1, "flow-a", "call-1"); ok {
		t.Fatal("forgotten call must not remain bound")
	}
}

func TestValidPreviewEndpointToken(t *testing.T) {
	for _, value := range []string{"6003", "+8613800138000", "carrier-gw_1.example"} {
		if !validPreviewEndpointToken(value) {
			t.Errorf("expected %q to be valid", value)
		}
	}
	for _, value := range []string{"", "6003;reboot", "1001@example.com", "号码"} {
		if validPreviewEndpointToken(value) {
			t.Errorf("expected %q to be rejected", value)
		}
	}
}
