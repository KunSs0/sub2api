package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// ClaudePoolHandler 提供 Claude 号池的用户侧只读接口。
//
// 访问受子服务开关与用户白名单控制：管理员始终可见，其余用户必须在白名单里。
type ClaudePoolHandler struct {
	settings   *service.SettingService
	claudePool *service.ClaudePoolService
}

// NewClaudePoolHandler 创建号池用户侧处理器。
func NewClaudePoolHandler(settings *service.SettingService, claudePool *service.ClaudePoolService) *ClaudePoolHandler {
	return &ClaudePoolHandler{settings: settings, claudePool: claudePool}
}

// Access 返回当前用户能否看到号池入口。
// GET /api/v1/claude-pool/access
func (h *ClaudePoolHandler) Access(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	visible, err := h.settings.ClaudePoolVisibleTo(c.Request.Context(), subject.UserID, role == domain.RoleAdmin)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"visible": visible})
}

// Snapshot 返回号池快照。
// GET /api/v1/claude-pool
func (h *ClaudePoolHandler) Snapshot(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	visible, err := h.settings.ClaudePoolVisibleTo(c.Request.Context(), subject.UserID, role == domain.RoleAdmin)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !visible {
		response.ErrorFrom(c, service.ErrClaudePoolForbidden)
		return
	}

	snapshot, err := h.claudePool.Snapshot(c.Request.Context(), c.Query("refresh") == "1")
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, snapshot)
}
