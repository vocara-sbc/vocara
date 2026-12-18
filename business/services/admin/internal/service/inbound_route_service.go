package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"vocara/admin/internal/model"
	"vocara/admin/internal/repository"
	"vocara/pkg/errors"
	"vocara/pkg/eventbus"
	"vocara/pkg/logger"

	"go.uber.org/zap"
)

// InboundRouteService provides inbound reception configuration operations.
type InboundRouteService struct {
	routeRepo *repository.InboundRouteRepository
	queueRepo *repository.QueueRepository
	robotRepo *repository.RobotRepository
	// eventPub optionally publishes events so callctrl refreshes its inbound route cache immediately.
	eventPub eventbus.Publisher
}

// NewInboundRouteService creates an inbound reception service.
func NewInboundRouteService() *InboundRouteService {
	return &InboundRouteService{
		routeRepo: repository.NewInboundRouteRepository(),
		queueRepo: repository.NewQueueRepository(),
		robotRepo: repository.NewRobotRepository(),
	}
}

// SetEventPublisher sets the event publisher; nil disables publishing and relies on callctrl's periodic refresh.
func (s *InboundRouteService) SetEventPublisher(pub eventbus.Publisher) {
	s.eventPub = pub
}

// publishRouteChange asynchronously publishes an inbound route change and logs failures without interrupting the main flow.
func (s *InboundRouteService) publishRouteChange(tenantID uint64, action, businessNumber string) {
	if s.eventPub == nil {
		return
	}
	evt := eventbus.NewEvent(eventbus.EventInboundRouteChange, tenantID, "admin", map[string]interface{}{
		"action": action,
		"did":    businessNumber,
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.eventPub.Publish(ctx, evt); err != nil {
			logger.Warn("publish inbound_route.change failed",
				zap.String("action", action),
				zap.String("businessNumber", businessNumber),
				zap.Error(err))
		}
	}()
}

// InboundRouteSaveDTO contains an inbound reception creation request.
type InboundRouteSaveDTO struct {
	RouteName      string `json:"route_name"`
	RouteCode      string `json:"route_code"`
	DID            string `json:"did"`
	WelcomeSound   string `json:"welcome_sound"`
	WaitSound      string `json:"wait_sound"`
	QueueID        uint64 `json:"queue_id"`
	SkillGroupID   uint64 `json:"skill_group_id"`
	TargetType     int    `json:"target_type"`
	RobotID        uint64 `json:"robot_id"`
	WorkTimeType   int    `json:"work_time_type"`
	WorkTimeConfig string `json:"work_time_config"`
	HolidayIDs     string `json:"holiday_ids"`
	OffWorkType    int    `json:"off_work_type"`
	OffWorkValue   string `json:"off_work_value"`
	OffWorkSound   string `json:"off_work_sound"`
	Sort           int    `json:"sort"`
	Status         int    `json:"status"`
	Remark         string `json:"remark"`
}

// InboundRouteUpdateDTO contains an inbound reception update request.
type InboundRouteUpdateDTO struct {
	ID             uint64 `json:"id"`
	RouteName      string `json:"route_name"`
	DID            string `json:"did"`
	WelcomeSound   string `json:"welcome_sound"`
	WaitSound      string `json:"wait_sound"`
	QueueID        uint64 `json:"queue_id"`
	SkillGroupID   uint64 `json:"skill_group_id"`
	TargetType     int    `json:"target_type"`
	RobotID        uint64 `json:"robot_id"`
	WorkTimeType   int    `json:"work_time_type"`
	WorkTimeConfig string `json:"work_time_config"`
	HolidayIDs     string `json:"holiday_ids"`
	OffWorkType    int    `json:"off_work_type"`
	OffWorkValue   string `json:"off_work_value"`
	OffWorkSound   string `json:"off_work_sound"`
	Sort           int    `json:"sort"`
	Status         int    `json:"status"`
	Remark         string `json:"remark"`
}

// InboundRouteItem is the internal API inbound route structure returned to callctrl.
type InboundRouteItem struct {
	DID                 string `json:"did"`
	QueueID             int64  `json:"queue_id"`
	SkillGroupID        int64  `json:"skill_group_id"`
	TenantID            uint64 `json:"tenant_id"`
	RouteID             uint64 `json:"route_id"`
	TargetType          int    `json:"target_type"`
	RobotID             uint64 `json:"robot_id"`
	RobotFlowID         string `json:"robot_flow_id,omitempty"`
	RobotFlowVersionID  uint64 `json:"robot_flow_version_id,omitempty"`
	RobotFlowVersion    string `json:"robot_flow_version,omitempty"`
	RobotDefaultQueueID uint64 `json:"robot_default_queue_id,omitempty"`
	RobotDefaultSkillID uint64 `json:"robot_default_skill_group_id,omitempty"`
	HandoffTimeoutSec   int    `json:"handoff_timeout_sec,omitempty"`
	NoAgentAction       string `json:"no_agent_action,omitempty"`
	NoAgentTarget       string `json:"no_agent_target,omitempty"`
}

// ListInboundRoutes returns enabled inbound reception DID routes across all tenants for the internal API.
func (s *InboundRouteService) ListInboundRoutes(ctx context.Context) ([]*InboundRouteItem, error) {
	admits, err := s.routeRepo.ListInboundEnabled(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]*InboundRouteItem, 0, len(admits))
	for _, a := range admits {
		targetType := a.TargetType
		if targetType == 0 {
			targetType = 1
		}
		item := &InboundRouteItem{
			DID:        a.DID,
			TenantID:   a.TenantID,
			RouteID:    a.ID,
			TargetType: targetType,
			RobotID:    a.RobotID,
		}
		if targetType == 2 {
			robot, robotErr := s.robotRepo.GetByID(ctx, a.TenantID, a.RobotID)
			if robotErr != nil {
				logger.WarnCtx(ctx, "robot inbound route has no usable robot",
					zap.Uint64("route_id", a.ID), zap.String("did", a.DID),
					zap.Uint64("robot_id", a.RobotID), zap.Error(robotErr))
			} else if robot.Status != 1 {
				logger.WarnCtx(ctx, "robot inbound route references a disabled robot",
					zap.Uint64("route_id", a.ID), zap.Uint64("robot_id", a.RobotID))
			} else {
				item.RobotFlowID = robot.FlowID
				item.RobotFlowVersionID = robot.FlowVersionID
				item.RobotFlowVersion = robot.FlowVersion
				item.RobotDefaultQueueID = robot.DefaultQueueID
				item.RobotDefaultSkillID = robot.DefaultSkillGroupID
				item.HandoffTimeoutSec = robot.HandoffTimeoutSec
				item.NoAgentAction = robot.NoAgentAction
				item.NoAgentTarget = robot.NoAgentTarget
			}
			items = append(items, item)
			continue
		}

		skillGroupID := a.SkillGroupID
		if skillGroupID == 0 && a.QueueID > 0 {
			// Older routes allowed an empty skill group. A queue with exactly
			// one skill gives an unambiguous repair without silently choosing
			// the first skill of a multi-skill queue.
			if queue, queueErr := s.queueRepo.GetByID(ctx, a.TenantID, a.QueueID); queueErr == nil {
				if resolved, resolveErr := resolveRouteSkillGroup(queue, 0); resolveErr == nil {
					skillGroupID = resolved
				} else {
					logger.WarnCtx(ctx, "inbound route has no usable skill group",
						zap.Uint64("route_id", a.ID),
						zap.String("did", a.DID),
						zap.Uint64("queue_id", a.QueueID),
						zap.Error(resolveErr))
				}
			} else {
				logger.WarnCtx(ctx, "load queue for inbound route failed",
					zap.Uint64("route_id", a.ID),
					zap.Uint64("queue_id", a.QueueID),
					zap.Error(queueErr))
			}
		}
		item.QueueID = int64(a.QueueID)
		item.SkillGroupID = int64(skillGroupID)
		items = append(items, item)
	}
	return items, nil
}

