package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"vocara/pkg/config"
)

// mockLicense provides a license status stub.
type mockLicense struct {
	allowed bool
}

func (m mockLicense) OperationAllowed() bool { return m.allowed }

// newDialplanSvc creates the service under test with fixed node addresses.
func newDialplanSvc(allowed bool) *FSDialplanService {
	return NewFSDialplanService(mockLicense{allowed: allowed}, config.FSDialplanConfig{
		SBCPeer:       "172.16.1.13:5061",
		AgentExternal: "172.16.1.20:5080",
		Gateway:       "carrier",
	}, nil)
}

var extNameRe = regexp.MustCompile(`<extension name="([^"]+)"`)

// extNames extracts all extension names in document order.
func extNames(doc []byte) []string {
	matches := extNameRe.FindAllSubmatch(doc, -1)
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, string(m[1]))
	}
	return names
}

// assertContains asserts that the document contains a substring.
func assertContains(t *testing.T, doc []byte, sub string) {
	t.Helper()
	if !bytes.Contains(doc, []byte(sub)) {
		t.Errorf("文档缺少子串 %q\n文档:\n%s", sub, doc)
	}
}

// assertNotContains asserts that the document does not contain a substring.
func assertNotContains(t *testing.T, doc []byte, sub string) {
	t.Helper()
	if bytes.Contains(doc, []byte(sub)) {
		t.Errorf("文档不应含子串 %q\n文档:\n%s", sub, doc)
	}
}

// assertWellFormed asserts that the document is parseable XML.
func assertWellFormed(t *testing.T, doc []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(doc))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("XML 解析失败: %v\n文档:\n%s", err, doc)
		}
	}
}

func TestAgentDefault_Allowed(t *testing.T) {
	doc := newDialplanSvc(true).Render(NodeAgent, "default")

	want := []string{"acd_agent", "vocara_acd_agent", "agent_outbound"}
	if got := extNames(doc); !reflect.DeepEqual(got, want) {
		t.Fatalf("extension 顺序不符, got %v want %v", got, want)
	}

	// Direct extension dialing with multiple endpoints and the configured SBC address.
	assertContains(t, doc, `data="{absolute_codec_string=^^:PCMA:PCMU}user/$1,sofia/to-sbc/$1@172.16.1.13:5061"`)
	// ACD agent ringing with a custom delimiter, propagated variables, and timeout.
	assertContains(t, doc, `{^^;absolute_codec_string=^^:PCMA:PCMU;ignore_early_media=true`)
	assertContains(t, doc, `vocara_call_type=${vocara_call_type}`)
	assertContains(t, doc, `vocara_fs_instance=${vocara_fs_instance};call_timeout=30}user/$1`)
	// Agent outbound calling.
	assertContains(t, doc, `data="sofia/to-sbc/$1@172.16.1.13:5061"`)
}

func TestAgentDefault_Blocked(t *testing.T) {
	doc := newDialplanSvc(false).Render(NodeAgent, "default")

	want := []string{"acd_agent", "vocara_acd_agent", "agent_outbound_blocked"}
	if got := extNames(doc); !reflect.DeepEqual(got, want) {
		t.Fatalf("extension 顺序不符, got %v want %v", got, want)
	}

	// The outbound rule is replaced by a blocking extension.
	assertContains(t, doc, `data="hangup_cause=INCOMPATIBLE_DESTINATION"`)
	assertContains(t, doc, `<action application="hangup" data=""/>`)
	// Direct extension dialing, including its SBC endpoint, and agent ringing are unaffected.
	assertContains(t, doc, `user/$1,sofia/to-sbc/$1@172.16.1.13:5061`)
	assertContains(t, doc, `call_timeout=30}user/$1`)
}

func TestAgentPublic_UnaffectedByLicense(t *testing.T) {
	doc := newDialplanSvc(false).Render(NodeAgent, "public")

	if got := extNames(doc); !reflect.DeepEqual(got, []string{"vocara_inbound_did"}) {
		t.Fatalf("extension 不符, got %v", got)
	}
	assertContains(t, doc, `<action application="answer" data=""/>`)
	assertContains(t, doc, `data="vocara_did=$1"`)
	assertContains(t, doc, `vocara_robot_handoff_t\d+_q\d+_s\d+|vocara_robot_handoff_t\d+_r\d+`)
	assertContains(t, doc, `<action application="park" data=""/>`)
}

func TestSBCDefault_OrderAndBlock(t *testing.T) {
	allowed := newDialplanSvc(true).Render(NodeSBC, "default")
	if got := extNames(allowed); !reflect.DeepEqual(got,
		[]string{"vocara_robot_handoff", "vocara_local_ext", "vocara_outbound_carrier"}) {
		t.Fatalf("允许态 extension 不符, got %v", got)
	}
	// The four-digit extension rule precedes the carrier outbound rule.
	if i, j := bytes.Index(allowed, []byte("vocara_local_ext")),
		bytes.Index(allowed, []byte("vocara_outbound_carrier")); i > j {
		t.Fatal("分机规则必须在出局规则之前")
	}
	assertContains(t, allowed, `data="{absolute_codec_string=^^:PCMA:PCMU}user/$1"`)
	assertContains(t, allowed, `data="sofia/internal-to-agent/$1@172.16.1.20:5080"`)
	assertContains(t, allowed, `data="sofia/gateway/carrier/$1"`)

	blocked := newDialplanSvc(false).Render(NodeSBC, "default")
	if got := extNames(blocked); !reflect.DeepEqual(got,
		[]string{"vocara_robot_handoff", "vocara_local_ext", "vocara_outbound_carrier_blocked"}) {
		t.Fatalf("阻断态 extension 不符, got %v", got)
	}
	// Internal extensions remain available while the carrier gateway rule is blocked.
	assertContains(t, blocked, `data="{absolute_codec_string=^^:PCMA:PCMU}user/$1"`)
	assertContains(t, blocked, `data="hangup_cause=INCOMPATIBLE_DESTINATION"`)
	assertNotContains(t, blocked, `sofia/gateway/carrier/$1`)
}

