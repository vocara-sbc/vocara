// Package previewclient connects vocara-admin to robot dialog-engine's
// temporary preview graph registry and robotctl's controlled call API.
package previewclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Config contains internal service addresses and optional shared token.
type Config struct {
	DialogEngineURL string        `mapstructure:"dialog_engine_url"`
	RobotCtlURL     string        `mapstructure:"robotctl_url"`
	InternalToken   string        `mapstructure:"internal_token"`
	Timeout         time.Duration `mapstructure:"timeout"`
	CallGraphTTL    time.Duration `mapstructure:"call_graph_ttl"`
	Context         string        `mapstructure:"context"`
}

// Client is a small JSON-over-HTTP client for internal preview operations.
type Client struct {
	dialogEngineURL string
	robotCtlURL     string
	internalToken   string
	httpClient      *http.Client
}

// New builds a preview client. Empty URLs are allowed at startup so the rest
// of admin remains usable; preview start reports the configuration error.
func New(cfg Config) *Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		dialogEngineURL: strings.TrimRight(strings.TrimSpace(cfg.DialogEngineURL), "/"),
		robotCtlURL:     strings.TrimRight(strings.TrimSpace(cfg.RobotCtlURL), "/"),
		internalToken:   strings.TrimSpace(cfg.InternalToken),
		httpClient:      &http.Client{Timeout: timeout},
	}
}

// DialRequest is the controlled subset of robotctl's dial contract used by
// editor phone previews.
type DialRequest struct {
	TaskID       string `json:"taskId"`
	TaskDataID   string `json:"taskDataId"`
	LineID       string `json:"lineId"`
	FlowID       string `json:"flowId"`
	FlowVersion  string `json:"flowVersion"`
	Callee       string `json:"callee"`
	Caller       string `json:"caller"`
	EndpointType string `json:"endpointType"`
	Gateway      string `json:"gateway"`
	Context      string `json:"context"`
	TimeoutSec   int    `json:"timeoutSec"`
}

// DialResult contains the server-generated call ID.
type DialResult struct {
	CallID string `json:"callId"`
	State  string `json:"state"`
}

// CallStatus is the robotctl call snapshot returned to the editor.
type CallStatus struct {
	CallID      string `json:"callId"`
	FlowID      string `json:"flowId"`
	Callee      string `json:"callee"`
	Caller      string `json:"caller"`
	State       string `json:"state"`
	HangupCause string `json:"hangupCause,omitempty"`
}

type apiEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// RegisterGraph stores the editor's current graph under a unique preview flow ID.
func (c *Client) RegisterGraph(ctx context.Context, flowID string, graph []byte, ttl time.Duration) error {
	if !c.configured() {
		return fmt.Errorf("电话预览服务地址未配置")
	}
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	payload, err := json.Marshal(map[string]any{
		"flowId": flowID, "graph": json.RawMessage(graph), "ttlSeconds": int(ttl / time.Second),
	})
	if err != nil {
		return fmt.Errorf("编码预览图失败: %w", err)
	}
	return c.do(ctx, c.dialogEngineURL+"/internal/v1/preview/call-graph", http.MethodPost,
		payload, c.internalHeaders(), nil)
}

// ReleaseGraph removes a preview graph. A missing/expired graph is harmless.
func (c *Client) ReleaseGraph(ctx context.Context, flowID string) error {
	if !c.configured() {
		return nil
	}
	query := url.Values{"flowId": []string{flowID}}
	return c.do(ctx, c.dialogEngineURL+"/internal/v1/preview/call-graph?"+query.Encode(),
		http.MethodDelete, nil, c.internalHeaders(), nil)
}

// Dial asks robotctl to originate one real call.
func (c *Client) Dial(ctx context.Context, req DialRequest) (*DialResult, error) {
	if !c.configured() {
		return nil, fmt.Errorf("电话预览服务地址未配置")
	}
	var result DialResult
	if err := c.doJSON(ctx, c.robotCtlURL+"/internal/v1/dial", req, &result); err != nil {
		return nil, err
	}
	if strings.TrimSpace(result.CallID) == "" {
		return nil, fmt.Errorf("robotctl 未返回 callId")
	}
	return &result, nil
}

// Call reads the current call state from robotctl.
func (c *Client) Call(ctx context.Context, callID string) (*CallStatus, error) {
	if !c.configured() {
		return nil, fmt.Errorf("电话预览服务地址未配置")
	}
	query := url.Values{"callId": []string{callID}}
	var status CallStatus
	if err := c.do(ctx, c.robotCtlURL+"/internal/v1/call?"+query.Encode(),
		http.MethodGet, nil, nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// Hangup asks robotctl to terminate the call.
func (c *Client) Hangup(ctx context.Context, callID string) error {
	if !c.configured() {
		return fmt.Errorf("电话预览服务地址未配置")
	}
	return c.doJSON(ctx, c.robotCtlURL+"/internal/v1/hangup", map[string]string{
		"callId": callID, "cause": "NORMAL_CLEARING",
	}, nil)
}

func (c *Client) internalHeaders() http.Header {
	headers := make(http.Header)
	if c.internalToken != "" {
		headers.Set("X-Internal-Token", c.internalToken)
	}
	return headers
}

// Configured reports whether both required internal APIs are configured.
func (c *Client) Configured() bool {
	return c.configured()
}

func (c *Client) configured() bool {
	return c != nil && c.dialogEngineURL != "" && c.robotCtlURL != ""
}

func (c *Client) doJSON(ctx context.Context, endpoint string, request any, out any) error {
	payload, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("编码内部请求失败: %w", err)
	}
	return c.do(ctx, endpoint, http.MethodPost, payload, nil, out)
}

func (c *Client) do(ctx context.Context, endpoint, method string, payload []byte, headers http.Header, out any) error {
	var body io.Reader
	if len(payload) > 0 {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("内部服务地址不正确: %w", err)
	}
	if len(payload) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, values := range headers {
		for _, value := range values {
			req.Header.Set(key, value)
		}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("连接内部服务失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取内部服务响应失败: %w", err)
	}
	var envelope apiEnvelope
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return fmt.Errorf("内部服务返回了无法解析的响应（HTTP %d）", resp.StatusCode)
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || envelope.Code != 0 {
		message := strings.TrimSpace(envelope.Message)
		if message == "" {
			message = fmt.Sprintf("内部服务 HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("%s", message)
	}
	if out != nil && len(envelope.Data) > 0 {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("解析内部服务 data 失败: %w", err)
		}
	}
	return nil
}