// HolidaySaveDTO contains a holiday creation request.
type HolidaySaveDTO struct {
	HolidayName string `json:"holiday_name"`
	HolidayType int    `json:"holiday_type"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	TimeConfig  string `json:"time_config"`
	Status      int    `json:"status"`
	Remark      string `json:"remark"`
}

// HolidayUpdateDTO contains a holiday update request.
type HolidayUpdateDTO struct {
	ID          uint64 `json:"id"`
	HolidayName string `json:"holiday_name"`
	HolidayType int    `json:"holiday_type"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	TimeConfig  string `json:"time_config"`
	Status      int    `json:"status"`
	Remark      string `json:"remark"`
}

// Page executes a paginated inbound reception query.
func (s *InboundRouteService) Page(ctx context.Context, tenantID uint64, q *repository.InboundRoutePageQuery) ([]*model.InboundRoute, int64, error) {
	q.Page, q.PageSize = normalizePage(q.Page, q.PageSize)
	return s.routeRepo.PageQuery(ctx, tenantID, q)
}

// List returns all inbound reception configurations.
func (s *InboundRouteService) List(ctx context.Context, tenantID uint64) ([]*model.InboundRoute, error) {
	return s.routeRepo.ListAll(ctx, tenantID)
}

// GetByID returns inbound reception details by ID.
func (s *InboundRouteService) GetByID(ctx context.Context, tenantID, id uint64) (*model.InboundRoute, error) {
	return s.routeRepo.GetByID(ctx, tenantID, id)
}

