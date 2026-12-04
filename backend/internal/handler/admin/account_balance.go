package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// ProbeAccountBalance 查询账号在其上游站点上的余额，并把快照写回 accounts.extra。
// POST /api/v1/admin/accounts/:id/balance
func (h *AccountHandler) ProbeAccountBalance(c *gin.Context) {
	if h == nil || h.upstreamBalance == nil {
		response.ErrorFrom(c, service.ErrUpstreamBalanceUnavailable)
		return
	}
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}

	snapshot, err := h.upstreamBalance.ProbeAccount(c.Request.Context(), accountID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{
		"account_id": accountID,
		"snapshot":   snapshot,
	})
}
