package repository

import (
	"context"
	"crypto/md5"
	"fmt"

	"vocara/admin/internal/flowdoc"
	"vocara/admin/internal/model"
	bizerrors "vocara/pkg/errors"
	"vocara/pkg/logger"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RobotFlowRepository stores flow metadata, drafts and immutable versions.
type RobotFlowRepository struct {
	BaseRepository
}

func NewRobotFlowRepository() *RobotFlowRepository { return &RobotFlowRepository{} }

type RobotFlowPageQuery struct {
	Page     int    `json:"page" query:"page"`
	PageSize int    `json:"page_size" query:"page_size"`
	Keyword  string `json:"keyword" query:"keyword"`
	Status   string `json:"status" query:"status"`
}

func (r *RobotFlowRepository) Page(ctx context.Context, tenantID uint64, q *RobotFlowPageQuery) ([]*model.RobotFlow, int64, error) {
	tx := WithTenantScope(r.GetDB().WithContext(ctx).Model(&model.RobotFlow{}), tenantID)
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("flow_name LIKE ? OR flow_id LIKE ?", like, like)
	}
	if q.Status != "" {
		tx = tx.Where("status = ?", q.Status)
	}
	result, err := r.Paginate(ctx, tx.Order("updated_at DESC, id DESC"), q.Page, q.PageSize, &[]*model.RobotFlow{})
	if err != nil {
		return nil, 0, err
	}
	list, ok := result.List.(*[]*model.RobotFlow)
	if !ok {
		return nil, 0, bizerrors.ErrSystemError
	}
	return *list, result.Total, nil
}

func (r *RobotFlowRepository) List(ctx context.Context, tenantID uint64) ([]*model.RobotFlow, error) {
	var list []*model.RobotFlow
	if err := r.ListAll(ctx, tenantID, &list, "updated_at DESC, id DESC"); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *RobotFlowRepository) GetByFlowID(ctx context.Context, tenantID uint64, flowID string) (*model.RobotFlow, error) {
	var flow model.RobotFlow
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).Where("flow_id = ?", flowID).First(&flow).Error
	if err != nil {
		return nil, robotRepoError(ctx, err, "get robot flow")
	}
	return &flow, nil
}

func (r *RobotFlowRepository) GetDraft(ctx context.Context, tenantID uint64, flowID string) (*model.RobotFlowDraft, error) {
	var draft model.RobotFlowDraft
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).Where("flow_id = ?", flowID).First(&draft).Error
	if err != nil {
		return nil, robotRepoError(ctx, err, "get robot flow draft")
	}
	return &draft, nil
}

func (r *RobotFlowRepository) CreateWithDraft(ctx context.Context, flow *model.RobotFlow, draft *model.RobotFlowDraft) error {
	err := r.GetDB().Transaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(flow).Error; err != nil {
			return err
		}
		return tx.Create(draft).Error
	})
	if err != nil {
		logger.ErrorCtx(ctx, "create robot flow failed", zap.Error(err))
		return bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return nil
}