// resolveReceptionTarget validates the two mutually exclusive DID targets.
// target_type defaults to 1 so every existing manual route keeps its behavior.
func (s *InboundRouteService) resolveReceptionTarget(
	ctx context.Context,
	tenantID uint64,
	targetType int,
	queueID, skillGroupID, robotID uint64,
) (*model.Queue, uint64, int, uint64, error) {
	if targetType == 0 {
		targetType = 1
	}
	switch targetType {
	case 1:
		if queueID == 0 {
			return nil, 0, targetType, 0, errors.ErrParamInvalid.WithDetail("请选择目标队列")
		}
		queue, err := s.queueRepo.GetByID(ctx, tenantID, queueID)
		if err != nil {
			return nil, 0, targetType, 0, err
		}
		resolvedSkill, err := resolveRouteSkillGroup(queue, skillGroupID)
		if err != nil {
			return nil, 0, targetType, 0, errors.ErrParamInvalid.WithDetail(err.Error())
		}
		return queue, resolvedSkill, targetType, 0, nil
	case 2:
		if robotID == 0 {
			return nil, 0, targetType, 0, errors.ErrParamInvalid.WithDetail("请选择接待机器人")
		}
		robot, err := s.robotRepo.GetByID(ctx, tenantID, robotID)
		if err != nil {
			if err == errors.ErrNotFound {
				return nil, 0, targetType, 0, errors.ErrParamInvalid.WithDetail("所选机器人不存在")
			}
			return nil, 0, targetType, 0, err
		}
		if robot.Status != 1 {
			return nil, 0, targetType, 0, errors.ErrParamInvalid.WithDetail("所选机器人已停用")
		}
		if robot.FlowID == "" || robot.FlowVersionID == 0 {
			return nil, 0, targetType, 0, errors.ErrParamInvalid.WithDetail("所选机器人尚未绑定有效话术版本")
		}
		return nil, 0, targetType, robotID, nil
	default:
		return nil, 0, targetType, 0, errors.ErrParamInvalid.WithDetail("接待目标类型只能是人工队列或机器人")
	}
}

