package admin

import (
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// SubServiceHandler 管理预置子服务（sub service）的分组指定与启停。
//
// 子服务清单由服务端注册表固定，管理端不提供新增/删除，只做配置。
type SubServiceHandler struct {
	settingService *service.SettingService
	apiKeyService  *service.APIKeyService
	groupService   *service.GroupService
	checkIn        *service.CheckInActivityService
	balanceGrants  *service.ActivityBalanceGrantService
}

// NewSubServiceHandler 创建子服务管理处理器
func NewSubServiceHandler(
	settingService *service.SettingService,
	apiKeyService *service.APIKeyService,
	groupService *service.GroupService,
	checkIn *service.CheckInActivityService,
	balanceGrants *service.ActivityBalanceGrantService,
) *SubServiceHandler {
	return &SubServiceHandler{
		settingService: settingService,
		apiKeyService:  apiKeyService,
		groupService:   groupService,
		checkIn:        checkIn,
		balanceGrants:  balanceGrants,
	}
}

// BalanceGrants lists the original grants, including expired grants and those
// from subsequently refunded orders. It never changes a balance.
func (h *SubServiceHandler) BalanceGrants(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	f := service.ActivityBalanceGrantFilter{
		Page: page, PageSize: pageSize,
		Cause: strings.TrimSpace(c.Query("cause")), SourceNo: strings.TrimSpace(c.Query("source_no")),
	}
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		userID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || userID <= 0 {
			response.BadRequest(c, "user_id must be a positive integer")
			return
		}
		f.UserID = userID
	}
	result, err := h.balanceGrants.List(c.Request.Context(), f)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

type updateSubServiceRequest struct {
	GroupID *int64 `json:"group_id"` // 0 表示清空指定分组
	Enabled *bool  `json:"enabled"`
}

// List 返回全部预置子服务及其配置。
// GET /api/v1/admin/sub-services
func (h *SubServiceHandler) List(c *gin.Context) {
	items, err := h.settingService.ListSubServices(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if h.checkIn != nil {
		state, err := h.checkIn.Config(c.Request.Context())
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		for i := range items {
			if items[i].ID == service.CheckInSubServiceID {
				items[i].Enabled = state.Enabled
				break
			}
		}
	}
	response.Success(c, items)
}

// Update 更新指定子服务的分组与启停状态。
// PUT /api/v1/admin/sub-services/:id
func (h *SubServiceHandler) Update(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.ErrorFrom(c, service.ErrSubServiceNotFound)
		return
	}

	var req updateSubServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if req.GroupID != nil && *req.GroupID > 0 {
		group, err := h.groupService.GetByID(c.Request.Context(), *req.GroupID)
		if err != nil || group == nil {
			response.ErrorFrom(c, service.ErrSubServiceGroupInvalid)
			return
		}
		if group.Status != service.StatusActive {
			response.ErrorFrom(c, service.ErrSubServiceGroupInvalid)
			return
		}
	}

	saved, err := h.settingService.UpdateSubServiceConfig(c.Request.Context(), id, req.GroupID, req.Enabled)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, saved)
}

type adminSubServiceKey struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	UserEmail  string     `json:"user_email"`
	Key        string     `json:"key"`
	Name       string     `json:"name"`
	GroupID    *int64     `json:"group_id"`
	GroupName  string     `json:"group_name,omitempty"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// ListKeys 返回归属于该子服务的 Key（跨用户）。
// GET /api/v1/admin/sub-services/:id/keys?status=&page=&page_size=
func (h *SubServiceHandler) ListKeys(c *gin.Context) {
	svc, err := h.settingService.GetSubService(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	keys, err := h.apiKeyService.ListSubServiceKeys(c.Request.Context(), svc)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	status := strings.TrimSpace(c.Query("status"))
	page := parsePositiveInt(c.Query("page"), 1, 1, 100000)
	pageSize := parsePositiveInt(c.Query("page_size"), 20, 1, 200)

	filtered := make([]adminSubServiceKey, 0, len(keys))
	for i := range keys {
		key := keys[i]
		if status != "" && key.Status != status {
			continue
		}
		item := adminSubServiceKey{
			ID:         key.ID,
			UserID:     key.UserID,
			Key:        key.Key,
			Name:       key.Name,
			GroupID:    key.GroupID,
			Status:     key.Status,
			CreatedAt:  key.CreatedAt,
			LastUsedAt: key.LastUsedAt,
		}
		if key.User != nil {
			item.UserEmail = key.User.Email
		}
		if key.Group != nil {
			item.GroupName = key.Group.Name
		}
		filtered = append(filtered, item)
	}

	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	response.Success(c, gin.H{
		"items":     filtered[start:end],
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

type migrateSubServiceRequest struct {
	GroupID int64 `json:"group_id" binding:"required"`
}

// Migrate 把该子服务的全部 Key 迁移到目标分组。
// POST /api/v1/admin/sub-services/:id/migrate
func (h *SubServiceHandler) Migrate(c *gin.Context) {
	svc, err := h.settingService.GetSubService(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	var req migrateSubServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	affected, err := h.apiKeyService.MigrateSubServiceKeys(c.Request.Context(), svc, req.GroupID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"affected": affected})
}

func parsePositiveInt(raw string, fallback, min, max int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// updateClaudePoolConfigRequest 是 Claude 号池子服务的配置提交体。
// 指针为 nil 表示保持原值；password 为空串同样表示不修改。
type updateClaudePoolConfigRequest struct {
	Enabled         *bool   `json:"enabled"`
	Upstream        *string `json:"upstream"`
	Email           *string `json:"email"`
	Password        *string `json:"password"`
	AccessToken     *string `json:"access_token"`
	RefreshToken    *string `json:"refresh_token"`
	ClearTokens     *bool   `json:"clear_tokens"`
	CacheTTLSeconds *int    `json:"cache_ttl_seconds"`
	PollSeconds     *int    `json:"poll_seconds"`
	AllowedUserIDs  []int64 `json:"allowed_user_ids"`
}

// ClaudePoolConfig 读取 Claude 号池子服务配置。
// GET /api/v1/admin/sub-services/claude-pool/config
func (h *SubServiceHandler) ClaudePoolConfig(c *gin.Context) {
	cfg, err := h.settingService.GetClaudePoolConfig(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

// UpdateClaudePoolConfig 保存 Claude 号池子服务配置。
// PUT /api/v1/admin/sub-services/claude-pool/config
func (h *SubServiceHandler) UpdateClaudePoolConfig(c *gin.Context) {
	var req updateClaudePoolConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	cfg, err := h.settingService.UpdateClaudePoolConfig(c.Request.Context(), service.ClaudePoolConfigUpdate{
		Enabled:         req.Enabled,
		Upstream:        req.Upstream,
		Email:           req.Email,
		Password:        req.Password,
		AccessToken:     req.AccessToken,
		RefreshToken:    req.RefreshToken,
		ClearTokens:     req.ClearTokens,
		CacheTTLSeconds: req.CacheTTLSeconds,
		PollSeconds:     req.PollSeconds,
		AllowedUserIDs:  req.AllowedUserIDs,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}
