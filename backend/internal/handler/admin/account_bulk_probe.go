package admin

import (
	"context"
	"net/http"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// 一键刷新全部账号的上游余额 / 上游倍率（管理端批量操作）。
// 只处理 API Key 类型且非聚合平台的账号；单个账号失败不影响其它账号。

const (
	bulkBalanceProbeConcurrency = 5
	bulkProbeAccountPageSize    = 1000
)

type bulkBalanceProbeItem struct {
	AccountID int64                            `json:"account_id"`
	Snapshot  *service.UpstreamBalanceSnapshot `json:"snapshot,omitempty"`
	Error     string                           `json:"error,omitempty"`
}

// probeCandidateAccountIDs 返回可做上游探测的账号 ID（API Key 且非聚合）。
func (h *AccountHandler) probeCandidateAccountIDs(ctx context.Context) ([]int64, error) {
	accounts, _, err := h.adminService.ListAccounts(ctx, 1, bulkProbeAccountPageSize, "", service.AccountTypeAPIKey, "", "", 0, "", "", "")
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(accounts))
	for i := range accounts {
		account := accounts[i]
		if account.Type != service.AccountTypeAPIKey || account.Platform == service.PlatformComposite {
			continue
		}
		ids = append(ids, account.ID)
	}
	return ids, nil
}

// ProbeAllBalances 一键刷新所有账号的上游余额。
// POST /api/v1/admin/accounts/probe-all-balances
func (h *AccountHandler) ProbeAllBalances(c *gin.Context) {
	if h.upstreamBalance == nil {
		response.ErrorFrom(c, service.ErrUpstreamBalanceUnavailable)
		return
	}
	ids, err := h.probeCandidateAccountIDs(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	results := make([]bulkBalanceProbeItem, len(ids))
	sem := make(chan struct{}, bulkBalanceProbeConcurrency)
	var wg sync.WaitGroup
	for i, accountID := range ids {
		i, accountID := i, accountID
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i].AccountID = accountID
			snapshot, probeErr := h.upstreamBalance.ProbeAccount(c.Request.Context(), accountID)
			if probeErr != nil {
				results[i].Error = probeErr.Error()
				return
			}
			results[i].Snapshot = snapshot
		}()
	}
	wg.Wait()
	response.Success(c, gin.H{"results": results, "total": len(results)})
}

// ProbeAllUpstreamBilling 一键刷新所有账号的上游声明倍率。
// POST /api/v1/admin/accounts/probe-all-upstream-billing
func (h *AccountHandler) ProbeAllUpstreamBilling(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, service.ErrUpstreamBillingProbeUnavailable)
		return
	}
	ids, err := h.probeCandidateAccountIDs(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	results := make([]service.UpstreamBillingProbeResult, 0, len(ids))
	// ProbeAccounts 内部已按并发处理，并按批次上限截断，这里按批次切分。
	for start := 0; start < len(ids); start += service.UpstreamBillingProbeMaxBatchSize {
		end := start + service.UpstreamBillingProbeMaxBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		results = append(results, h.upstreamBillingProbe.ProbeAccounts(c.Request.Context(), ids[start:end])...)
	}
	response.Success(c, gin.H{"results": results, "total": len(results)})
}