// Create creates an inbound reception configuration.
func (s *InboundRouteService) Create(ctx context.Context, tenantID uint64, dto *InboundRouteSaveDTO) (*model.InboundRoute, error) {
	if dto.RouteName == "" || dto.RouteCode == "" {
		return nil, errors.ErrParamMissing
	}

	exists, err := s.routeRepo.ExistsByCode(ctx, tenantID, dto.RouteCode, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.ErrAlreadyExists.WithDetail("配置编码已存在")
	}

	if err := s.validateDID(ctx, tenantID, dto.DID, 0); err != nil {
		return nil, err
	}

	queue, skillGroupID, targetType, robotID, err := s.resolveReceptionTarget(
		ctx, tenantID, dto.TargetType, dto.QueueID, dto.SkillGroupID, dto.RobotID,
	)
	if err != nil {
		return nil, err
	}
	queueName := ""
	queueID := uint64(0)
	if queue != nil {
		queueID = queue.ID
		queueName = queue.QueueName
	}

	config := &model.InboundRoute{
		BaseModel: model.BaseModel{
			TenantID: tenantID,
		},
		RouteName:      dto.RouteName,
		RouteCode:      dto.RouteCode,
		DID:            dto.DID,
		WelcomeSound:   dto.WelcomeSound,
		WaitSound:      dto.WaitSound,
		QueueID:        queueID,
		QueueName:      queueName,
		SkillGroupID:   skillGroupID,
		TargetType:     targetType,
		RobotID:        robotID,
		WorkTimeType:   dto.WorkTimeType,
		WorkTimeConfig: dto.WorkTimeConfig,
		HolidayIDs:     dto.HolidayIDs,
		OffWorkType:    dto.OffWorkType,
		OffWorkValue:   dto.OffWorkValue,
		OffWorkSound:   dto.OffWorkSound,
		Sort:           dto.Sort,
		Status:         dto.Status,
		Remark:         dto.Remark,
	}
	if config.Status == 0 {
		config.Status = 1
	}

	err = s.routeRepo.Create(ctx, config)
	if err != nil {
		return nil, err
	}

	s.publishRouteChange(tenantID, "create", config.DID)
	return config, nil
}

// Update updates an inbound reception configuration.
func (s *InboundRouteService) Update(ctx context.Context, tenantID uint64, dto *InboundRouteUpdateDTO) error {
	if dto.ID == 0 {
		return errors.ErrParamMissing
	}

	if err := s.validateDID(ctx, tenantID, dto.DID, dto.ID); err != nil {
		return err
	}

	config, err := s.routeRepo.GetByID(ctx, tenantID, dto.ID)
	if err != nil {
		return err
	}

	queue, skillGroupID, targetType, robotID, err := s.resolveReceptionTarget(
		ctx, tenantID, dto.TargetType, dto.QueueID, dto.SkillGroupID, dto.RobotID,
	)
	if err != nil {
		return err
	}
	queueName := ""
	queueID := uint64(0)
	if queue != nil {
		queueID = queue.ID
		queueName = queue.QueueName
	}
	config.QueueName = queueName

	config.RouteName = dto.RouteName
	config.DID = dto.DID
	config.WelcomeSound = dto.WelcomeSound
	config.WaitSound = dto.WaitSound
	config.QueueID = queueID
	config.SkillGroupID = skillGroupID
	config.TargetType = targetType
	config.RobotID = robotID
	config.WorkTimeType = dto.WorkTimeType
	config.WorkTimeConfig = dto.WorkTimeConfig
	config.HolidayIDs = dto.HolidayIDs
	config.OffWorkType = dto.OffWorkType
	config.OffWorkValue = dto.OffWorkValue
	config.OffWorkSound = dto.OffWorkSound
	config.Sort = dto.Sort
	config.Status = dto.Status
	config.Remark = dto.Remark

	if err := s.routeRepo.Update(ctx, config); err != nil {
		return err
	}
	s.publishRouteChange(tenantID, "update", config.DID)
	return nil
}

