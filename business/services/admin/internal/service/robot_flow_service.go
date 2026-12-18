package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"vocara/admin/internal/flowdoc"
	"vocara/admin/internal/model"
	"vocara/admin/internal/repository"
	bizerrors "vocara/pkg/errors"

	"github.com/google/uuid"
)

// RobotFlowService manages editable drafts and immutable published versions.
type RobotFlowService struct {
	flowRepo  *repository.RobotFlowRepository
	robotRepo *repository.RobotRepository
}

func NewRobotFlowService() *RobotFlowService {
	return &RobotFlowService{
		flowRepo:  repository.NewRobotFlowRepository(),
		robotRepo: repository.NewRobotRepository(),
	}
}

type FlowNameDTO struct {
	FlowName string `json:"flowName"`
}

type FlowDraftSaveDTO struct {
	FlowName string          `json:"flowName"`
	Graph    json.RawMessage `json:"graph"`
}

type FlowDetail struct {
	Flow  *model.RobotFlow `json:"flow"`
	Graph json.RawMessage  `json:"graph"`
}

type FlowPublishResult struct {
	Flow    *model.RobotFlow        `json:"flow"`
	Version *model.RobotFlowVersion `json:"version"`
}

type FlowVersionDetail struct {
	Version *model.RobotFlowVersion `json:"version"`
	Graph   json.RawMessage         `json:"graph"`
}

func (s *RobotFlowService) Page(ctx context.Context, tenantID uint64, q *repository.RobotFlowPageQuery) ([]*model.RobotFlow, int64, error) {
	return s.flowRepo.Page(ctx, tenantID, q)
}

func (s *RobotFlowService) List(ctx context.Context, tenantID uint64) ([]*model.RobotFlow, error) {
	return s.flowRepo.List(ctx, tenantID)
}

func (s *RobotFlowService) Create(ctx context.Context, tenantID uint64, dto *FlowNameDTO) (*FlowDetail, error) {
	name, err := normalizeFlowName(dto.FlowName)
	if err != nil {
		return nil, err
	}
	flowID := uuid.NewString()
	raw, err := flowdoc.Normalize(flowdoc.Default(flowID), flowID, "draft")
	if err != nil {
		return nil, bizerrors.ErrParamInvalid.WithDetail(err.Error())
	}
	flow := &model.RobotFlow{
		FlowID:   flowID,
		FlowName: name,
		Status:   "DRAFT",
	}
	flow.TenantID = tenantID
	draft := &model.RobotFlowDraft{
		TenantID:  tenantID,
		FlowID:    flowID,
		FlowName:  name,
		GraphJSON: string(raw),
		Revision:  1,
	}
	if err := s.flowRepo.CreateWithDraft(ctx, flow, draft); err != nil {
		return nil, err
	}
	return &FlowDetail{Flow: flow, Graph: json.RawMessage(raw)}, nil
}

func (s *RobotFlowService) GetDetail(ctx context.Context, tenantID uint64, flowID string) (*FlowDetail, error) {
	flow, err := s.flowRepo.GetByFlowID(ctx, tenantID, flowID)
	if err != nil {
		return nil, err
	}
	draft, err := s.flowRepo.GetDraft(ctx, tenantID, flowID)
	if err != nil {
		return nil, err
	}
	return &FlowDetail{Flow: flow, Graph: json.RawMessage(draft.GraphJSON)}, nil
}

func (s *RobotFlowService) SaveDraft(ctx context.Context, tenantID uint64, flowID string, dto *FlowDraftSaveDTO) (*FlowDetail, error) {
	flow, err := s.flowRepo.GetByFlowID(ctx, tenantID, flowID)
	if err != nil {
		return nil, err
	}
	name, err := normalizeFlowName(dto.FlowName)
	if err != nil {
		return nil, err
	}
	raw, err := flowdoc.Normalize(dto.Graph, flowID, "draft")
	if err != nil {
		return nil, bizerrors.ErrParamInvalid.WithDetail(err.Error())
	}
	flow.FlowName = name
	if err := s.flowRepo.UpdateDraft(ctx, flow, string(raw)); err != nil {
		return nil, err
	}
	return &FlowDetail{Flow: flow, Graph: json.RawMessage(raw)}, nil
}

