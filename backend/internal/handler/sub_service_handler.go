package handler

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// SubServiceHandler 提供子服务（sub service）用户侧接口。
//
// 子服务的分组由管理员在管理端指定，用户侧只负责“取或开通”自己的服务 Key，
// 不接触分组、不创建 Key，从而做到登录后直接可用。
type SubServiceHandler struct {
	settingService *service.SettingService
	apiKeyService  *service.APIKeyService
	groupService   *service.GroupService
	gatewayService *service.GatewayService
}

// NewSubServiceHandler 创建子服务用户侧处理器
func NewSubServiceHandler(
	settingService *service.SettingService,
	apiKeyService *service.APIKeyService,
	groupService *service.GroupService,
	gatewayService *service.GatewayService,
) *SubServiceHandler {
	return &SubServiceHandler{
		settingService: settingService,
		apiKeyService:  apiKeyService,
		groupService:   groupService,
		gatewayService: gatewayService,
	}
}

// SubServiceKeyResponse 返回子服务 Key 的开通结果。
type SubServiceKeyResponse struct {
	ServiceID string `json:"service_id"`
	KeyID     int64  `json:"key_id"`
	Key       string `json:"key"`
	GroupID   *int64 `json:"group_id"`
	Status    string `json:"status"`
	Created   bool   `json:"created"`
}

// EnsureKey 取或开通当前用户在指定子服务下的 Key。
// POST /api/v1/sub-services/:id/key
func (h *SubServiceHandler) EnsureKey(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	svc, err := h.settingService.GetSubService(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	apiKey, created, err := h.apiKeyService.EnsureSubServiceKey(c.Request.Context(), subject.UserID, svc)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, SubServiceKeyResponse{
		ServiceID: svc.ID,
		KeyID:     apiKey.ID,
		Key:       apiKey.Key,
		GroupID:   apiKey.GroupID,
		Status:    apiKey.Status,
		Created:   created,
	})
}

// SubServiceModel 子服务可选模型。
type SubServiceModel struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
}

// SubServiceModelsResponse 子服务模型列表。
type SubServiceModelsResponse struct {
	ServiceID string            `json:"service_id"`
	GroupID   int64             `json:"group_id"`
	Platform  string            `json:"platform"`
	Models    []SubServiceModel `json:"models"`
}

// ListModels 返回子服务指定分组下当前可用的模型列表。
// GET /api/v1/sub-services/:id/models
func (h *SubServiceHandler) ListModels(c *gin.Context) {
	svc, err := h.settingService.GetSubService(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !svc.IsKeyService() {
		response.ErrorFrom(c, service.ErrSubServiceNotKey)
		return
	}
	if !svc.Enabled {
		response.ErrorFrom(c, service.ErrSubServiceDisabled)
		return
	}
	if svc.GroupID == nil || *svc.GroupID <= 0 {
		response.ErrorFrom(c, service.ErrSubServiceNoGroup)
		return
	}

	group, err := h.groupService.GetByID(c.Request.Context(), *svc.GroupID)
	if err != nil || group == nil {
		response.ErrorFrom(c, service.ErrSubServiceGroupInvalid)
		return
	}
	if group.Status != service.StatusActive {
		response.ErrorFrom(c, service.ErrSubServiceGroupInvalid)
		return
	}

	models := h.gatewayService.GetAvailableModels(c.Request.Context(), &group.ID, group.Platform)
	if group.ModelAllowlistEnabled() {
		source := models
		if len(source) == 0 {
			source = defaultModelIDsForPlatform(group.Platform)
		}
		models = group.ModelAllowlist.FilterForListing(source)
	}
	if len(models) == 0 {
		models = defaultModelIDsForPlatform(group.Platform)
	}

	out := make([]SubServiceModel, 0, len(models))
	for _, id := range models {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		out = append(out, SubServiceModel{ID: id, Platform: group.Platform})
	}

	response.Success(c, SubServiceModelsResponse{
		ServiceID: svc.ID,
		GroupID:   group.ID,
		Platform:  group.Platform,
		Models:    out,
	})
}
