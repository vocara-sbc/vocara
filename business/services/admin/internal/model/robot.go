package model

import (
	"time"

	"gorm.io/gorm"
)

// RobotTenantBase keeps tenant_id as the first column of each business-code
// unique index. Embedding the generic BaseModel would instead make GORM infer
// a single-column unique index for robot_code/flow_id/task_code.
type RobotTenantBase struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement;comment:主键ID" json:"id"`
	TenantID  uint64    `gorm:"index;not null;default:0;uniqueIndex:uk_tenant_business_code,priority:1;comment:租户ID" json:"tenant_id"`
	CreatedAt time.Time `gorm:"comment:创建时间" json:"created_at"`
	UpdatedAt time.Time `gorm:"comment:更新时间" json:"updated_at"`
}

// Robot is a reusable voice robot configuration. A robot can be used by both
// inbound DID routes and outbound tasks; its flow version is explicit so a
// publish does not silently change running tasks.
type Robot struct {
	RobotTenantBase
	RobotCode           string `gorm:"column:robot_code;size:50;not null;uniqueIndex:uk_tenant_business_code,priority:2" json:"robot_code"`
	RobotName           string `gorm:"column:robot_name;size:100;not null" json:"robot_name"`
	FlowID              string `gorm:"column:flow_id;size:64;not null;index" json:"flow_id"`
	FlowVersionID       uint64 `gorm:"column:flow_version_id" json:"flow_version_id"`
	FlowVersion         string `gorm:"column:flow_version;size:32;not null" json:"flow_version"`
	DefaultQueueID      uint64 `gorm:"column:default_queue_id;index" json:"default_queue_id"`
	DefaultSkillGroupID uint64 `gorm:"column:default_skill_group_id" json:"default_skill_group_id"`
	HandoffTimeoutSec   int    `gorm:"column:handoff_timeout_sec;not null;default:60" json:"handoff_timeout_sec"`
	NoAgentAction       string `gorm:"column:no_agent_action;size:20;not null;default:hangup" json:"no_agent_action"`
	NoAgentTarget       string `gorm:"column:no_agent_target;size:100" json:"no_agent_target"`
	Status              int    `gorm:"not null;default:1" json:"status"`
	Remark              string `gorm:"size:500" json:"remark"`
}

func (Robot) TableName() string { return "tb_robot" }