// resolveRouteSkillGroup honors an explicit route skill. Otherwise it only
// infers a skill when the queue has exactly one valid associated skill.
func resolveRouteSkillGroup(queue *model.Queue, requested uint64) (uint64, error) {
	if requested > 0 {
		return requested, nil
	}
	if queue == nil {
		return 0, fmt.Errorf("目标队列不存在")
	}
	skillIDs, err := parseQueueSkillIDs(queue.SkillIDs)
	if err != nil {
		return 0, fmt.Errorf("队列 %s 的技能组配置无效：%w", queue.QueueName, err)
	}
	if len(skillIDs) == 1 {
		return skillIDs[0], nil
	}
	if len(skillIDs) == 0 {
		return 0, fmt.Errorf("请选择目标技能组，或先为队列 %s 配置唯一技能组", queue.QueueName)
	}
	return 0, fmt.Errorf("队列 %s 关联了多个技能组，请明确选择目标技能组", queue.QueueName)
}

// parseQueueSkillIDs accepts the canonical JSON array plus legacy comma or
// whitespace separated values. Invalid IDs are rejected instead of silently
// dropping them, which could otherwise route callers to the wrong skill.
func parseQueueSkillIDs(raw string) ([]uint64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	var textIDs []string
	if strings.HasPrefix(raw, "[") {
		var numericIDs []uint64
		if err := json.Unmarshal([]byte(raw), &numericIDs); err == nil {
			return normalizeQueueSkillIDs(numericIDs)
		}
		if err := json.Unmarshal([]byte(raw), &textIDs); err != nil {
			return nil, err
		}
	} else {
		textIDs = strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == '，' || r == ';' || r == '；' || r == '|' || unicode.IsSpace(r)
		})
	}

	numericIDs := make([]uint64, 0, len(textIDs))
	for _, text := range textIDs {
		id, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("无效技能组 ID %q", text)
		}
		numericIDs = append(numericIDs, id)
	}
	return normalizeQueueSkillIDs(numericIDs)
}

func normalizeQueueSkillIDs(ids []uint64) ([]uint64, error) {
	result := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			return nil, fmt.Errorf("技能组 ID 必须大于 0")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}

// businessNumberPattern matches a DID containing 4 to 12 digits.
// Test access numbers contain 4 to 6 digits and carrier DIDs contain 8 to 12; this configuration determines routing independently of number length.
var businessNumberPattern = regexp.MustCompile(`^\d{4,12}$`)

// validateDID validates DID format and uniqueness; an empty value is allowed for non-DID reception configurations.
func (s *InboundRouteService) validateDID(ctx context.Context, tenantID uint64, number string, excludeID uint64) error {
	if number == "" {
		return nil
	}
	if !businessNumberPattern.MatchString(number) {
		return errors.ErrParamInvalid.WithDetail("业务号码格式错误：须为 4~12 位纯数字")
	}
	exists, err := s.routeRepo.ExistsDID(ctx, tenantID, number, excludeID)
	if err != nil {
		return err
	}
	if exists {
		return errors.ErrAlreadyExists.WithDetail("业务号码 " + number + " 已被其他呼入接待配置占用")
	}
	return nil
}

// Delete deletes an inbound reception configuration.
func (s *InboundRouteService) Delete(ctx context.Context, tenantID, id uint64) error {
	// Read the DID for the event so the route cache can remove it after deletion.
	var businessNumber string
	if config, err := s.routeRepo.GetByID(ctx, tenantID, id); err == nil && config != nil {
		businessNumber = config.DID
	}
	if err := s.routeRepo.Delete(ctx, tenantID, id); err != nil {
		return err
	}
	s.publishRouteChange(tenantID, "delete", businessNumber)
	return nil
}

// UpdateStatus updates an inbound reception configuration's status.
func (s *InboundRouteService) UpdateStatus(ctx context.Context, tenantID, id uint64, status int) error {
	var businessNumber string
	if config, err := s.routeRepo.GetByID(ctx, tenantID, id); err == nil && config != nil {
		businessNumber = config.DID
	}
	if err := s.routeRepo.UpdateStatus(ctx, tenantID, id, status); err != nil {
		return err
	}
	s.publishRouteChange(tenantID, "status", businessNumber)
	return nil
}

