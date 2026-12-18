package repository

import (
	"context"

	"vocara/admin/internal/model"
	bizerrors "vocara/pkg/errors"
)

// RobotRepository manages reusable robot configurations.
type RobotRepository struct{ BaseRepository }

func NewRobotRepository() *RobotRepository { return &RobotRepository{} }

type RobotPageQuery struct {
	Page     int    `json:"page" query:"page"`
	PageSize int    `json:"page_size" query:"page_size"`
	Keyword  string `json:"keyword" query:"keyword"`
	Status   *int   `json:"status" query:"status"`
}

func (r *RobotRepository) Page(ctx context.Context, tenantID uint64, q *RobotPageQuery) ([]*model.Robot, int64, error) {
	tx := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.Robot{}), tenantID)
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("robot_name LIKE ? OR robot_code LIKE ?", like, like)
	}
	if q.Status != nil {
		tx = tx.Where("status = ?", *q.Status)
	}
	result, err := r.Paginate(ctx, tx.Order("updated_at DESC, id DESC"), q.Page, q.PageSize, &[]*model.Robot{})
	if err != nil {
		return nil, 0, bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	list := result.List.(*[]*model.Robot)
	return *list, result.Total, nil
}

func (r *RobotRepository) ListEnabled(ctx context.Context, tenantID uint64) ([]*model.Robot, error) {
	var list []*model.Robot
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).
		Where("status = 1").Order("id DESC").Find(&list).Error
	if err != nil {
		return nil, bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return list, nil
}

func (r *RobotRepository) GetByID(ctx context.Context, tenantID, id uint64) (*model.Robot, error) {
	var robot model.Robot
	if err := r.FirstByID(ctx, tenantID, &robot, id); err != nil {
		return nil, err
	}
	return &robot, nil
}

func (r *RobotRepository) GetByCode(ctx context.Context, tenantID uint64, code string) (*model.Robot, error) {
	var robot model.Robot
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).Where("robot_code = ?", code).First(&robot).Error
	if err != nil {
		return nil, robotRepoError(ctx, err, "get robot by code")
	}
	return &robot, nil
}

func (r *RobotRepository) Create(ctx context.Context, robot *model.Robot) error {
	if err := r.GetDB().WithContext(ctx).Create(robot).Error; err != nil {
		return bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return nil
}

func (r *RobotRepository) Update(ctx context.Context, robot *model.Robot) error {
	result := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.Robot{}), robot.TenantID).
		Where("id = ?", robot.ID).
		Updates(map[string]interface{}{
			"robot_name":             robot.RobotName,
			"flow_id":                robot.FlowID,
			"flow_version_id":        robot.FlowVersionID,
			"flow_version":           robot.FlowVersion,
			"default_queue_id":       robot.DefaultQueueID,
			"default_skill_group_id": robot.DefaultSkillGroupID,
			"handoff_timeout_sec":    robot.HandoffTimeoutSec,
			"no_agent_action":        robot.NoAgentAction,
			"no_agent_target":        robot.NoAgentTarget,
			"status":                 robot.Status,
			"remark":                 robot.Remark,
		})
	if result.Error != nil {
		return bizerrors.WrapWithCode(result.Error, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return nil
}

func (r *RobotRepository) Delete(ctx context.Context, tenantID, id uint64) error {
	result := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).Where("id = ?", id).Delete(&model.Robot{})
	if result.Error != nil {
		return bizerrors.WrapWithCode(result.Error, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	if result.RowsAffected == 0 {
		return bizerrors.ErrNotFound
	}
	return nil
}

func (r *RobotRepository) CountInboundRoutes(ctx context.Context, tenantID, robotID uint64) (int64, error) {
	var count int64
	err := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.InboundRoute{}), tenantID).
		Where("target_type = 2 AND robot_id = ?", robotID).Count(&count).Error
	return count, err
}

func (r *RobotRepository) CountTasks(ctx context.Context, tenantID, robotID uint64) (int64, error) {
	var count int64
	err := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.OutboundTask{}), tenantID).
		Where("robot_id = ?", robotID).Count(&count).Error
	return count, err
}

func (r *RobotRepository) CountQueue(ctx context.Context, tenantID, queueID uint64) (int64, error) {
	var count int64
	err := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.Queue{}), tenantID).
		Where("id = ?", queueID).Count(&count).Error
	return count, err
}

func (r *RobotRepository) CountSkillGroup(ctx context.Context, tenantID, groupID uint64) (int64, error) {
	var count int64
	err := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.SkillGroup{}), tenantID).
		Where("id = ?", groupID).Count(&count).Error
	return count, err
}
