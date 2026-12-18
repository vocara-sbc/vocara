package handler

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"vocara/admin/internal/flowdoc"
	"vocara/admin/internal/previewclient"
	"vocara/admin/internal/service"
	bizerrors "vocara/pkg/errors"
	"vocara/pkg/response"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/google/uuid"
)

const defaultPreviewGraphTTL = 2 * time.Hour

type startFlowPreviewRequest struct {
	Graph        json.RawMessage `json:"graph"`
	EndpointType string          `json:"endpointType"`
	Callee       string          `json:"callee"`
	Caller       string          `json:"caller"`
	Gateway      string          `json:"gateway"`
	TimeoutSec   int             `json:"timeoutSec"`
}

type previewBinding struct {
	TenantID      uint64
	FlowID        string
	PreviewFlowID string
	Callee        string
	EndpointType  string
	CreatedAt     time.Time
}

// FlowPreviewHandler owns the in-memory mapping between JWT tenants, vocara
// flow IDs, temporary robot graphs and robotctl call IDs.
type FlowPreviewHandler struct {
	flowSvc        *service.RobotFlowService
	preview        *previewclient.Client
	previewTTL     time.Duration
	previewContext string

	previewMu    sync.Mutex
	previewCalls map[string]previewBinding
}

func NewFlowPreviewHandler(
	flowSvc *service.RobotFlowService,
	preview *previewclient.Client,
	ttl time.Duration,
	previewContext string,
) *FlowPreviewHandler {
	if ttl <= 0 {
		ttl = defaultPreviewGraphTTL
	}
	previewContext = strings.TrimSpace(previewContext)
	if previewContext == "" {
		previewContext = "robot"
	}
	return &FlowPreviewHandler{
		flowSvc:        flowSvc,
		preview:        preview,
		previewTTL:     ttl,
		previewContext: previewContext,
		previewCalls:   make(map[string]previewBinding),
	}
}

// Start validates the current canvas and originates one real phone call.
// Dial acceptance is not evidence that the callee rang, answered or completed
// the flow; those states come from robotctl/FreeSWITCH.
func (h *FlowPreviewHandler) Start(ctx context.Context, c *app.RequestContext) {
	if h.preview == nil || !h.preview.Configured() {
		previewServiceError(c, "电话预览内部服务尚未配置，请检查 admin 的 preview 配置")
		return
	}
	tenantID := GetTenantID(ctx, c)
	flowID := strings.TrimSpace(c.Param("flowId"))
	body := c.Request.Body()
	if len(body) == 0 || len(body) > flowdoc.MaxJSONBytes+16*1024 {
		response.FailParamError(c, "请求体为空或超过大小限制")
		return
	}
	var req startFlowPreviewRequest
	if err := json.Unmarshal(body, &req); err != nil {
		response.FailParamError(c, "预览请求 JSON 格式不正确")
		return
	}
	if _, err := h.flowSvc.GetDetail(ctx, tenantID, flowID); err != nil {
		response.Fail(c, WrapErr(err, "校验话术流程失败"))
		return
	}

	endpointType := strings.TrimSpace(req.EndpointType)
	if endpointType == "" {
		endpointType = "extension"
	}
	if endpointType != "extension" && endpointType != "gateway" {
		response.FailParamError(c, "呼叫方式必须是软电话分机或 SIP 中继")
		return
	}
	callee := strings.TrimSpace(req.Callee)
	if !validPreviewEndpointToken(callee) {
		response.FailParamError(c, "被叫号码或分机不合法，只允许 1-64 位数字、字母、+、_、-、.")
		return
	}
	caller := strings.TrimSpace(req.Caller)
	if caller != "" && !validPreviewEndpointToken(caller) {
		response.FailParamError(c, "主叫号码不合法，只允许数字、字母、+、_、-、.")
		return
	}
	gateway := strings.TrimSpace(req.Gateway)
	if endpointType == "gateway" && !validPreviewEndpointToken(gateway) {
		response.FailParamError(c, "SIP 中继模式必须填写合法的 gateway 名称")
		return
	}
	timeoutSec := req.TimeoutSec
	if timeoutSec == 0 {
		timeoutSec = 30
	}
	if timeoutSec < 5 || timeoutSec > 120 {
		response.FailParamError(c, "呼叫超时时间必须在 5-120 秒之间")
		return
	}
	if len(req.Graph) == 0 {
		response.FailParamError(c, "必须提供当前画布内容")
		return
	}

	previewFlowID := "preview-call-" + uuid.NewString()
	graph, err := flowdoc.Normalize(req.Graph, previewFlowID, "preview")
	if err != nil {
		response.FailParamError(c, "当前话术图校验失败: "+err.Error())
		return
	}
	if err := h.preview.RegisterGraph(ctx, previewFlowID, graph, h.previewTTL); err != nil {
		previewServiceError(c, "注册电话预览图失败: "+err.Error())
		return
	}

	dial, err := h.preview.Dial(ctx, previewclient.DialRequest{
		TaskID: "editor-phone-preview", TaskDataID: "editor-phone-preview",
		LineID: "editor-preview", FlowID: previewFlowID, FlowVersion: "preview",
		Callee: callee, Caller: caller, EndpointType: endpointType, Gateway: gateway,
		Context: h.previewContext, TimeoutSec: timeoutSec,
	})
	if err != nil {
		h.releasePreviewGraph(previewFlowID)
		previewServiceError(c, "发起预览呼叫失败: "+err.Error())
		return
	}
	h.rememberPreviewCall(dial.CallID, previewBinding{
		TenantID: tenantID, FlowID: flowID, PreviewFlowID: previewFlowID,
		Callee: callee, EndpointType: endpointType, CreatedAt: time.Now(),
	})
	response.OK(c, map[string]any{
		"callId": dial.CallID, "previewFlowId": previewFlowID, "state": dial.State,
		"callee": callee, "endpointType": endpointType,
	})
}

