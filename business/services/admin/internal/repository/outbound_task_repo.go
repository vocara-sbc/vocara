package repository

import (
	"context"

	"vocara/admin/internal/model"
	bizerrors "vocara/pkg/errors"
	"vocara/pkg/logger"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OutboundTaskRepository manages task configuration and imported contacts.
type OutboundTaskRepository struct{ BaseRepository }

func NewOutboundTaskRepository() *OutboundTaskRepository { return &OutboundTaskRepository{} }

type OutboundTaskPageQuery struct {
	Page     int    `json:"page" query:"page"`
	PageSize int    `json:"page_size" query:"page_size"`
	Keyword  string `json:"keyword" query:"keyword"`
	Status   string `json:"status" query:"status"`
	RobotID  uint64 `json:"robot_id" query:"robot_id"`
}

func (r *OutboundTaskRepository) Page(ctx context.Context, tenantID uint64, q *OutboundTaskPageQuery) ([]*model.OutboundTask, int64, error) {
	tx := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.OutboundTask{}), tenantID)
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("task_name LIKE ? OR task_code LIKE ?", like, like)
	}
	if q.Status != "" {
		tx = tx.Where("status = ?", q.Status)
	}
	if q.RobotID > 0 {
		tx = tx.Where("robot_id = ?", q.RobotID)
	}
	result, err := r.Paginate(ctx, tx.Order("id DESC"), q.Page, q.PageSize, &[]*model.OutboundTask{})
	if err != nil {
		return nil, 0, bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	list := result.List.(*[]*model.OutboundTask)
	return *list, result.Total, nil
}

func (r *OutboundTaskRepository) GetByID(ctx context.Context, tenantID, id uint64) (*model.OutboundTask, error) {
	var task model.OutboundTask
	if err := r.FirstByID(ctx, tenantID, &task, id); err != nil {
		return nil, err
	}
	return &task, nil
}

func (r *OutboundTaskRepository) GetByCode(ctx context.Context, tenantID uint64, code string) (*model.OutboundTask, error) {
	var task model.OutboundTask
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).Where("task_code = ?", code).First(&task).Error
	if err != nil {
		return nil, robotRepoError(ctx, err, "get outbound task by code")
	}
	return &task, nil
}

