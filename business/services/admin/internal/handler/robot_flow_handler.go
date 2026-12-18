package handler

import (
	"context"
	"strings"

	"vocara/admin/internal/repository"
	"vocara/admin/internal/service"
	"vocara/pkg/response"

	"github.com/cloudwego/hertz/pkg/app"
)

type RobotFlowHandler struct {
	flowSvc *service.RobotFlowService
}

func NewRobotFlowHandler(flowSvc *service.RobotFlowService) *RobotFlowHandler {
	return &RobotFlowHandler{flowSvc: flowSvc}
}

func (h *RobotFlowHandler) Page(ctx context.Context, c *app.RequestContext) {
	tenantID := GetTenantID(ctx, c)
	q := &repository.RobotFlowPageQuery{}
	if err := c.BindAndValidate(q); err != nil {
		BindError(c, err)
		return
	}
	list, total, err := h.flowSvc.Page(ctx, tenantID, q)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询话术流程失败"))
		return
	}
	PageSuccess(c, list, total, q.Page, q.PageSize)
}

func (h *RobotFlowHandler) List(ctx context.Context, c *app.RequestContext) {
	list, err := h.flowSvc.List(ctx, GetTenantID(ctx, c))
	if err != nil {
		response.Fail(c, WrapErr(err, "查询话术流程列表失败"))
		return
	}
	response.OK(c, list)
}

func (h *RobotFlowHandler) Get(ctx context.Context, c *app.RequestContext) {
	flowID := c.Param("flowId")
	if flowID == "" {
		response.FailParamError(c, "流程ID不能为空")
		return
	}
	detail, err := h.flowSvc.GetDetail(ctx, GetTenantID(ctx, c), flowID)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询话术流程详情失败"))
		return
	}
	response.OK(c, detail)
}

func (h *RobotFlowHandler) Save(ctx context.Context, c *app.RequestContext) {
	dto := &service.FlowNameDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	detail, err := h.flowSvc.Create(ctx, GetTenantID(ctx, c), dto)
	if err != nil {
		response.Fail(c, WrapErr(err, "创建话术流程失败"))
		return
	}
	response.OK(c, detail)
}

func (h *RobotFlowHandler) SaveDraft(ctx context.Context, c *app.RequestContext) {
	flowID := c.Param("flowId")
	dto := &service.FlowDraftSaveDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	detail, err := h.flowSvc.SaveDraft(ctx, GetTenantID(ctx, c), flowID, dto)
	if err != nil {
		response.Fail(c, WrapErr(err, "保存话术草稿失败"))
		return
	}
	response.OK(c, detail)
}

func (h *RobotFlowHandler) Publish(ctx context.Context, c *app.RequestContext) {
	flowID := c.Param("flowId")
	dto := &service.FlowDraftSaveDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	result, err := h.flowSvc.Publish(
		ctx,
		GetTenantID(ctx, c),
		GetUserIDFromCtx(c),
		GetUsernameFromCtx(c),
		flowID,
		dto,
	)
	if err != nil {
		response.Fail(c, WrapErr(err, "发布话术流程失败"))
		return
	}
	response.OK(c, result)
}

func (h *RobotFlowHandler) Duplicate(ctx context.Context, c *app.RequestContext) {
	flowID := c.Param("flowId")
	detail, err := h.flowSvc.Duplicate(ctx, GetTenantID(ctx, c), flowID)
	if err != nil {
		response.Fail(c, WrapErr(err, "复制话术流程失败"))
		return
	}
	response.OK(c, detail)
}

func (h *RobotFlowHandler) Delete(ctx context.Context, c *app.RequestContext) {
	flowID := c.Param("flowId")
	if err := h.flowSvc.Delete(ctx, GetTenantID(ctx, c), flowID); err != nil {
		response.Fail(c, WrapErr(err, "删除话术流程失败"))
		return
	}
	response.OKNoContent(c)
}

func (h *RobotFlowHandler) Versions(ctx context.Context, c *app.RequestContext) {
	flowID := c.Param("flowId")
	list, err := h.flowSvc.ListVersions(ctx, GetTenantID(ctx, c), flowID)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询发布版本失败"))
		return
	}
	response.OK(c, list)
}

func (h *RobotFlowHandler) VersionDetail(ctx context.Context, c *app.RequestContext) {
	id := ParseUintParam(c, "id")
	if id == 0 {
		response.FailParamError(c, "版本ID不能为空")
		return
	}
	detail, err := h.flowSvc.GetVersionDetail(ctx, GetTenantID(ctx, c), id)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询发布版本详情失败"))
		return
	}
	response.OK(c, detail)
}

// Published serves the immutable graph to dialog-engine through the internal
// token middleware; it must not use JWT tenant context.
func (h *RobotFlowHandler) Published(ctx context.Context, c *app.RequestContext) {
	flowID := strings.TrimSpace(c.Query("flowId"))
	version := strings.TrimSpace(c.Query("version"))
	item, err := h.flowSvc.GetPublishedInternal(ctx, flowID, version)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询已发布话术流程失败"))
		return
	}
	response.OK(c, map[string]any{
		"flowId":      item.FlowID,
		"version":     item.VersionNo,
		"md5":         item.GraphMD5,
		"graphJson":   item.GraphJSON,
		"publishedAt": item.PublishedAt.Unix(),
	})
}