// GetStatus reads one call snapshot and releases the temporary graph at a
// terminal state. Unknown or expired bindings cannot be queried across tenants.
func (h *FlowPreviewHandler) GetStatus(ctx context.Context, c *app.RequestContext) {
	if h.preview == nil || !h.preview.Configured() {
		previewServiceError(c, "电话预览内部服务尚未配置")
		return
	}
	tenantID := GetTenantID(ctx, c)
	flowID := strings.TrimSpace(c.Param("flowId"))
	callID := strings.TrimSpace(c.Param("callId"))
	binding, ok := h.previewBinding(tenantID, flowID, callID)
	if !ok {
		response.FailParamError(c, "预览通话不存在、已清理，或不属于当前租户和话术")
		return
	}
	status, err := h.preview.Call(ctx, callID)
	if err != nil {
		previewServiceError(c, "读取呼叫状态失败: "+err.Error())
		return
	}
	result := map[string]any{
		"callId": status.CallID, "previewFlowId": binding.PreviewFlowID,
		"state": status.State, "hangupCause": status.HangupCause,
		"callee": status.Callee, "graphReleased": false,
	}
	if status.State == "closed" || status.State == "failed" {
		if err := h.preview.ReleaseGraph(ctx, binding.PreviewFlowID); err != nil {
			result["cleanupWarning"] = "通话已结束，但临时预览图释放失败；将等待自动过期: " + err.Error()
		} else {
			result["graphReleased"] = true
			h.forgetPreviewCall(callID)
		}
	}
	response.OK(c, result)
}

// Hangup terminates the preview call and always attempts graph cleanup.
func (h *FlowPreviewHandler) Hangup(ctx context.Context, c *app.RequestContext) {
	if h.preview == nil || !h.preview.Configured() {
		previewServiceError(c, "电话预览内部服务尚未配置")
		return
	}
	tenantID := GetTenantID(ctx, c)
	flowID := strings.TrimSpace(c.Param("flowId"))
	callID := strings.TrimSpace(c.Param("callId"))
	binding, ok := h.previewBinding(tenantID, flowID, callID)
	if !ok {
		response.FailParamError(c, "预览通话不存在、已清理，或不属于当前租户和话术")
		return
	}
	hangupErr := h.preview.Hangup(ctx, callID)
	releaseErr := h.preview.ReleaseGraph(ctx, binding.PreviewFlowID)
	if releaseErr == nil {
		h.forgetPreviewCall(callID)
	}
	if hangupErr != nil {
		previewServiceError(c, "挂断预览呼叫失败: "+hangupErr.Error())
		return
	}
	if releaseErr != nil {
		response.OK(c, map[string]any{
			"callId": callID, "state": "closed",
			"cleanupWarning": "挂断请求已受理，但临时预览图释放失败；将等待自动过期: " + releaseErr.Error(),
		})
		return
	}
	response.OK(c, map[string]any{"callId": callID, "state": "closed", "graphReleased": true})
}

func (h *FlowPreviewHandler) rememberPreviewCall(callID string, binding previewBinding) {
	h.previewMu.Lock()
	defer h.previewMu.Unlock()
	now := time.Now()
	for id, item := range h.previewCalls {
		if now.Sub(item.CreatedAt) > 24*time.Hour {
			delete(h.previewCalls, id)
		}
	}
	h.previewCalls[callID] = binding
}

func (h *FlowPreviewHandler) previewBinding(tenantID uint64, flowID, callID string) (previewBinding, bool) {
	h.previewMu.Lock()
	defer h.previewMu.Unlock()
	binding, ok := h.previewCalls[callID]
	if !ok || binding.TenantID != tenantID || binding.FlowID != flowID {
		return previewBinding{}, false
	}
	return binding, true
}

func (h *FlowPreviewHandler) forgetPreviewCall(callID string) {
	h.previewMu.Lock()
	defer h.previewMu.Unlock()
	delete(h.previewCalls, callID)
}

// releasePreviewGraph uses bounded background cleanup so a canceled dial
// request does not leave a temporary graph resident until TTL.
func (h *FlowPreviewHandler) releasePreviewGraph(flowID string) {
	if h.preview == nil || flowID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = h.preview.ReleaseGraph(ctx, flowID)
}

func previewServiceError(c *app.RequestContext, message string) {
	// Keep the HTTP status at 200 so the admin request interceptor displays the
	// actual robotctl/dialog-engine reason instead of a generic 500 message.
	response.Fail(c, bizerrors.NewBizErrorWithStatus(bizerrors.CodeNetworkError, message, 200))
}

func validPreviewEndpointToken(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || char == '+' || char == '_' ||
			char == '-' || char == '.' {
			continue
		}
		return false
	}
	return true
}
