package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"golang.org/x/sync/singleflight"
)

// 上游余额探测：直接复用中转站的用量接口读取余额，结果快照写入 accounts.extra。
//
// 兼容两种上游：
//   - sub2api 系：GET {base}/v1/usage，用账号自身的 API Key 认证，返回 balance
//   - new-api 系：GET {base}/api/user/self，需要额外的访问令牌与用户 ID
//     （credentials.balance_access_token / balance_user_id），余额 = quota / 500000
const (
	UpstreamBalanceExtraKey = "upstream_balance"

	upstreamBalanceRequestTimeout = 10 * time.Second
	upstreamBalanceMaxBodyBytes   = 64 * 1024
	upstreamBalanceNewAPIUnit     = 500000.0
)

const (
	UpstreamBalanceStatusOK          = "ok"
	UpstreamBalanceStatusUnsupported = "unsupported"
	UpstreamBalanceStatusFailed      = "failed"
)

// UpstreamBalanceSnapshot 是可持久化的余额快照（写入 accounts.extra）。
type UpstreamBalanceSnapshot struct {
	Status     string     `json:"status"`
	Balance    *float64   `json:"balance,omitempty"`
	Unit       string     `json:"unit,omitempty"`
	PlanName   string     `json:"plan_name,omitempty"`
	QuotaLimit *float64   `json:"quota_limit,omitempty"`
	QuotaUsed  *float64   `json:"quota_used,omitempty"`
	Source     string     `json:"source,omitempty"`
	HTTPStatus int        `json:"http_status,omitempty"`
	LastError  string     `json:"last_error,omitempty"`
	ReceivedAt *time.Time `json:"received_at,omitempty"`
}

var (
	ErrUpstreamBalanceUnavailable = infraerrors.ServiceUnavailable(
		"UPSTREAM_BALANCE_UNAVAILABLE", "upstream balance probe is unavailable",
	)
	ErrUpstreamBalanceAccountInvalid = infraerrors.BadRequest(
		"UPSTREAM_BALANCE_ACCOUNT_INVALID", "account is not an API key account",
	)
)

// UpstreamBalanceService 查询 API Key 账号在其上游站点上的余额。
type UpstreamBalanceService struct {
	accountRepo  AccountRepository
	httpUpstream HTTPUpstream
	cfg          *config.Config
	flight       singleflight.Group
}

// NewUpstreamBalanceService 构造上游余额探测服务。
func NewUpstreamBalanceService(
	accountRepo AccountRepository,
	httpUpstream HTTPUpstream,
	cfg *config.Config,
) *UpstreamBalanceService {
	return &UpstreamBalanceService{
		accountRepo:  accountRepo,
		httpUpstream: httpUpstream,
		cfg:          cfg,
	}
}

// ProbeAccount 查询指定账号的上游余额并写入快照。
func (s *UpstreamBalanceService) ProbeAccount(ctx context.Context, accountID int64) (*UpstreamBalanceSnapshot, error) {
	if s == nil || s.accountRepo == nil || s.httpUpstream == nil {
		return nil, ErrUpstreamBalanceUnavailable
	}
	value, err, _ := s.flight.Do(strconv.FormatInt(accountID, 10), func() (any, error) {
		return s.probeAccount(ctx, accountID)
	})
	if err != nil {
		return nil, err
	}
	snapshot, _ := value.(*UpstreamBalanceSnapshot)
	if snapshot == nil {
		return nil, ErrUpstreamBalanceUnavailable
	}
	return snapshot, nil
}

func (s *UpstreamBalanceService) probeAccount(ctx context.Context, accountID int64) (*UpstreamBalanceSnapshot, error) {
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if account == nil || account.Type != AccountTypeAPIKey || account.Platform == PlatformComposite {
		return nil, ErrUpstreamBalanceAccountInvalid
	}

	snapshot := s.querySub2APIUsage(ctx, account)
	if snapshot == nil {
		snapshot = s.queryNewAPIUserSelf(ctx, account)
	}
	if snapshot == nil {
		snapshot = &UpstreamBalanceSnapshot{
			Status:    UpstreamBalanceStatusUnsupported,
			LastError: "upstream balance endpoint is not available",
		}
	}

	now := time.Now().UTC()
	if snapshot.Status == UpstreamBalanceStatusOK {
		snapshot.ReceivedAt = &now
	}
	if err := s.accountRepo.UpdateExtra(ctx, account.ID, map[string]any{UpstreamBalanceExtraKey: snapshot}); err != nil {
		return nil, fmt.Errorf("persist upstream balance: %w", err)
	}
	return snapshot, nil
}