func (s *RobotFlowService) Publish(ctx context.Context, tenantID, userID uint64, username, flowID string, dto *FlowDraftSaveDTO) (*FlowPublishResult, error) {
	flow, err := s.flowRepo.GetByFlowID(ctx, tenantID, flowID)
	if err != nil {
		return nil, err
	}
	name, err := normalizeFlowName(dto.FlowName)
	if err != nil {
		return nil, err
	}
	raw, err := flowdoc.Normalize(dto.Graph, flowID, "published")
	if err != nil {
		return nil, bizerrors.ErrParamInvalid.WithDetail(err.Error())
	}
	flow.FlowName = name
	version := &model.RobotFlowVersion{
		TenantID:      tenantID,
		FlowID:        flowID,
		FlowName:      name,
		PublishedBy:   userID,
		PublishedName: username,
		PublishedAt:   time.Now(),
	}
	if err := s.flowRepo.Publish(ctx, flow, string(raw), version); err != nil {
		return nil, err
	}
	return &FlowPublishResult{Flow: flow, Version: version}, nil
}

// GetPublishedInternal returns an immutable published snapshot for the call
// runtime. An empty version selects the latest published release.
func (s *RobotFlowService) GetPublishedInternal(ctx context.Context, flowID, versionNo string) (*model.RobotFlowVersion, error) {
	flowID = strings.TrimSpace(flowID)
	if flowID == "" || len(flowID) > 128 {
		return nil, bizerrors.ErrParamInvalid.WithDetail("flowId 不能为空或超过 128 个字符")
	}
	versionNo = strings.TrimSpace(versionNo)
	if len(versionNo) > 32 {
		return nil, bizerrors.ErrParamInvalid.WithDetail("version 超过 32 个字符")
	}
	return s.flowRepo.GetPublishedInternal(ctx, flowID, versionNo)
}

func (s *RobotFlowService) Duplicate(ctx context.Context, tenantID uint64, flowID string) (*FlowDetail, error) {
	_, err := s.flowRepo.GetByFlowID(ctx, tenantID, flowID)
	if err != nil {
		return nil, err
	}
	source, err := s.flowRepo.GetDraft(ctx, tenantID, flowID)
	if err != nil {
		return nil, err
	}
	newID := uuid.NewString()
	name := truncateFlowName(source.FlowName+" 副本", 128)
	raw, err := flowdoc.Normalize([]byte(source.GraphJSON), newID, "draft")
	if err != nil {
		return nil, bizerrors.ErrParamInvalid.WithDetail("原流程草稿无法复制：" + err.Error())
	}
	flow := &model.RobotFlow{FlowID: newID, FlowName: name, Status: "DRAFT"}
	flow.TenantID = tenantID
	draft := &model.RobotFlowDraft{TenantID: tenantID, FlowID: newID, FlowName: name, GraphJSON: string(raw), Revision: 1}
	if err := s.flowRepo.CreateWithDraft(ctx, flow, draft); err != nil {
		return nil, err
	}
	return &FlowDetail{Flow: flow, Graph: json.RawMessage(raw)}, nil
}

func (s *RobotFlowService) Delete(ctx context.Context, tenantID uint64, flowID string) error {
	if _, err := s.flowRepo.GetByFlowID(ctx, tenantID, flowID); err != nil {
		return err
	}
	// Robot references are checked by flow_id regardless of whether the robot
	// is currently enabled, to prevent silently breaking a disabled configuration.
	var robots []*model.Robot
	if err := s.robotRepo.ListAll(ctx, tenantID, &robots, "id DESC"); err != nil {
		return err
	}
	for _, robot := range robots {
		if robot.FlowID == flowID {
			return bizerrors.ErrParamInvalid.WithDetail("仍有机器人关联该话术流程，请先改绑其他流程")
		}
	}
	return s.flowRepo.Delete(ctx, tenantID, flowID)
}

func (s *RobotFlowService) ListVersions(ctx context.Context, tenantID uint64, flowID string) ([]*model.RobotFlowVersion, error) {
	if _, err := s.flowRepo.GetByFlowID(ctx, tenantID, flowID); err != nil {
		return nil, err
	}
	return s.flowRepo.ListVersions(ctx, tenantID, flowID)
}

func (s *RobotFlowService) GetVersionDetail(ctx context.Context, tenantID, id uint64) (*FlowVersionDetail, error) {
	version, err := s.flowRepo.GetVersionByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	return &FlowVersionDetail{Version: version, Graph: json.RawMessage(version.GraphJSON)}, nil
}

func normalizeFlowName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", bizerrors.ErrParamInvalid.WithDetail("流程名称不能为空")
	}
	if utf8.RuneCountInString(name) > 128 {
		return "", bizerrors.ErrParamInvalid.WithDetail("流程名称不能超过 128 个字符")
	}
	return name, nil
}

func truncateFlowName(name string, max int) string {
	runes := []rune(name)
	if len(runes) <= max {
		return name
	}
	return string(runes[:max])
}
