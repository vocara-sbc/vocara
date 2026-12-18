package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"vocara/admin/internal/model"
	"vocara/admin/internal/repository"
	bizerrors "vocara/pkg/errors"

	"github.com/google/uuid"
)

// RobotService validates robot-to-flow bindings and human handoff defaults.
type RobotService struct {
	robotRepo *repository.RobotRepository
	flowRepo  *repository.RobotFlowRepository
}

func NewRobotService() *RobotService {
	return &RobotService{
		robotRepo: repository.NewRobotRepository(),
		flowRepo:  repository.NewRobotFlowRepository(),
	}
}

type RobotSaveDTO struct {
	ID                  uint64 `json:"id"`
	RobotCode           string `json:"robot_code"`
	RobotName           string `json:"robot_name"`
	FlowID              string `json:"flow_id"`
	FlowVersionID       uint64 `json:"flow_version_id"`
	FlowVersion         string `json:"flow_version"`
	DefaultQueueID      uint64 `json:"default_queue_id"`
	DefaultSkillGroupID uint64 `json:"default_skill_group_id"`
	HandoffTimeoutSec   int    `json:"handoff_timeout_sec"`
	NoAgentAction       string `json:"no_agent_action"`
	NoAgentTarget       string `json:"no_agent_target"`
	Status              int    `json:"status"`
	Remark              string `json:"remark"`
}

type RobotItem struct {
	*model.Robot
	FlowName string `json:"flow_name,omitempty"`
}

func (s *RobotService) Page(ctx context.Context, tenantID uint64, q *repository.RobotPageQuery) ([]*RobotItem, int64, error) {
	robots, total, err := s.robotRepo.Page(ctx, tenantID, q)
	if err != nil {
		return nil, 0, err
	}
	flowNames, err := s.flowNameMap(ctx, tenantID)
	if err != nil {
		return nil, 0, err
	}
	items := make([]*RobotItem, 0, len(robots))
	for _, robot := range robots {
		items = append(items, &RobotItem{Robot: robot, FlowName: flowNames[robot.FlowID]})
	}
	return items, total, nil
}