// ===== Holidays =====

// HolidayPage executes a paginated holiday query.
func (s *InboundRouteService) HolidayPage(ctx context.Context, tenantID uint64, q *repository.HolidayPageQuery) ([]*model.HolidaySchedule, int64, error) {
	q.Page, q.PageSize = normalizePage(q.Page, q.PageSize)
	return s.routeRepo.PageQueryHoliday(ctx, tenantID, q)
}

// HolidayList returns all holidays.
func (s *InboundRouteService) HolidayList(ctx context.Context, tenantID uint64) ([]*model.HolidaySchedule, error) {
	return s.routeRepo.ListAllHolidays(ctx, tenantID)
}

// HolidayGet returns holiday details by ID.
func (s *InboundRouteService) HolidayGet(ctx context.Context, tenantID, id uint64) (*model.HolidaySchedule, error) {
	return s.routeRepo.GetHolidayByID(ctx, tenantID, id)
}

// HolidayCreate creates a holiday.
func (s *InboundRouteService) HolidayCreate(ctx context.Context, tenantID uint64, dto *HolidaySaveDTO) (*model.HolidaySchedule, error) {
	if dto.HolidayName == "" {
		return nil, errors.ErrParamMissing.WithDetail("节假日名称不能为空")
	}

	startDate, err := parseDate(dto.StartDate)
	if err != nil {
		return nil, errors.ErrParamInvalid.WithDetail("开始日期格式错误")
	}
	endDate, err := parseDate(dto.EndDate)
	if err != nil {
		return nil, errors.ErrParamInvalid.WithDetail("结束日期格式错误")
	}

	holiday := &model.HolidaySchedule{
		BaseModel: model.BaseModel{
			TenantID: tenantID,
		},
		HolidayName: dto.HolidayName,
		HolidayType: dto.HolidayType,
		StartDate:   startDate,
		EndDate:     endDate,
		TimeConfig:  dto.TimeConfig,
		Status:      dto.Status,
		Remark:      dto.Remark,
	}
	if holiday.HolidayType == 0 {
		holiday.HolidayType = 1
	}
	if holiday.Status == 0 {
		holiday.Status = 1
	}

	err = s.routeRepo.CreateHoliday(ctx, holiday)
	if err != nil {
		return nil, err
	}
	return holiday, nil
}

// HolidayUpdate updates a holiday.
func (s *InboundRouteService) HolidayUpdate(ctx context.Context, tenantID uint64, dto *HolidayUpdateDTO) error {
	if dto.ID == 0 {
		return errors.ErrParamMissing
	}

	holiday, err := s.routeRepo.GetHolidayByID(ctx, tenantID, dto.ID)
	if err != nil {
		return err
	}

	if dto.StartDate != "" {
		startDate, err := parseDate(dto.StartDate)
		if err != nil {
			return errors.ErrParamInvalid.WithDetail("开始日期格式错误")
		}
		holiday.StartDate = startDate
	}
	if dto.EndDate != "" {
		endDate, err := parseDate(dto.EndDate)
		if err != nil {
			return errors.ErrParamInvalid.WithDetail("结束日期格式错误")
		}
		holiday.EndDate = endDate
	}

	holiday.HolidayName = dto.HolidayName
	holiday.HolidayType = dto.HolidayType
	holiday.TimeConfig = dto.TimeConfig
	holiday.Status = dto.Status
	holiday.Remark = dto.Remark

	return s.routeRepo.UpdateHoliday(ctx, holiday)
}

// HolidayDelete deletes a holiday.
func (s *InboundRouteService) HolidayDelete(ctx context.Context, tenantID, id uint64) error {
	return s.routeRepo.DeleteHoliday(ctx, tenantID, id)
}

// parseDate parses a date using a supported format.
func parseDate(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	formats := []string{
		"2006-01-02",
		"2006-01-02 15:04:05",
		"2006/01/02",
	}
	for _, format := range formats {
		if t, err := time.ParseInLocation(format, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.ErrParamInvalid
}