func TestSBCPublic_UnaffectedByLicense(t *testing.T) {
	doc := newDialplanSvc(false).Render(NodeSBC, "public")

	if got := extNames(doc); !reflect.DeepEqual(got, []string{"vocara_inbound_carrier"}) {
		t.Fatalf("extension 不符, got %v", got)
	}
	assertContains(t, doc, `data="vocara_role=sbc"`)
	assertContains(t, doc, `data="vocara_fs_type=inbound"`)
	assertContains(t, doc, `data="sofia/internal-to-agent/$1@172.16.1.20:5080"`)
}

func TestSBCPublicRobotDIDPrecedesGenericBridge(t *testing.T) {
	routes := &mockRobotRouteDirectory{items: []*InboundRouteItem{
		{
			DID: "6000", TargetType: 2, RouteID: 4, RobotID: 7, TenantID: 1,
			RobotFlowID: "flow-uuid", RobotFlowVersion: "v2",
		},
		{
			DID: "6001", TargetType: 2, RouteID: 5,
		},
	}}
	svc := NewFSDialplanService(mockLicense{allowed: false}, config.FSDialplanConfig{
		AgentExternal: "172.16.1.20:5080",
	}, routes)
	doc := svc.Render(NodeSBC, "public")

	if got, want := extNames(doc), []string{"vocara_robot_inbound_4", "vocara_inbound_carrier"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("extension 顺序不符, got %v want %v", got, want)
	}
	assertContains(t, doc, `data="vocara_flow_id=flow-uuid"`)
	assertContains(t, doc, `data="vocara_flow_version=v2"`)
	assertContains(t, doc, `data="vocara_robot_reception=1"`)
	assertContains(t, doc, `data="send_silence_when_idle=-1"`)
	assertContains(t, doc, `<action application="answer" data=""/>`)
	assertContains(t, doc, `<action application="park" data=""/>`)

	robotStart := bytes.Index(doc, []byte(`<extension name="vocara_robot_inbound_4"`))
	robotEnd := bytes.Index(doc[robotStart:], []byte(`</extension>`))
	robotBlock := doc[robotStart : robotStart+robotEnd]
	if bytes.Contains(robotBlock, []byte("bridge")) {
		t.Fatal("robot DID must be answered and parked on SBC, not bridged to Agent")
	}
	if bytes.Index(robotBlock, []byte(`vocara_flow_id=flow-uuid`)) > bytes.Index(robotBlock, []byte(`application="answer"`)) {
		t.Fatal("robot flow variables must be set before CHANNEL_ANSWER")
	}
}

type mockRobotRouteDirectory struct {
	items []*InboundRouteItem
}

func (m *mockRobotRouteDirectory) ListInboundRoutes(_ context.Context) ([]*InboundRouteItem, error) {
	return m.items, nil
}

func TestSBCCarrierTest_UnaffectedByLicense(t *testing.T) {
	doc := newDialplanSvc(false).Render(NodeSBC, "carrier-test")

	if got := extNames(doc); !reflect.DeepEqual(got, []string{"carrier_test_deliver"}) {
		t.Fatalf("extension 不符, got %v", got)
	}
	assertContains(t, doc, `data="{absolute_codec_string=^^:PCMA:PCMU}user/1003"`)
}

func TestUnknownNodeOrContext(t *testing.T) {
	for _, tc := range [][2]string{
		{NodeAgent, "unknown"},
		{NodeSBC, "unknown"},
		{"other", "default"},
	} {
		doc := newDialplanSvc(true).Render(tc[0], tc[1])
		assertContains(t, doc, `result="not found"`)
	}
}

func TestXMLDeclarationAndWellFormed(t *testing.T) {
	docs := [][]byte{
		newDialplanSvc(true).Render(NodeAgent, "default"),
		newDialplanSvc(false).Render(NodeAgent, "default"),
		newDialplanSvc(false).Render(NodeAgent, "public"),
		newDialplanSvc(true).Render(NodeSBC, "default"),
		newDialplanSvc(false).Render(NodeSBC, "public"),
		newDialplanSvc(false).Render(NodeSBC, "carrier-test"),
		NotFoundDocument(),
	}
	for _, doc := range docs {
		// The XML declaration occupies the first line alone.
		if !bytes.HasPrefix(doc, []byte(xmlHeader)) {
			t.Fatalf("文档未以独占一行的 XML 声明开头:\n%s", doc)
		}
		if !strings.Contains(string(doc), "\n<document") {
			t.Fatalf("根元素应另起一行:\n%s", doc)
		}
		assertWellFormed(t, doc)
	}
}