func (s *RobotService) ListEnabled(ctx context.Context, tenantID uint64) ([]*RobotItem, error) {
	robots, err := s.robotRepo.ListEnabled(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	flowNames, err := s.flowNameMap(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	items := make([]*RobotItem, 0, len(robots))
	for _, robot := range robots {
		items = append(items, &RobotItem{Robot: robot, FlowName: flowNames[robot.FlowID]})
	}
	return items, nil
}

func (s *RobotService) GetByID(ctx context.Context, tenantID, id uint64) (*RobotItem, error) {
	robot, err := s.robotRepo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	flow, err := s.flowRepo.GetByFlowID(ctx, tenantID, robot.FlowID)
	if err != nil {
		return nil, err
	}
	return &RobotItem{Robot: robot, FlowName: flow.FlowName}, nil
}

func (s *RobotService) Create(ctx context.Context, tenantID uint64, dto *RobotSaveDTO) (*model.Robot, error) {
	robot := &model.Robot{}
	robot.TenantID = tenantID
	if err := s.applyDTO(ctx, tenantID, robot, dto, true); err != nil {
		return nil, err
	}
	exists, err := s.robotRepo.ExistsByField(ctx, tenantID, &model.Robot{}, "robot_code", robot.RobotCode, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, bizerrors.ErrParamInvalid.WithDetail("机器人编码已存在")
	}
	if err := s.robotRepo.Create(ctx, robot); err != nil {
		return nil, err
	}
	return robot, nil
}

func (s *RobotService) Update(ctx context.Context, tenantID uint64, dto *RobotSaveDTO) error {
	if dto.ID == 0 {
		return bizerrors.ErrParamInvalid.WithDetail("机器人ID不能为空")
	}
	robot, err := s.robotRepo.GetByID(ctx, tenantID, dto.ID)
	if err != nil {
		return err
	}
	if err := s.applyDTO(ctx, tenantID, robot, dto, false); err != nil {
		return err
	}
	return s.robotRepo.Update(ctx, robot)
}

func (s *RobotService) Delete(ctx context.Context, tenantID, id uint64) error {
	if _, err := s.robotRepo.GetByID(ctx, tenantID, id); err != nil {
		return err
	}
	inboundCount, err := s.robotRepo.CountInboundRoutes(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if inboundCount > 0 {
		return bizerrors.ErrParamInvalid.WithDetail("该机器人仍被接入号使用，请先修改接入号接待目标")
	}
	taskCount, err := s.robotRepo.CountTasks(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if taskCount > 0 {
		return bizerrors.ErrParamInvalid.WithDetail("该机器人已被外呼任务引用；请保留配置并停用，不能直接删除")
	}
	return s.robotRepo.Delete(ctx, tenantID, id)
}

func (s *RobotService) applyDTO(ctx context.Context, tenantID uint64, robot *model.Robot, dto *RobotSaveDTO, create bool) error {
	name := strings.TrimSpace(dto.RobotName)
	if name == "" {
		return bizerrors.ErrParamInvalid.WithDetail("机器人名称不能为空")
	}
	if utf8.RuneCountInString(name) > 100 {
		return bizerrors.ErrParamInvalid.WithDetail("机器人名称不能超过 100 个字符")
	}
	flowID := strings.TrimSpace(dto.FlowID)
	if flowID == "" {
		return bizerrors.ErrParamInvalid.WithDetail("请选择话术流程")
	}
	if _, err := s.flowRepo.GetByFlowID(ctx, tenantID, flowID); err != nil {
		if err == bizerrors.ErrNotFound {
			return bizerrors.ErrParamInvalid.WithDetail("所选话术流程不存在")
		}
		return err
	}
	var version *model.RobotFlowVersion
	var err error
	if dto.FlowVersionID > 0 {
		version, err = s.flowRepo.GetVersionByID(ctx, tenantID, dto.FlowVersionID)
	} else {
		if strings.TrimSpace(dto.FlowVersion) == "" {
			return bizerrors.ErrParamInvalid.WithDetail("请选择已发布的流程版本")
		}
		version, err = s.flowRepo.GetVersionByNo(ctx, tenantID, flowID, dto.FlowVersion)
	}
	if err != nil {
		if err == bizerrors.ErrNotFound {
			return bizerrors.ErrParamInvalid.WithDetail("所选流程版本不存在，请先发布或重新选择")
		}
		return err
	}
	if version.FlowID != flowID {
		return bizerrors.ErrParamInvalid.WithDetail("流程版本与所选流程不匹配")
	}
	if dto.DefaultQueueID > 0 {
		count, err := s.robotRepo.CountQueue(ctx, tenantID, dto.DefaultQueueID)
		if err != nil {
			return err
		}
		if count == 0 {
			return bizerrors.ErrParamInvalid.WithDetail("默认人工队列不存在")
		}
	}
	if dto.DefaultSkillGroupID > 0 {
		count, err := s.robotRepo.CountSkillGroup(ctx, tenantID, dto.DefaultSkillGroupID)
		if err != nil {
			return err
		}
		if count == 0 {
			return bizerrors.ErrParamInvalid.WithDetail("默认技能组不存在")
		}
	}
	action := strings.TrimSpace(dto.NoAgentAction)
	if action == "" {
		action = "hangup"
	}
	if action != "hangup" && action != "queue" && action != "extension" {
		return bizerrors.ErrParamInvalid.WithDetail("无可用座席策略只能是 hangup、queue 或 extension")
	}
	if action == "queue" && dto.DefaultQueueID == 0 {
		return bizerrors.ErrParamInvalid.WithDetail("转入默认队列时必须选择人工队列")
	}
	target := strings.TrimSpace(dto.NoAgentTarget)
	if action == "extension" && target == "" {
		return bizerrors.ErrParamInvalid.WithDetail("转接分机策略必须填写分机号")
	}
	if action != "extension" {
		target = ""
	}
	timeout := dto.HandoffTimeoutSec
	if timeout == 0 {
		timeout = 60
	}
	if timeout < 5 || timeout > 600 {
		return bizerrors.ErrParamInvalid.WithDetail("转人工等待超时应在 5 到 600 秒之间")
	}
	code := strings.TrimSpace(dto.RobotCode)
	if create {
		if code == "" {
			code = generateBusinessCode("ROBOT")
		}
		if len(code) > 50 || !validBusinessCode(code) {
			return bizerrors.ErrParamInvalid.WithDetail("机器人编码只能包含字母、数字、下划线和短横线，且不超过 50 个字符")
		}
		robot.RobotCode = code
	}
	robot.RobotName = name
	robot.FlowID = flowID
	robot.FlowVersionID = version.ID
	robot.FlowVersion = version.VersionNo
	robot.DefaultQueueID = dto.DefaultQueueID
	robot.DefaultSkillGroupID = dto.DefaultSkillGroupID
	robot.HandoffTimeoutSec = timeout
	robot.NoAgentAction = action
	robot.NoAgentTarget = target
	robot.Status = dto.Status
	if robot.Status != 0 {
		robot.Status = 1
	}
	robot.Remark = strings.TrimSpace(dto.Remark)
	return nil
}

func (s *RobotService) flowNameMap(ctx context.Context, tenantID uint64) (map[string]string, error) {
	flows, err := s.flowRepo.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(flows))
	for _, flow := range flows {
		result[flow.FlowID] = flow.FlowName
	}
	return result, nil
}

func generateBusinessCode(prefix string) string {
	suffix := strings.ToUpper(uuid.NewString()[:8])
	return prefix + time.Now().Format("20060102150405") + suffix
}

func validBusinessCode(code string) bool {
	for _, ch := range code {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			continue
		}
		return false
	}
	return code != ""
}