// querySub2APIUsage 调用 sub2api 的 /v1/usage（用账号自身的 API Key 认证）。
func (s *UpstreamBalanceService) querySub2APIUsage(ctx context.Context, account *Account) *UpstreamBalanceSnapshot {
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return nil
	}
	baseURL, ok := s.resolveBaseURL(account)
	if !ok {
		return nil
	}

	body, status, err := s.fetch(ctx, account, upstreamBalanceRootURL(baseURL)+"/v1/usage", map[string]string{
		"Authorization": "Bearer " + apiKey,
	})
	if err != nil {
		return nil
	}
	if status != http.StatusOK {
		return nil
	}

	var payload struct {
		Balance   *float64 `json:"balance"`
		Unit      string   `json:"unit"`
		PlanName  string   `json:"planName"`
		PlanName2 string   `json:"plan_name"`
		IsValid   *bool    `json:"isValid"`
		Quota     struct {
			Limit *float64 `json:"limit"`
			Used  *float64 `json:"used"`
		} `json:"quota"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}

	snapshot := &UpstreamBalanceSnapshot{Status: UpstreamBalanceStatusOK, Source: "sub2api", HTTPStatus: status}
	if payload.Balance != nil {
		value := *payload.Balance
		snapshot.Balance = &value
	}
	if payload.Quota.Limit != nil {
		value := *payload.Quota.Limit
		snapshot.QuotaLimit = &value
	}
	if payload.Quota.Used != nil {
		value := *payload.Quota.Used
		snapshot.QuotaUsed = &value
	}
	if snapshot.Balance == nil && snapshot.QuotaLimit != nil && *snapshot.QuotaLimit > 0 {
		remaining := *snapshot.QuotaLimit
		if snapshot.QuotaUsed != nil {
			remaining -= *snapshot.QuotaUsed
		}
		snapshot.Balance = &remaining
	}
	snapshot.Unit = strings.TrimSpace(payload.Unit)
	if snapshot.Unit == "" {
		snapshot.Unit = "USD"
	}
	snapshot.PlanName = strings.TrimSpace(payload.PlanName)
	if snapshot.PlanName == "" {
		snapshot.PlanName = strings.TrimSpace(payload.PlanName2)
	}
	if payload.IsValid != nil && !*payload.IsValid {
		snapshot.Status = UpstreamBalanceStatusFailed
		snapshot.LastError = "upstream reports the key as invalid"
	}
	if snapshot.Balance == nil && snapshot.Status == UpstreamBalanceStatusOK {
		snapshot.Status = UpstreamBalanceStatusFailed
		snapshot.LastError = "upstream response has no balance field"
	}
	return snapshot
}

// queryNewAPIUserSelf 调用 new-api 的 /api/user/self（需要额外的访问令牌与用户 ID）。
func (s *UpstreamBalanceService) queryNewAPIUserSelf(ctx context.Context, account *Account) *UpstreamBalanceSnapshot {
	accessToken := strings.TrimSpace(account.GetCredential("balance_access_token"))
	userID := strings.TrimSpace(account.GetCredential("balance_user_id"))
	if accessToken == "" || userID == "" {
		return nil
	}
	baseURL, ok := s.resolveBaseURL(account)
	if !ok {
		return nil
	}

	body, status, err := s.fetch(ctx, account, upstreamBalanceRootURL(baseURL)+"/api/user/self", map[string]string{
		"Authorization": "Bearer " + accessToken,
		"New-Api-User":  userID,
	})
	if err != nil || status != http.StatusOK {
		return nil
	}

	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			Quota     *float64 `json:"quota"`
			UsedQuota *float64 `json:"used_quota"`
			Group     string   `json:"group"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || !payload.Success || payload.Data.Quota == nil {
		return nil
	}

	balance := *payload.Data.Quota / upstreamBalanceNewAPIUnit
	snapshot := &UpstreamBalanceSnapshot{
		Status:     UpstreamBalanceStatusOK,
		Balance:    &balance,
		Unit:       "USD",
		PlanName:   strings.TrimSpace(payload.Data.Group),
		Source:     "newapi",
		HTTPStatus: status,
	}
	if payload.Data.UsedQuota != nil {
		used := *payload.Data.UsedQuota / upstreamBalanceNewAPIUnit
		snapshot.QuotaUsed = &used
		total := balance + used
		snapshot.QuotaLimit = &total
	}
	return snapshot
}

func (s *UpstreamBalanceService) resolveBaseURL(account *Account) (string, bool) {
	baseURL := strings.TrimSpace(account.GetCredential("base_url"))
	if baseURL == "" {
		return "", false
	}
	// 官方 API 域没有中转站的用量/余额端点，直接用账号 Key 请求官方域没有意义。
	if upstreamBillingProbeTargetIsOfficialAPI(baseURL) {
		return "", false
	}
	normalized, err := s.validateBaseURL(baseURL)
	if err != nil {
		return "", false
	}
	return normalized, true
}

func (s *UpstreamBalanceService) validateBaseURL(raw string) (string, error) {
	if s.cfg == nil {
		return "", errors.New("config is not available")
	}
	if !s.cfg.Security.URLAllowlist.Enabled {
		return urlvalidator.ValidateURLFormat(raw, s.cfg.Security.URLAllowlist.AllowInsecureHTTP)
	}
	return urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{
		AllowedHosts:     s.cfg.Security.URLAllowlist.UpstreamHosts,
		RequireAllowlist: true,
		AllowPrivate:     s.cfg.Security.URLAllowlist.AllowPrivateHosts,
	})
}

func (s *UpstreamBalanceService) fetch(
	ctx context.Context,
	account *Account,
	targetURL string,
	headers map[string]string,
) ([]byte, int, error) {
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	reqCtx, cancel := context.WithTimeout(ctx, upstreamBalanceRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sub2api/balance-probe")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	account.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := s.httpUpstream.DoWithTLS(req, proxyURL, account.ID, account.Concurrency, nil)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, upstreamBalanceMaxBodyBytes))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, fmt.Errorf("status=%d", resp.StatusCode)
	}
	return body, resp.StatusCode, nil
}

// upstreamBalanceRootURL 去掉末尾斜杠与 /v1 后缀，得到上游站点根地址。
func upstreamBalanceRootURL(base string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(trimmed, "/v1") {
		trimmed = strings.TrimSuffix(trimmed, "/v1")
	}
	return strings.TrimRight(trimmed, "/")
}
