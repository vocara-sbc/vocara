package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vocara/admin/internal/model"
	"vocara/admin/internal/repository"
	bizerrors "vocara/pkg/errors"
)

// OutboundTaskService implements task configuration and contact import only.
// Starting, pausing, scheduling and call orchestration belong to the next phase.
type OutboundTaskService struct {
	taskRepo  *repository.OutboundTaskRepository
	robotRepo *repository.RobotRepository
	flowRepo  *repository.RobotFlowRepository
}

func NewOutboundTaskService() *OutboundTaskService {
	return &OutboundTaskService{
		taskRepo:  repository.NewOutboundTaskRepository(),
		robotRepo: repository.NewRobotRepository(),
		flowRepo:  repository.NewRobotFlowRepository(),
	}
}

type OutboundTaskSaveDTO struct {
	ID               uint64     `json:"id"`
	TaskName         string     `json:"task_name"`
	TaskCode         string     `json:"task_code"`
	RobotID          uint64     `json:"robot_id"`
	LineID           uint64     `json:"line_id"`
	CallerNumber     string     `json:"caller_number"`
	Concurrency      int        `json:"concurrency"`
	Pacing           int        `json:"pacing"`
	MaxAttempts      int        `json:"max_attempts"`
	RetryIntervalSec *int       `json:"retry_interval_sec"`
	WorkTimeConfig   string     `json:"work_time_config"`
	ScheduledStartAt *time.Time `json:"scheduled_start_at"`
	ExpireAt         *time.Time `json:"expire_at"`
	Remark           string     `json:"remark"`
}

type OutboundTaskItem struct {
	*model.OutboundTask
	RobotName string `json:"robot_name,omitempty"`
	RobotCode string `json:"robot_code,omitempty"`
	FlowName  string `json:"flow_name,omitempty"`
}

type ContactImportDTO struct {
	Numbers string `json:"numbers"`
}

type ContactImportResult struct {
	Total          int      `json:"total"`
	Inserted       int64    `json:"inserted"`
	Duplicates     int64    `json:"duplicates"`
	Invalid        int      `json:"invalid"`
	InvalidSamples []string `json:"invalid_samples,omitempty"`
}

func (s *OutboundTaskService) Page(ctx context.Context, tenantID uint64, q *repository.OutboundTaskPageQuery) ([]*OutboundTaskItem, int64, error) {
	tasks, total, err := s.taskRepo.Page(ctx, tenantID, q)
	if err != nil {
		return nil, 0, err
	}
	items, err := s.enrichTasks(ctx, tenantID, tasks)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *OutboundTaskService) GetByID(ctx context.Context, tenantID, id uint64) (*OutboundTaskItem, error) {
	task, err := s.taskRepo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	items, err := s.enrichTasks(ctx, tenantID, []*model.OutboundTask{task})
	if err != nil {
		return nil, err
	}
	return items[0], nil
}

func (s *OutboundTaskService) Create(ctx context.Context, tenantID uint64, dto *OutboundTaskSaveDTO) (*model.OutboundTask, error) {
	task := &model.OutboundTask{Status: "CREATED"}
	task.TenantID = tenantID
	if err := s.applyDTO(ctx, tenantID, task, dto, true); err != nil {
		return nil, err
	}
	exists, err := s.taskRepo.ExistsByField(ctx, tenantID, &model.OutboundTask{}, "task_code", task.TaskCode, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, bizerrors.ErrParamInvalid.WithDetail("任务编码已存在")
	}
	if err := s.taskRepo.Create(ctx, task); err != nil {
		return nil, err
	}
	return task, nil
}

func (s *OutboundTaskService) Update(ctx context.Context, tenantID uint64, dto *OutboundTaskSaveDTO) error {
	if dto.ID == 0 {
		return bizerrors.ErrParamInvalid.WithDetail("任务ID不能为空")
	}
	task, err := s.taskRepo.GetByID(ctx, tenantID, dto.ID)
	if err != nil {
		return err
	}
	if task.Status != "CREATED" {
		return bizerrors.ErrParamInvalid.WithDetail("只有待启动（CREATED）任务可以编辑")
	}
	if err := s.applyDTO(ctx, tenantID, task, dto, false); err != nil {
		return err
	}
	return s.taskRepo.UpdateIfCreated(ctx, task)
}

func (s *OutboundTaskService) Delete(ctx context.Context, tenantID, id uint64) error {
	return s.taskRepo.DeleteIfCreated(ctx, tenantID, id)
}

