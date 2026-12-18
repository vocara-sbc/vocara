package handler

import (
	"context"

	"vocara/admin/internal/repository"
	"vocara/admin/internal/service"
	"vocara/pkg/response"

	"github.com/cloudwego/hertz/pkg/app"
)

type RobotHandler struct {
	robotSvc *service.RobotService
}

func NewRobotHandler(robotSvc *service.RobotService) *RobotHandler {
	return &RobotHandler{robotSvc: robotSvc}
}

func (h *RobotHandler) Page(ctx context.Context, c *app.RequestContext) {
	q := &repository.RobotPageQuery{}
	if err := c.BindAndValidate(q); err != nil {
		BindError(c, err)
		return
	}
	list, total, err := h.robotSvc.Page(ctx, GetTenantID(ctx, c), q)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询机器人失败"))
		return
	}
	PageSuccess(c, list, total, q.Page, q.PageSize)
}

func (h *RobotHandler) List(ctx context.Context, c *app.RequestContext) {
	list, err := h.robotSvc.ListEnabled(ctx, GetTenantID(ctx, c))
	if err != nil {
		response.Fail(c, WrapErr(err, "查询启用机器人失败"))
		return
	}
	response.OK(c, list)
}

func (h *RobotHandler) Get(ctx context.Context, c *app.RequestContext) {
	id := ParseUintParam(c, "id")
	if id == 0 {
		response.FailParamError(c, "机器人ID不能为空")
		return
	}
	robot, err := h.robotSvc.GetByID(ctx, GetTenantID(ctx, c), id)
	if err != nil {
		response.Fail(c, WrapErr(err, "查询机器人失败"))
		return
	}
	response.OK(c, robot)
}

func (h *RobotHandler) Save(ctx context.Context, c *app.RequestContext) {
	dto := &service.RobotSaveDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	robot, err := h.robotSvc.Create(ctx, GetTenantID(ctx, c), dto)
	if err != nil {
		response.Fail(c, WrapErr(err, "创建机器人失败"))
		return
	}
	response.OK(c, robot)
}

func (h *RobotHandler) Update(ctx context.Context, c *app.RequestContext) {
	dto := &service.RobotSaveDTO{}
	if err := c.BindAndValidate(dto); err != nil {
		BindError(c, err)
		return
	}
	if dto.ID == 0 {
		dto.ID = ParseUintParam(c, "id")
	}
	if err := h.robotSvc.Update(ctx, GetTenantID(ctx, c), dto); err != nil {
		response.Fail(c, WrapErr(err, "更新机器人失败"))
		return
	}
	response.OKNoContent(c)
}

func (h *RobotHandler) Delete(ctx context.Context, c *app.RequestContext) {
	id := ParseUintParam(c, "id")
	if id == 0 {
		response.FailParamError(c, "机器人ID不能为空")
		return
	}
	if err := h.robotSvc.Delete(ctx, GetTenantID(ctx, c), id); err != nil {
		response.Fail(c, WrapErr(err, "删除机器人失败"))
		return
	}
	response.OKNoContent(c)
}