func (r *RobotFlowRepository) UpdateDraft(ctx context.Context, flow *model.RobotFlow, graphJSON string) error {
	err := r.GetDB().Transaction(ctx, func(tx *gorm.DB) error {
		result := WithTenantScope(tx.Model(&model.RobotFlow{}), flow.TenantID).
			Where("id = ?", flow.ID).
			Updates(map[string]interface{}{"flow_name": flow.FlowName, "status": flow.Status})
		if result.Error != nil {
			return result.Error
		}
		// The flow was loaded before the transaction; identical drafts can make
		// MySQL report zero affected rows, which must not be treated as missing.
		return WithTenantScope(tx.Model(&model.RobotFlowDraft{}), flow.TenantID).
			Where("flow_id = ?", flow.FlowID).
			Updates(map[string]interface{}{
				"flow_name":  flow.FlowName,
				"graph_json": graphJSON,
				"revision":   gorm.Expr("revision + 1"),
			}).Error
	})
	if err != nil {
		logger.ErrorCtx(ctx, "update robot flow draft failed", zap.Error(err), zap.String("flow_id", flow.FlowID))
		return bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return nil
}

// Publish serializes version-number allocation for one flow and stores the
// graph as an immutable snapshot before moving the current-version pointer.
func (r *RobotFlowRepository) Publish(ctx context.Context, flow *model.RobotFlow, graphJSON string, version *model.RobotFlowVersion) error {
	err := r.GetDB().Transaction(ctx, func(tx *gorm.DB) error {
		var locked model.RobotFlow
		if err := WithTenantScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}), flow.TenantID).
			Where("id = ?", flow.ID).First(&locked).Error; err != nil {
			return err
		}
		var maxNumber uint32
		if err := tx.Model(&model.RobotFlowVersion{}).
			Where("tenant_id = ? AND flow_id = ?", flow.TenantID, flow.FlowID).
			Select("COALESCE(MAX(version_number), 0)").Scan(&maxNumber).Error; err != nil {
			return err
		}
		version.VersionNumber = maxNumber + 1
		version.VersionNo = "v" + uintToString(version.VersionNumber)
		snapshot, err := flowdoc.SetVersion([]byte(graphJSON), version.VersionNo)
		if err != nil {
			return err
		}
		graphJSON = string(snapshot)
		version.GraphJSON = graphJSON
		version.GraphMD5 = fmt.Sprintf("%x", md5.Sum(snapshot))
		if err := tx.Create(version).Error; err != nil {
			return err
		}
		if err := WithTenantScope(tx.Model(&model.RobotFlow{}), flow.TenantID).Where("id = ?", flow.ID).
			Updates(map[string]interface{}{
				"flow_name":          flow.FlowName,
				"status":             "PUBLISHED",
				"current_version":    version.VersionNo,
				"current_version_id": version.ID,
			}).Error; err != nil {
			return err
		}
		return WithTenantScope(tx.Model(&model.RobotFlowDraft{}), flow.TenantID).
			Where("flow_id = ?", flow.FlowID).
			Updates(map[string]interface{}{"flow_name": flow.FlowName, "graph_json": graphJSON}).Error
	})
	if err != nil {
		logger.ErrorCtx(ctx, "publish robot flow failed", zap.Error(err), zap.String("flow_id", flow.FlowID))
		return bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	flow.Status = "PUBLISHED"
	flow.CurrentVersion = version.VersionNo
	flow.CurrentVersionID = version.ID
	return nil
}

func (r *RobotFlowRepository) ListVersions(ctx context.Context, tenantID uint64, flowID string) ([]*model.RobotFlowVersion, error) {
	var list []*model.RobotFlowVersion
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).
		Where("flow_id = ?", flowID).Order("version_number DESC").Find(&list).Error
	if err != nil {
		return nil, bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	return list, nil
}

func (r *RobotFlowRepository) GetVersionByID(ctx context.Context, tenantID, id uint64) (*model.RobotFlowVersion, error) {
	var version model.RobotFlowVersion
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).Where("id = ?", id).First(&version).Error
	if err != nil {
		return nil, robotRepoError(ctx, err, "get robot flow version")
	}
	return &version, nil
}

func (r *RobotFlowRepository) GetVersionByNo(ctx context.Context, tenantID uint64, flowID, versionNo string) (*model.RobotFlowVersion, error) {
	var version model.RobotFlowVersion
	err := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).
		Where("flow_id = ? AND version_no = ?", flowID, versionNo).First(&version).Error
	if err != nil {
		return nil, robotRepoError(ctx, err, "get robot flow version by number")
	}
	return &version, nil
}

// GetPublishedInternal serves immutable graphs to dialog-engine. The internal
// API is authenticated separately and flow IDs are globally unique UUIDs.
// Tenant-scoped management calls must continue to use GetVersionByID/No.
func (r *RobotFlowRepository) GetPublishedInternal(ctx context.Context, flowID, versionNo string) (*model.RobotFlowVersion, error) {
	var version model.RobotFlowVersion
	query := r.GetDB().WithContext(ctx).Where("flow_id = ?", flowID)
	if versionNo != "" {
		query = query.Where("version_no = ?", versionNo)
	} else {
		query = query.Order("version_number DESC")
	}
	if err := query.First(&version).Error; err != nil {
		return nil, robotRepoError(ctx, err, "get published robot flow for runtime")
	}
	return &version, nil
}

func (r *RobotFlowRepository) Delete(ctx context.Context, tenantID uint64, flowID string) error {
	result := WithTenantScope(r.GetDB().WithContext(ctx), tenantID).
		Where("flow_id = ?", flowID).Delete(&model.RobotFlow{})
	if result.Error != nil {
		return bizerrors.WrapWithCode(result.Error, bizerrors.CodeDBError, bizerrors.MsgDBError)
	}
	if result.RowsAffected == 0 {
		return bizerrors.ErrNotFound
	}
	return nil
}

func robotRepoError(ctx context.Context, err error, action string) error {
	if err == gorm.ErrRecordNotFound {
		return bizerrors.ErrNotFound
	}
	logger.ErrorCtx(ctx, action+" failed", zap.Error(err))
	return bizerrors.WrapWithCode(err, bizerrors.CodeDBError, bizerrors.MsgDBError)
}

func uintToString(v uint32) string {
	if v == 0 {
		return "0"
	}
	var buf [10]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