func (s *OutboundTaskService) ImportContacts(ctx context.Context, tenantID, taskID uint64, input string) (*ContactImportResult, error) {
	task, err := s.taskRepo.GetByID(ctx, tenantID, taskID)
	if err != nil {
		return nil, err
	}
	if task.Status != "CREATED" {
		return nil, bizerrors.ErrParamInvalid.WithDetail("只有待启动（CREATED）任务可以导入名单")
	}
	if len(input) == 0 {
		return nil, bizerrors.ErrParamInvalid.WithDetail("请输入至少一个号码")
	}
	if len(input) > 4<<20 {
		return nil, bizerrors.ErrParamInvalid.WithDetail("名单内容不能超过 4 MiB")
	}
	tokens := splitPhoneNumbers(input)
	if len(tokens) > 100000 {
		return nil, bizerrors.ErrParamInvalid.WithDetail("单次最多导入 100000 个号码")
	}
	unique := make(map[string]struct{}, len(tokens))
	invalid := make([]string, 0)
	invalidSeen := make(map[string]struct{})
	validEntries := 0
	for _, token := range tokens {
		phone, ok := normalizePhoneNumber(token)
		if !ok {
			if _, seen := invalidSeen[token]; !seen && len(invalid) < 5 {
				invalid = append(invalid, token)
				invalidSeen[token] = struct{}{}
			}
			continue
		}
		validEntries++
		unique[phone] = struct{}{}
	}
	if len(unique) == 0 {
		return nil, bizerrors.ErrParamInvalid.WithDetailf("没有可导入的有效号码；无效示例：%s", strings.Join(invalid, "、"))
	}
	contacts := make([]*model.OutboundContact, 0, len(unique))
	for phone := range unique {
		contacts = append(contacts, &model.OutboundContact{
			TenantID: tenantID,
			TaskID:   taskID,
			Phone:    phone,
			Status:   "PENDING",
		})
	}
	before, after, err := s.taskRepo.ImportContacts(ctx, tenantID, taskID, contacts)
	if err != nil {
		return nil, err
	}
	inserted := after - before
	duplicates := int64(validEntries) - inserted
	if duplicates < 0 {
		duplicates = 0
	}
	return &ContactImportResult{
		Total:          validEntries,
		Inserted:       inserted,
		Duplicates:     duplicates,
		Invalid:        len(tokens) - validEntries,
		InvalidSamples: invalid,
	}, nil
}

func (s *OutboundTaskService) ContactPage(ctx context.Context, tenantID, taskID uint64, q *repository.OutboundContactPageQuery) ([]*model.OutboundContact, int64, error) {
	if _, err := s.taskRepo.GetByID(ctx, tenantID, taskID); err != nil {
		return nil, 0, err
	}
	return s.taskRepo.ContactPage(ctx, tenantID, taskID, q)
}