// RobotFlow is the management record for a conversation graph. The current
// draft and immutable published snapshots are stored separately.
type RobotFlow struct {
	RobotTenantBase
	FlowID           string         `gorm:"column:flow_id;size:64;not null;uniqueIndex:uk_tenant_business_code,priority:2" json:"flowId"`
	FlowName         string         `gorm:"column:flow_name;size:128;not null" json:"flowName"`
	Status           string         `gorm:"size:20;not null;default:DRAFT" json:"status"`
	CurrentVersion   string         `gorm:"column:current_version;size:32" json:"currentVersion"`
	CurrentVersionID uint64         `gorm:"column:current_version_id" json:"currentVersionId"`
	Remark           string         `gorm:"size:500" json:"remark,omitempty"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

func (RobotFlow) TableName() string { return "tb_robot_flow" }

// RobotFlowDraft contains the editable graph. GraphJSON is intentionally kept
// as raw JSON so advanced node fields survive round trips.
type RobotFlowDraft struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64    `gorm:"not null;uniqueIndex:uk_tenant_flow_draft" json:"-"`
	FlowID    string    `gorm:"column:flow_id;size:64;not null;uniqueIndex:uk_tenant_flow_draft" json:"flow_id"`
	FlowName  string    `gorm:"column:flow_name;size:128;not null" json:"flow_name"`
	GraphJSON string    `gorm:"column:graph_json;type:longtext;not null" json:"-"`
	Revision  uint64    `gorm:"not null;default:1" json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (RobotFlowDraft) TableName() string { return "tb_robot_flow_draft" }

// RobotFlowVersion is an immutable published graph.
type RobotFlowVersion struct {
	ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID      uint64    `gorm:"not null;uniqueIndex:uk_tenant_flow_version_no,priority:1;uniqueIndex:uk_tenant_flow_version_number,priority:1;index" json:"-"`
	FlowID        string    `gorm:"column:flow_id;size:64;not null;uniqueIndex:uk_tenant_flow_version_no,priority:2;uniqueIndex:uk_tenant_flow_version_number,priority:2;index" json:"flowId"`
	VersionNo     string    `gorm:"column:version_no;size:32;not null;uniqueIndex:uk_tenant_flow_version_no,priority:3" json:"versionNo"`
	VersionNumber uint32    `gorm:"column:version_number;not null;uniqueIndex:uk_tenant_flow_version_number,priority:3" json:"versionNumber"`
	FlowName      string    `gorm:"column:flow_name;size:128;not null" json:"flowName"`
	GraphJSON     string    `gorm:"column:graph_json;type:longtext;not null" json:"-"`
	GraphMD5      string    `gorm:"column:graph_md5;size:32;not null" json:"md5"`
	PublishedBy   uint64    `gorm:"column:published_by" json:"publishedBy,omitempty"`
	PublishedName string    `gorm:"column:published_name;size:64" json:"publishedName,omitempty"`
	PublishedAt   time.Time `gorm:"column:published_at" json:"publishedAt"`
	CreatedAt     time.Time `json:"createdAt"`
}

func (RobotFlowVersion) TableName() string { return "tb_robot_flow_version" }

// OutboundTask is the configuration and aggregate progress of a batch. The
// scheduler is not wired in the management phase; CREATED does not mean that
// any call has been placed.
type OutboundTask struct {
	RobotTenantBase
	TaskName         string     `gorm:"column:task_name;size:128;not null" json:"task_name"`
	TaskCode         string     `gorm:"column:task_code;size:50;not null;uniqueIndex:uk_tenant_business_code,priority:2" json:"task_code"`
	Status           string     `gorm:"size:20;not null;default:CREATED;index" json:"status"`
	RobotID          uint64     `gorm:"column:robot_id;not null;index" json:"robot_id"`
	FlowID           string     `gorm:"column:flow_id;size:64;not null" json:"flow_id"`
	FlowVersion      string     `gorm:"column:flow_version;size:32;not null" json:"flow_version"`
	LineID           uint64     `gorm:"column:line_id" json:"line_id"`
	CallerNumber     string     `gorm:"column:caller_number;size:30" json:"caller_number"`
	Concurrency      int        `gorm:"not null;default:1" json:"concurrency"`
	Pacing           int        `gorm:"not null;default:0" json:"pacing"`
	MaxAttempts      int        `gorm:"column:max_attempts;not null;default:1" json:"max_attempts"`
	RetryIntervalSec int        `gorm:"column:retry_interval_sec;not null;default:300" json:"retry_interval_sec"`
	WorkTimeConfig   string     `gorm:"column:work_time_config;type:text" json:"work_time_config"`
	ScheduledStartAt *time.Time `gorm:"column:scheduled_start_at" json:"scheduled_start_at"`
	ExpireAt         *time.Time `gorm:"column:expire_at" json:"expire_at"`
	StartedAt        *time.Time `gorm:"column:started_at" json:"started_at"`
	StoppedAt        *time.Time `gorm:"column:stopped_at" json:"stopped_at"`
	FinishedAt       *time.Time `gorm:"column:finished_at" json:"finished_at"`
	ContactCount     int64      `gorm:"column:contact_count;not null;default:0" json:"contact_count"`
	CalledCount      int64      `gorm:"column:called_count;not null;default:0" json:"called_count"`
	AnsweredCount    int64      `gorm:"column:answered_count;not null;default:0" json:"answered_count"`
	HandoffCount     int64      `gorm:"column:handoff_count;not null;default:0" json:"handoff_count"`
	ErrorMessage     string     `gorm:"column:error_message;size:500" json:"error_message"`
	Version          uint64     `gorm:"not null;default:0" json:"version"`
	Remark           string     `gorm:"size:500" json:"remark"`
}

func (OutboundTask) TableName() string { return "tb_outbound_task" }

// OutboundContact is one destination in a task. Attempts are separate so a
// redial never reuses the previous attempt identity.
type OutboundContact struct {
	ID             uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID       uint64     `gorm:"not null;index" json:"-"`
	TaskID         uint64     `gorm:"column:task_id;not null;uniqueIndex:uk_task_contact_phone,priority:1;index" json:"task_id"`
	CustomerID     uint64     `gorm:"column:customer_id" json:"customer_id"`
	Phone          string     `gorm:"column:phone;size:30;not null;uniqueIndex:uk_task_contact_phone,priority:2" json:"phone"`
	VariablesJSON  string     `gorm:"column:variables_json;type:text" json:"-"`
	Status         string     `gorm:"size:20;not null;default:PENDING;index" json:"status"`
	AttemptCount   int        `gorm:"column:attempt_count;not null;default:0" json:"attempt_count"`
	NextAttemptAt  *time.Time `gorm:"column:next_attempt_at" json:"next_attempt_at"`
	LastAttemptAt  *time.Time `gorm:"column:last_attempt_at" json:"last_attempt_at"`
	LastCallID     string     `gorm:"column:last_call_id;size:64" json:"last_call_id"`
	LastResultCode string     `gorm:"column:last_result_code;size:50" json:"last_result_code"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (OutboundContact) TableName() string { return "tb_outbound_contact" }

// OutboundAttempt is reserved for the scheduler/orchestration phase. The table
// is created now so task and contact IDs have a stable destination.
type OutboundAttempt struct {
	ID          uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID    uint64     `gorm:"not null;index" json:"-"`
	TaskID      uint64     `gorm:"column:task_id;not null;uniqueIndex:uk_task_contact_attempt,priority:1;index" json:"task_id"`
	ContactID   uint64     `gorm:"column:contact_id;not null;uniqueIndex:uk_task_contact_attempt,priority:2" json:"contact_id"`
	AttemptNo   int        `gorm:"column:attempt_no;not null;uniqueIndex:uk_task_contact_attempt,priority:3" json:"attempt_no"`
	CallID      string     `gorm:"column:call_id;size:64;index" json:"call_id"`
	RobotID     uint64     `gorm:"column:robot_id;not null" json:"robot_id"`
	FlowID      string     `gorm:"column:flow_id;size:64;not null" json:"flow_id"`
	FlowVersion string     `gorm:"column:flow_version;size:32;not null" json:"flow_version"`
	LineID      uint64     `gorm:"column:line_id" json:"line_id"`
	Status      string     `gorm:"size:20;not null;default:CREATED" json:"status"`
	ResultCode  string     `gorm:"column:result_code;size:50" json:"result_code"`
	HangupCause string     `gorm:"column:hangup_cause;size:100" json:"hangup_cause"`
	OriginateAt *time.Time `gorm:"column:originate_at" json:"originate_at"`
	RingAt      *time.Time `gorm:"column:ring_at" json:"ring_at"`
	AnswerAt    *time.Time `gorm:"column:answer_at" json:"answer_at"`
	EndAt       *time.Time `gorm:"column:end_at" json:"end_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (OutboundAttempt) TableName() string { return "tb_outbound_attempt" }
