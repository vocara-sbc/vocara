package handler

import (
	"context"

	"vocara/admin/internal/repository"
	"vocara/admin/internal/service"
	"vocara/pkg/response"

	"github.com/cloudwego/hertz/pkg/app"
)

type OutboundTaskHandler struct {
	taskSvc *service.OutboundTaskService
}

func NewOutboundTaskHandler(taskSvc *service.OutboundTaskService) *OutboundTaskHandler {
	return &OutboundTaskHandler{taskSvc: taskSvc}
}

func (h *OutboundTaskHandler) Page(ctx context.Context, c *app.RequestContext) {
	q := &repository.OutboundTaskPageQuery{}
	if err := c.BindAndValidate(q); err != nil {
		BindError(c, err)
		return
	}
	list, total, err := h.taskSvc.Page(ctx, GetTenantID(ctx, c), q)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询外呼任务失败"))
		return
	}
	PageSuccess(c, list, total, q.Page, q.PageSize)
}

func (h *OutboundTaskHandler) Get(ctx context.Context, c *app.RequestContext) {
	id := ParseUintParam(c, "id")
	if id == 0 {
		response.FailParamError(c, "任务ID不能为空")
		return
	}
	task, err := h.taskSvc.GetByID(ctx, GetTenantID(ctx, c), id)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询外呼任务失败"))
		return
	}
	response.OK(c, task)
}

func (h *OutboundTaskHandler) Save(ctx context.Context, c *app.RequestContext) {
	dto := &service.OutboundTaskSaveDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	task, err := h.taskSvc.Create(ctx, GetTenantID(ctx, c), dto)
	if err != nil {
		response.Fail(c, WrapErr(err, "创建外呼任务失败"))
		return
	}
	response.OK(c, task)
}

func (h *OutboundTaskHandler) Update(ctx context.Context, c *app.RequestContext) {
	dto := &service.OutboundTaskSaveDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	if dto.ID == 0 {
		dto.ID = ParseUintParam(c, "id")
	}
	if err := h.taskSvc.Update(ctx, GetTenantID(ctx, c), dto); err != nil {
		response.Fail(c, WrapErr(err, "更新外呼任务失败"))
		return
	}
	response.OKNoContent(c)
}

func (h *OutboundTaskHandler) Delete(ctx context.Context, c *app.RequestContext) {
	id := ParseUintParam(c, "id")
	if id == 0 {
		response.FailParamError(c, "任务ID不能为空")
		return
	}
	if err := h.taskSvc.Delete(ctx, GetTenantID(ctx, c), id); err != nil {
		response.Fail(c, WrapErr(err, "删除外呼任务失败"))
		return
	}
	response.OKNoContent(c)
}

func (h *OutboundTaskHandler) ImportContacts(ctx context.Context, c *app.RequestContext) {
	id := ParseUintParam(c, "id")
	if id == 0 {
		response.FailParamError(c, "任务ID不能为空")
		return
	}
	dto := &service.ContactImportDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	result, err := h.taskSvc.ImportContacts(ctx, GetTenantID(ctx, c), id, dto.Numbers)
	if err != nil {
		response.Fail(c, WrapErr(err, "导入外呼名单失败"))
		return
	}
	response.OK(c, result)
}

func (h *OutboundTaskHandler) ContactPage(ctx context.Context, c *app.RequestContext) {
	id := ParseUintParam(c, "id")
	if id == 0 {
		response.FailParamError(c, "任务ID不能为空")
		return
	}
	q := &repository.OutboundContactPageQuery{}
	if err := c.BindAndValidate(q); err != nil {
		BindError(c, err)
		return
	}
	list, total, err := h.taskSvc.ContactPage(ctx, GetTenantID(ctx, c), id, q)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询外呼名单失败"))
		return
	}
	PageSuccess(c, list, total, q.Page, q.PageSize)
}
