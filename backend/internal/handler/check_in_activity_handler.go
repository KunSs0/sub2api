package handler

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

var errCheckInUnavailableInSimpleMode = infraerrors.Forbidden("CHECK_IN_SIMPLE_MODE", "check-in activity requires balance billing")

// CheckInActivityHandler serves both the authenticated activity and its admin configuration.
type CheckInActivityHandler struct {
	activity   *service.CheckInActivityService
	simpleMode bool
}

func NewCheckInActivityHandler(activity *service.CheckInActivityService, cfg *config.Config) *CheckInActivityHandler {
	return &CheckInActivityHandler{activity: activity, simpleMode: cfg != nil && cfg.RunMode == config.RunModeSimple}
}

func (h *CheckInActivityHandler) GetConfig(c *gin.Context) {
	state, err := h.activity.Config(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, state)
}

func (h *CheckInActivityHandler) UpdateConfig(c *gin.Context) {
	var req service.CheckInConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid check-in configuration: "+err.Error())
		return
	}
	if h.simpleMode && req.Enabled {
		response.ErrorFrom(c, errCheckInUnavailableInSimpleMode)
		return
	}
	state, err := h.activity.SaveConfig(c.Request.Context(), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, state)
}

func (h *CheckInActivityHandler) Simulate(c *gin.Context) {
	var req service.CheckInSimulationInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid simulation request: "+err.Error())
		return
	}
	result, err := service.SimulateCheckIn(req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *CheckInActivityHandler) ListActivities(c *gin.Context) {
	h.writeStatus(c, true)
}

func (h *CheckInActivityHandler) Status(c *gin.Context) {
	h.writeStatus(c, false)
}

func (h *CheckInActivityHandler) writeStatus(c *gin.Context, list bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	result := service.CheckInStatus{Reason: "disabled", SignedDates: []string{}}
	if !h.simpleMode {
		var err error
		result, err = h.activity.Status(c.Request.Context(), subject.UserID)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
	}
	if list {
		response.Success(c, gin.H{"check_in": result})
		return
	}
	response.Success(c, result)
}

func (h *CheckInActivityHandler) Sign(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.simpleMode {
		response.ErrorFrom(c, errCheckInUnavailableInSimpleMode)
		return
	}
	result, err := h.activity.Sign(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *CheckInActivityHandler) UserRewards(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	page, pageSize := response.ParsePagination(c)
	h.writeRewards(c, service.CheckInRewardFilter{UserID: subject.UserID, Page: page, PageSize: pageSize})
}

func (h *CheckInActivityHandler) AdminRewards(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	filter := service.CheckInRewardFilter{
		Page: page, PageSize: pageSize, IncludeUserEmail: true,
		UserEmail: strings.TrimSpace(c.Query("user_email")),
		Kind:      strings.TrimSpace(c.Query("kind")), Status: strings.TrimSpace(c.Query("status")), Date: strings.TrimSpace(c.Query("date")),
	}
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		userID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || userID <= 0 {
			response.BadRequest(c, "user_id must be a positive integer")
			return
		}
		filter.UserID = userID
	}
	h.writeRewards(c, filter)
}

func (h *CheckInActivityHandler) writeRewards(c *gin.Context, filter service.CheckInRewardFilter) {
	result, err := h.activity.RewardsFiltered(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