func (s *OutboundTaskService) applyDTO(ctx context.Context, tenantID uint64, task *model.OutboundTask, dto *OutboundTaskSaveDTO, create bool) error {
	name := strings.TrimSpace(dto.TaskName)
	if name == "" {
		return bizerrors.ErrParamInvalid.WithDetail("任务名称不能为空")
	}
	if utf8.RuneCountInString(name) > 128 {
		return bizerrors.ErrParamInvalid.WithDetail("任务名称不能超过 128 个字符")
	}
	if dto.RobotID == 0 {
		return bizerrors.ErrParamInvalid.WithDetail("请选择话术机器人")
	}
	robot, err := s.robotRepo.GetByID(ctx, tenantID, dto.RobotID)
	if err != nil {
		if err == bizerrors.ErrNotFound {
			return bizerrors.ErrParamInvalid.WithDetail("所选机器人不存在")
		}
		return err
	}
	if robot.Status != 1 {
		return bizerrors.ErrParamInvalid.WithDetail("所选机器人已停用，请先启用")
	}
	if dto.LineID > 0 {
		count, err := s.taskRepo.CountLine(ctx, tenantID, dto.LineID)
		if err != nil {
			return err
		}
		if count == 0 {
			return bizerrors.ErrParamInvalid.WithDetail("所选外呼线路不存在")
		}
	}
	if dto.Concurrency == 0 {
		dto.Concurrency = 1
	}
	if dto.Concurrency < 1 || dto.Concurrency > 1000 {
		return bizerrors.ErrParamInvalid.WithDetail("并发上限应在 1 到 1000 之间")
	}
	if dto.MaxAttempts == 0 {
		dto.MaxAttempts = 1
	}
	if dto.MaxAttempts < 1 || dto.MaxAttempts > 20 {
		return bizerrors.ErrParamInvalid.WithDetail("最大尝试次数应在 1 到 20 之间")
	}
	retryIntervalSec := 300
	if dto.RetryIntervalSec != nil {
		retryIntervalSec = *dto.RetryIntervalSec
	}
	if retryIntervalSec < 0 || retryIntervalSec > 86400 {
		return bizerrors.ErrParamInvalid.WithDetail("重试间隔应在 0 到 86400 秒之间")
	}
	if dto.Pacing < 0 || dto.Pacing > 100000 {
		return bizerrors.ErrParamInvalid.WithDetail("每分钟呼叫节奏应在 0 到 100000 之间")
	}
	if dto.WorkTimeConfig != "" && !json.Valid([]byte(dto.WorkTimeConfig)) {
		return bizerrors.ErrParamInvalid.WithDetail("工作时间配置必须是合法 JSON")
	}
	if dto.ScheduledStartAt != nil && dto.ExpireAt != nil && !dto.ExpireAt.After(*dto.ScheduledStartAt) {
		return bizerrors.ErrParamInvalid.WithDetail("任务失效时间必须晚于计划开始时间")
	}
	caller := strings.TrimSpace(dto.CallerNumber)
	if len(caller) > 30 {
		return bizerrors.ErrParamInvalid.WithDetail("主叫号码不能超过 30 个字符")
	}
	if create {
		code := strings.TrimSpace(dto.TaskCode)
		if code == "" {
			code = generateBusinessCode("TASK")
		}
		if len(code) > 50 || !validBusinessCode(code) {
			return bizerrors.ErrParamInvalid.WithDetail("任务编码只能包含字母、数字、下划线和短横线，且不超过 50 个字符")
		}
		task.TaskCode = code
	}
	task.TaskName = name
	task.RobotID = robot.ID
	// Freeze the version at save time. Later robot/flow publishes must not
	// change the graph used by this task's future attempts.
	task.FlowID = robot.FlowID
	task.FlowVersion = robot.FlowVersion
	task.LineID = dto.LineID
	task.CallerNumber = caller
	task.Concurrency = dto.Concurrency
	task.Pacing = dto.Pacing
	task.MaxAttempts = dto.MaxAttempts
	task.RetryIntervalSec = retryIntervalSec
	task.WorkTimeConfig = dto.WorkTimeConfig
	task.ScheduledStartAt = dto.ScheduledStartAt
	task.ExpireAt = dto.ExpireAt
	task.Remark = strings.TrimSpace(dto.Remark)
	return nil
}

func (s *OutboundTaskService) enrichTasks(ctx context.Context, tenantID uint64, tasks []*model.OutboundTask) ([]*OutboundTaskItem, error) {
	var robots []*model.Robot
	if err := s.robotRepo.ListAll(ctx, tenantID, &robots, "id DESC"); err != nil {
		return nil, err
	}
	robotMap := make(map[uint64]*model.Robot, len(robots))
	for _, robot := range robots {
		robotMap[robot.ID] = robot
	}
	flows, err := s.flowRepo.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	flowNames := make(map[string]string, len(flows))
	for _, flow := range flows {
		flowNames[flow.FlowID] = flow.FlowName
	}
	items := make([]*OutboundTaskItem, 0, len(tasks))
	for _, task := range tasks {
		item := &OutboundTaskItem{OutboundTask: task, FlowName: flowNames[task.FlowID]}
		if robot := robotMap[task.RobotID]; robot != nil {
			item.RobotName = robot.RobotName
			item.RobotCode = robot.RobotCode
		}
		items = append(items, item)
	}
	return items, nil
}

func splitPhoneNumbers(input string) []string {
	return strings.FieldsFunc(input, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，' || r == ';' || r == '；'
	})
}

func normalizePhoneNumber(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 40 {
		return "", false
	}
	var builder strings.Builder
	builder.Grow(len(raw))
	for i, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == '+' && i == 0:
			builder.WriteRune(r)
		case r == '-' || r == '(' || r == ')' || r == ' ':
			// Formatting characters are discarded before uniqueness checks.
		default:
			return "", false
		}
	}
	phone := builder.String()
	digits := strings.TrimPrefix(phone, "+")
	if len(digits) < 5 || len(digits) > 20 {
		return "", false
	}
	return phone, true
}
