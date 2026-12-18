// Package flowdoc validates and normalizes the dialog-engine graph document
// accepted by the management API. Unknown fields and advanced node payloads
// are preserved as raw JSON rather than reconstructed from a narrow DTO.
package flowdoc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"vocara/pkg/robot"
)

const MaxJSONBytes = 4 << 20

// Document is the subset used for referential validation.
type Document struct {
	FlowID          string         `json:"flowId"`
	Version         string         `json:"version"`
	EntrySubAgentID string         `json:"entrySubAgentId"`
	GlobalHandoff   *GlobalHandoff `json:"globalHandoff"`
	SubAgents       []SubAgent     `json:"subAgents"`
}

// GlobalHandoff routes matching speech from every interactive node to an
// existing transfer node, optionally in another sub-agent.
type GlobalHandoff struct {
	Enabled          bool     `json:"enabled"`
	Keywords         []string `json:"keywords"`
	Aliases          []string `json:"aliases,omitempty"`
	TargetSubAgentID string   `json:"targetSubAgentId"`
	TargetNodeID     string   `json:"targetNodeId"`
}

// SubAgent is a graph section.
type SubAgent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	EntryNodeID string `json:"entryNodeId"`
	Nodes       []Node `json:"nodes"`
	Edges       []Edge `json:"edges"`
	GlobalEdges []Edge `json:"globalEdges"`
}

// Node contains the fields needed to validate the currently supported kinds.
type Node struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	TargetNodeID   string `json:"targetNodeId"`
	TransferTarget string `json:"transferTarget"`
	PromptTemplate string `json:"promptTemplate"`
	TargetSubAgent string `json:"targetSubAgentId"`
}

// Edge describes a transition between nodes.
type Edge struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Intents []string `json:"intents"`
}

// Default returns a small, valid flow used when creating a new record. The
// first business node is also the entry node; dedicated launch/end vertices
// are optional legacy constructs and are not created for new flows.
func Default(flowID string) []byte {
	doc := map[string]any{
		"flowId": flowID, "version": "draft", "entrySubAgentId": "main",
		"subAgents": []any{
			map[string]any{
				"id": "main", "name": "主流程", "entryNodeId": "greet",
				"nodes": []any{
					map[string]any{
						"id": "greet", "name": "问候", "kind": "normal",
						"sentences": []any{map[string]any{"type": 0, "text": "你好，欢迎使用智能语音服务。请告诉我你需要什么帮助。"}},
					},
				},
				"edges": []any{},
			},
		},
	}
	raw, _ := json.Marshal(doc)
	return raw
}

// Normalize verifies a graph and replaces only flowId/version at the top level.
// All other top-level raw messages, including unknown advanced fields, remain
// byte-for-byte inside the enclosing JSON after encoding.
func Normalize(raw []byte, flowID, version string) ([]byte, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("流程 JSON 不能为空")
	}
	if len(raw) > MaxJSONBytes {
		return nil, fmt.Errorf("流程 JSON 不能超过 4 MiB")
	}
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("流程 JSON 格式不正确：%w", err)
	}
	if len(doc.SubAgents) == 0 && bytes.Contains(raw, []byte("conditionLinks")) {
		return nil, fmt.Errorf("这是旧版递归话术树，当前管理台使用 subAgents/nodes/edges 图结构；请先使用转换工具或保留原 JSON")
	}
	if err := validate(&doc); err != nil {
		return nil, err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("流程顶层必须是 JSON 对象")
	}
	flowIDRaw, _ := json.Marshal(flowID)
	versionRaw, _ := json.Marshal(version)
	fields["flowId"] = flowIDRaw
	fields["version"] = versionRaw
	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("规范化流程 JSON 失败：%w", err)
	}
	return out, nil
}

// SetVersion replaces only the top-level version while preserving graph JSON.
func SetVersion(raw []byte, version string) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("流程顶层必须是 JSON 对象")
	}
	versionRaw, _ := json.Marshal(version)
	fields["version"] = versionRaw
	return json.Marshal(fields)
}

func validate(doc *Document) error {
	if len(doc.SubAgents) == 0 {
		return fmt.Errorf("流程至少需要一个 subAgents 分区")
	}
	subIDs := make(map[string]struct{}, len(doc.SubAgents))
	for _, sub := range doc.SubAgents {
		if strings.TrimSpace(sub.ID) == "" {
			return fmt.Errorf("存在没有 id 的流程分区")
		}
		if _, exists := subIDs[sub.ID]; exists {
			return fmt.Errorf("流程分区 id 重复：%s", sub.ID)
		}
		subIDs[sub.ID] = struct{}{}
		if err := validateSubAgent(sub); err != nil {
			return err
		}
	}
	if _, ok := subIDs[doc.EntrySubAgentID]; !ok {
		return fmt.Errorf("入口分区 entrySubAgentId=%q 不存在", doc.EntrySubAgentID)
	}
	return validateGlobalHandoff(doc)
}

