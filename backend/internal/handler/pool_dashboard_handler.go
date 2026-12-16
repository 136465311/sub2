package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type PoolDashboardHandler struct {
	service *service.PoolDashboardService
}

func NewPoolDashboardHandler(poolDashboardService *service.PoolDashboardService) *PoolDashboardHandler {
	return &PoolDashboardHandler{service: poolDashboardService}
}

func (h *PoolDashboardHandler) ListAccess(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请先登录")
		return
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	access, err := h.service.ListAccess(c.Request.Context(), subject.UserID, role == service.RoleAdmin)
	if err != nil {
		writePoolDashboardError(c, err)
		return
	}
	response.Success(c, access)
}

func (h *PoolDashboardHandler) Usage(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请先登录")
		return
	}
	groupID, ok := parsePoolDashboardGroupID(c)
	if !ok {
		response.BadRequest(c, "分组 ID 无效")
		return
	}
	fresh := false
	if c.Query("fresh") != "" {
		if c.Query("fresh") != "1" {
			response.BadRequest(c, "fresh 参数只支持值 1")
			return
		}
		fresh = true
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	data, err := h.service.Usage(c.Request.Context(), subject.UserID, groupID, fresh, role == service.RoleAdmin)
	if err != nil {
		writePoolDashboardError(c, err)
		return
	}
	response.Success(c, data)
}

func (h *PoolDashboardHandler) Trace(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请先登录")
		return
	}
	groupID, ok := parsePoolDashboardGroupID(c)
	if !ok {
		response.BadRequest(c, "分组 ID 无效")
		return
	}
	var body struct {
		RequestID   string `json:"request_id"`
		IncludeBody bool   `json:"include_body"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "请求体格式无效")
		return
	}
	body.RequestID = strings.TrimSpace(body.RequestID)
	role, _ := middleware.GetUserRoleFromContext(c)
	data, err := h.service.Trace(c.Request.Context(), subject.UserID, groupID, body.RequestID, body.IncludeBody, role == service.RoleAdmin)
	if err != nil {
		writePoolDashboardError(c, err)
		return
	}
	response.Success(c, data)
}

func (h *PoolDashboardHandler) AdminListGrants(c *gin.Context) {
	groupID, ok := parsePoolDashboardGroupID(c)
	if !ok {
		response.BadRequest(c, "分组 ID 无效")
		return
	}
	users, err := h.service.ListGrantedUsers(c.Request.Context(), groupID)
	if err != nil {
		writePoolDashboardError(c, err)
		return
	}
	response.Success(c, gin.H{"users": users})
}

func (h *PoolDashboardHandler) AdminReplaceGrants(c *gin.Context) {
	groupID, ok := parsePoolDashboardGroupID(c)
	if !ok {
		response.BadRequest(c, "分组 ID 无效")
		return
	}
	var body struct {
		UserIDs          []int64 `json:"user_ids"`
		AllowBodyUserIDs []int64 `json:"allow_body_user_ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "请求体格式无效")
		return
	}
	if body.UserIDs == nil {
		body.UserIDs = []int64{}
	}
	if body.AllowBodyUserIDs == nil {
		body.AllowBodyUserIDs = []int64{}
	}
	if err := h.service.ReplaceGrants(c.Request.Context(), groupID, body.UserIDs, body.AllowBodyUserIDs); err != nil {
		writePoolDashboardError(c, err)
		return
	}
	users, err := h.service.ListGrantedUsers(c.Request.Context(), groupID)
	if err != nil {
		writePoolDashboardError(c, err)
		return
	}
	response.Success(c, gin.H{"users": users})
}

func parsePoolDashboardGroupID(c *gin.Context) (int64, bool) {
	param := c.Param("groupId")
	if param == "" {
		param = c.Param("id")
	}
	groupID, err := strconv.ParseInt(param, 10, 64)
	return groupID, err == nil && groupID > 0
}

func writePoolDashboardError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrPoolDashboardDenied), errors.Is(err, service.ErrPoolDashboardBodyDenied):
		response.Forbidden(c, "你没有查看该号池数据的权限")
	case errors.Is(err, service.ErrPoolDashboardBadInput), errors.Is(err, service.ErrPoolDashboardBadGrant):
		response.BadRequest(c, "号池请求参数无效")
	case errors.Is(err, service.ErrPoolDashboardNoAccount):
		response.Error(c, http.StatusConflict, "该分组必须且只能配置一个号池账号")
	case errors.Is(err, service.ErrPoolDashboardAccountConfig):
		response.Error(c, http.StatusConflict, "授权前请确认分组只有一个账号，且配置了有效的 token5 地址和 API Key")
	case errors.Is(err, service.ErrPoolDashboardNotFound):
		response.NotFound(c, "上游暂未归档该请求，或请求 ID 不存在")
	case errors.Is(err, service.ErrGroupNotFound):
		response.NotFound(c, "分组不存在")
	case errors.Is(err, service.ErrPoolDashboardUpstream):
		response.Error(c, http.StatusBadGateway, "号池上游暂不可用，请稍后重试")
	default:
		response.InternalError(c, "号池数据读取失败")
	}
}