func (r *OutboundTaskRepository) Create(ctx context.Context, task *model.OutboundTask) error {
	if err := r.GetDB().WithContext(ctx).Create(task).Error; err != nil {
		return bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return nil
}

func (r *OutboundTaskRepository) UpdateIfCreated(ctx context.Context, task *model.OutboundTask) error {
	result := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.OutboundTask{}), task.TenantID).
		Where("id = ? AND status = ?", task.ID, "CREATED").
		Updates(map[string]interface{}{
			"task_name":          task.TaskName,
			"robot_id":           task.RobotID,
			"flow_id":            task.FlowID,
			"flow_version":       task.FlowVersion,
			"line_id":            task.LineID,
			"caller_number":      task.CallerNumber,
			"concurrency":        task.Concurrency,
			"pacing":             task.Pacing,
			"max_attempts":       task.MaxAttempts,
			"retry_interval_sec": task.RetryIntervalSec,
			"work_time_config":   task.WorkTimeConfig,
			"scheduled_start_at": task.ScheduledStartAt,
			"expire_at":          task.ExpireAt,
			"remark":             task.Remark,
			"version":            gorm.Expr("version + 1"),
		})
	if result.Error != nil {
		return bizerrors.WrapWithCode(result.Error, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	if result.RowsAffected == 0 {
		return bizerrors.ErrParamInvalid.WithDetail("只有待启动（CREATED）任务可以编辑")
	}
	return nil
}

func (r *OutboundTaskRepository) DeleteIfCreated(ctx context.Context, tenantID, id uint64) error {
	err := r.GetDB().Transaction(ctx, func(tx *gorm.DB) error {
		var task model.OutboundTask
		if err := WithTenantScope(tx, tenantID).Where("id = ?", id).First(&task).Error; err != nil {
			return err
		}
		if task.Status != "CREATED" {
			return bizerrors.ErrParamInvalid.WithDetail("只有待启动（CREATED）任务可以删除")
		}
		var attempts int64
		if err := tx.Model(&model.OutboundAttempt{}).Where("task_id = ?", id).Count(&attempts).Error; err != nil {
			return err
		}
		if attempts > 0 {
			return bizerrors.ErrParamInvalid.WithDetail("任务已经产生外呼尝试，不能删除")
		}
		if err := WithTenantScope(tx.Where("task_id = ?", id), tenantID).Delete(&model.OutboundContact{}).Error; err != nil {
			return err
		}
		result := WithTenantScope(tx, tenantID).Where("id = ? AND status = ?", id, "CREATED").Delete(&model.OutboundTask{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err != nil {
		if bizErr, ok := bizerrors.IsBizError(err); ok {
			return bizErr
		}
		if err == gorm.ErrRecordNotFound {
			return bizerrors.ErrNotFound
		}
		logger.ErrorCtx(ctx, "delete outbound task failed", zap.Error(err), zap.Uint64("id", id))
		return bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return nil
}

func (r *OutboundTaskRepository) CountContacts(ctx context.Context, tenantID, taskID uint64) (int64, error) {
	var count int64
	err := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.OutboundContact{}), tenantID).
		Where("task_id = ?", taskID).Count(&count).Error
	return count, err
}

// ImportContacts inserts new numbers and returns the task's resulting contact
// count. The unique task_id+phone key is the final idempotency guard.
func (r *OutboundTaskRepository) ImportContacts(ctx context.Context, tenantID, taskID uint64, contacts []*model.OutboundContact) (int64, int64, error) {
	var before, after int64
	err := r.GetDB().Transaction(ctx, func(tx *gorm.DB) error {
		if err := WithTenantScope(tx.Model(&model.OutboundContact{}), tenantID).
			Where("task_id = ?", taskID).Count(&before).Error; err != nil {
			return err
		}
		if len(contacts) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(contacts, 500).Error; err != nil {
				return err
			}
		}
		if err := WithTenantScope(tx.Model(&model.OutboundContact{}), tenantID).
			Where("task_id = ?", taskID).Count(&after).Error; err != nil {
			return err
		}
		return WithTenantScope(tx.Model(&model.OutboundTask{}), tenantID).
			Where("id = ?", taskID).Update("contact_count", after).Error
	})
	if err != nil {
		logger.ErrorCtx(ctx, "import outbound contacts failed", zap.Error(err), zap.Uint64("task_id", taskID))
		return 0, 0, bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return before, after, nil
}

type OutboundContactPageQuery struct {
	Page     int    `json:"page" query:"page"`
	PageSize int    `json:"page_size" query:"page_size"`
	Keyword  string `json:"keyword" query:"keyword"`
	Status   string `json:"status" query:"status"`
}

func (r *OutboundTaskRepository) ContactPage(ctx context.Context, tenantID, taskID uint64, q *OutboundContactPageQuery) ([]*model.OutboundContact, int64, error) {
	tx := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.OutboundContact{}), tenantID).
		Where("task_id = ?", taskID)
	if q.Keyword != "" {
		tx = tx.Where("phone LIKE ?", "%"+q.Keyword+"%")
	}
	if q.Status != "" {
		tx = tx.Where("status = ?", q.Status)
	}
	result, err := r.Paginate(ctx, tx.Order("id DESC"), q.Page, q.PageSize, &[]*model.OutboundContact{})
	if err != nil {
		return nil, 0, bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	list := result.List.(*[]*model.OutboundContact)
	return *list, result.Total, nil
}

func (r *OutboundTaskRepository) CountLine(ctx context.Context, tenantID, lineID uint64) (int64, error) {
	var count int64
	err := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.Line{}), tenantID).
		Where("id = ?", lineID).Count(&count).Error
	return count, err
}