func validateGlobalHandoff(doc *Document) error {
	handoff := doc.GlobalHandoff
	if handoff == nil || !handoff.Enabled {
		return nil
	}
	hasKeyword := false
	for _, keyword := range handoff.Keywords {
		if strings.TrimSpace(keyword) != "" {
			hasKeyword = true
			break
		}
	}
	if !hasKeyword {
		return fmt.Errorf("全局转人工至少需要一个关键词")
	}
	for _, sub := range doc.SubAgents {
		if sub.ID != handoff.TargetSubAgentID {
			continue
		}
		for _, node := range sub.Nodes {
			if node.ID != handoff.TargetNodeID {
				continue
			}
			if node.Kind != "transfer" {
				return fmt.Errorf("全局转人工目标节点 %s 必须是转人工节点", node.ID)
			}
			return nil
		}
		return fmt.Errorf("全局转人工目标节点 %s 不存在", handoff.TargetNodeID)
	}
	return fmt.Errorf("全局转人工目标分区 %s 不存在", handoff.TargetSubAgentID)
}

func validateSubAgent(sub SubAgent) error {
	nodes := make(map[string]Node, len(sub.Nodes))
	for _, node := range sub.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			return fmt.Errorf("分区 %s 存在没有 id 的节点", sub.ID)
		}
		if _, exists := nodes[node.ID]; exists {
			return fmt.Errorf("分区 %s 的节点 id 重复：%s", sub.ID, node.ID)
		}
		nodes[node.ID] = node
		switch node.Kind {
		case "launch", "normal", "llm", "expert_agent", "transfer", "end":
		default:
			return fmt.Errorf("节点 %s 的 kind=%q 不受当前对话引擎支持", node.ID, node.Kind)
		}
		if node.Kind == "launch" && node.TargetNodeID == "" {
			return fmt.Errorf("入口节点 %s 缺少 targetNodeId", node.ID)
		}
		if node.Kind == "transfer" {
			target := strings.TrimSpace(node.TransferTarget)
			if target == "" {
				return fmt.Errorf("转人工节点 %s 缺少 transferTarget", node.ID)
			}
			if _, ok := robot.ParseHandoffTarget(target); !ok {
				return fmt.Errorf("转人工节点 %s 的 transferTarget 必须是完整的人工队列和技能组目标", node.ID)
			}
		}
		if node.Kind == "llm" && strings.TrimSpace(node.PromptTemplate) == "" {
			return fmt.Errorf("LLM 节点 %s 缺少 promptTemplate", node.ID)
		}
		if node.Kind == "expert_agent" && strings.TrimSpace(node.TargetSubAgent) == "" {
			return fmt.Errorf("专家节点 %s 缺少 targetSubAgentId", node.ID)
		}
	}
	if _, ok := nodes[sub.EntryNodeID]; !ok {
		return fmt.Errorf("分区 %s 的入口节点 %q 不存在", sub.ID, sub.EntryNodeID)
	}
	for _, node := range nodes {
		if node.Kind == "launch" {
			if _, ok := nodes[node.TargetNodeID]; !ok {
				return fmt.Errorf("入口节点指向的 %s 不存在", node.TargetNodeID)
			}
		}
	}
	edgeIDs := make(map[string]struct{})
	checkEdges := func(edges []Edge) error {
		for _, edge := range edges {
			if strings.TrimSpace(edge.ID) == "" {
				return fmt.Errorf("分区 %s 存在没有 id 的连线", sub.ID)
			}
			if _, exists := edgeIDs[edge.ID]; exists {
				return fmt.Errorf("分区 %s 的连线 id 重复：%s", sub.ID, edge.ID)
			}
			edgeIDs[edge.ID] = struct{}{}
			if _, ok := nodes[edge.From]; !ok {
				return fmt.Errorf("连线 %s 的起点节点 %s 不存在", edge.ID, edge.From)
			}
			if _, ok := nodes[edge.To]; !ok {
				return fmt.Errorf("连线 %s 的终点节点 %s 不存在", edge.ID, edge.To)
			}
			switch edge.Kind {
			case "match", "silence", "non_silence", "rejected", "fallback", "expert_agent_complete":
			default:
				return fmt.Errorf("连线 %s 的 kind=%q 不受支持", edge.ID, edge.Kind)
			}
			if edge.Kind == "match" && len(edge.Intents) == 0 {
				return fmt.Errorf("关键词连线 %s 至少需要一个关键词", edge.ID)
			}
		}
		return nil
	}
	if err := checkEdges(sub.Edges); err != nil {
		return err
	}
	return checkEdges(sub.GlobalEdges)
}
