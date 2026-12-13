package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrClaudePoolTurnstile       = infraerrors.ServiceUnavailable("CLAUDE_POOL_TURNSTILE_REQUIRED", "")
	ErrClaudePoolNoCredentials   = infraerrors.ServiceUnavailable("CLAUDE_POOL_NO_CREDENTIALS", "尚未配置账号密码或访问令牌")
	ErrClaudePoolLoginFailed     = infraerrors.ServiceUnavailable("CLAUDE_POOL_LOGIN_FAILED", "登录失败")
	ErrClaudePoolUpstreamFailed  = infraerrors.ServiceUnavailable("CLAUDE_POOL_UPSTREAM_FAILED", "获取数据失败")
	ErrClaudePoolUpstreamInvalid = infraerrors.ServiceUnavailable("CLAUDE_POOL_UPSTREAM_INVALID_RESPONSE", "数据格式异常")
)

const (
	claudePoolUpstreamTimeout = 10 * time.Second
	claudePoolFailureCooldown = 60 * time.Second
	claudePoolForceGap        = 5 * time.Second
	claudePoolTokenSafetyGap  = 2 * time.Minute
)

// ClaudePoolWindow 是单个账号的一条用量窗口。
type ClaudePoolWindow struct {
	Kind        string  `json:"kind"`
	Utilization float64 `json:"utilization"`
	ResetsAt    string  `json:"resets_at"`
}

// ClaudePoolItem 是号池里的一个账号。
type ClaudePoolItem struct {
	Name         string             `json:"name"`
	Status       string             `json:"status"`
	ObservedAt   string             `json:"observed_at"`
	UsageWindows []ClaudePoolWindow `json:"usage_windows"`
}

// ClaudePoolSnapshot 是对外的号池快照。
type ClaudePoolSnapshot struct {
	ServedAt        string           `json:"served_at"`
	FetchedAt       string           `json:"fetched_at"`
	SyncedAt        string           `json:"synced_at"`
	Stale           bool             `json:"stale"`
	CacheAgeSeconds int              `json:"cache_age_seconds"`
	PollSeconds     int              `json:"poll_seconds"`
	Items           []ClaudePoolItem `json:"items"`
}

type claudePoolUpstreamPayload struct {
	Stale     bool             `json:"stale"`
	FetchedAt string           `json:"fetched_at"`
	SyncedAt  string           `json:"synced_at"`
	Items     []ClaudePoolItem `json:"items"`
}

type claudePoolAuthEnvelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Reason  string `json:"reason"`
	Data    *struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	} `json:"data"`
}

// ClaudePoolService 负责用后台配置的账号密码登录上游并取回号池快照。
//
// 所有上游调用都在服务端完成，浏览器只会看到本服务的 JSON。
type ClaudePoolService struct {
	settings *SettingService
	client   *http.Client
	now      func() time.Time

	mu             sync.Mutex
	cache          *ClaudePoolSnapshot
	cachedAt       time.Time
	lastTry        time.Time
	lastErr        error
	lastErrAt      time.Time
	accessToken    string
	tokenExpiresAt time.Time
	refreshToken   string
	rejectedStatic string
}

// NewClaudePoolService 创建号池取数服务。
func NewClaudePoolService(settings *SettingService) *ClaudePoolService {
	return &ClaudePoolService{
		settings: settings,
		client:   &http.Client{Timeout: claudePoolUpstreamTimeout},
		now:      time.Now,
	}
}

// Snapshot 返回号池快照：缓存未过期直接命中，取数失败时回退旧快照并标记 stale。
func (s *ClaudePoolService) Snapshot(ctx context.Context, force bool) (*ClaudePoolSnapshot, error) {
	cfg, err := s.settings.ClaudePoolRuntimeConfig(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return nil, ErrClaudePoolDisabled
	}
	if strings.TrimSpace(cfg.Upstream) == "" {
		return nil, ErrClaudePoolNotConfigured
	}
	if strings.TrimSpace(cfg.AccessToken) == "" && strings.TrimSpace(cfg.RefreshToken) == "" &&
		(strings.TrimSpace(cfg.Email) == "" || strings.TrimSpace(cfg.Password) == "") {
		return nil, ErrClaudePoolNoCredentials
	}

	ttl := time.Duration(cfg.CacheTTLSeconds) * time.Second

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if s.cache != nil {
		age := now.Sub(s.cachedAt)
		if !force && age < ttl {
			return s.cachedSnapshotLocked(cfg, age, false), nil
		}
		if force && now.Sub(s.lastTry) < claudePoolForceGap {
			return s.cachedSnapshotLocked(cfg, age, false), nil
		}
	}
	if s.cache == nil && s.lastErr != nil && now.Sub(s.lastErrAt) < claudePoolFailureCooldown {
		return nil, s.lastErr
	}

	s.lastTry = now
	snapshot, err := s.fetchLocked(ctx, cfg)
	if err != nil {
		s.lastErr = err
		s.lastErrAt = now
		if s.cache != nil {
			age := now.Sub(s.cachedAt)
			return s.cachedSnapshotLocked(cfg, age, true), nil
		}
		return nil, err
	}

	snapshot.PollSeconds = cfg.PollSeconds
	snapshot.ServedAt = now.Format(time.RFC3339)
	s.cache = snapshot
	s.cachedAt = now
	s.lastErr = nil
	return s.copySnapshotLocked(snapshot), nil
}

func (s *ClaudePoolService) cachedSnapshotLocked(cfg ClaudePoolRuntimeConfig, age time.Duration, stale bool) *ClaudePoolSnapshot {
	out := s.copySnapshotLocked(s.cache)
	out.CacheAgeSeconds = int(age.Seconds())
	out.Stale = stale || s.cache.Stale
	out.PollSeconds = cfg.PollSeconds
	out.ServedAt = s.now().Format(time.RFC3339)
	return out
}

func (s *ClaudePoolService) copySnapshotLocked(snapshot *ClaudePoolSnapshot) *ClaudePoolSnapshot {
	if snapshot == nil {
		return nil
	}
	out := *snapshot
	out.Items = make([]ClaudePoolItem, len(snapshot.Items))
	copy(out.Items, snapshot.Items)
	return &out
}

func (s *ClaudePoolService) fetchLocked(ctx context.Context, cfg ClaudePoolRuntimeConfig) (*ClaudePoolSnapshot, error) {
	token, err := s.tokenLocked(ctx, cfg)
	if err != nil {
		return nil, err
	}

	body, status, err := s.getLocked(ctx, cfg.Upstream+"/pool-status/api", token)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		s.clearTokenLocked()
		token, err = s.tokenLocked(ctx, cfg)
		if err != nil {
			return nil, err
		}
		body, status, err = s.getLocked(ctx, cfg.Upstream+"/pool-status/api", token)
		if err != nil {
			return nil, err
		}
	}
	if status != http.StatusOK {
		var e struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &e)
		msg := strings.TrimSpace(e.Message)
		if msg == "" {
			msg = "请求失败（HTTP " + strconv.Itoa(status) + "）"
		}
		return nil, claudePoolErrorWithMessage(ErrClaudePoolUpstreamFailed, msg)
	}

	var payload claudePoolUpstreamPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, ErrClaudePoolUpstreamInvalid.WithCause(err)
	}
	if payload.Items == nil {
		payload.Items = []ClaudePoolItem{}
	}
	return &ClaudePoolSnapshot{
		FetchedAt: payload.FetchedAt,
		SyncedAt:  payload.SyncedAt,
		Stale:     payload.Stale,
		Items:     payload.Items,
	}, nil
}

func (s *ClaudePoolService) tokenLocked(ctx context.Context, cfg ClaudePoolRuntimeConfig) (string, error) {
	now := s.now()
	if s.accessToken != "" && (s.tokenExpiresAt.IsZero() || now.Before(s.tokenExpiresAt.Add(-claudePoolTokenSafetyGap))) {
		return s.accessToken, nil
	}

	if s.refreshToken == "" && strings.TrimSpace(cfg.RefreshToken) != "" {
		s.refreshToken = strings.TrimSpace(cfg.RefreshToken)
	}

	var lastErr error
	if s.refreshToken != "" {
		if err := s.authLocked(ctx, cfg, "/api/v1/auth/refresh", map[string]string{
			"refresh_token": s.refreshToken,
		}); err == nil {
			return s.accessToken, nil
		} else if appErr, ok := err.(*infraerrors.ApplicationError); ok && appErr.Code == http.StatusUnauthorized {
			// 刷新令牌被上游判废，继续走后续兜底。
			s.refreshToken = ""
		} else {
			lastErr = err
		}
	}

	// 后台预置的访问令牌（浏览器登录后复制），用于上游登录被人机验证拦截的场景。
	if static := strings.TrimSpace(cfg.AccessToken); static != "" && static != s.rejectedStatic {
		s.accessToken = static
		s.tokenExpiresAt = time.Time{}
		return s.accessToken, nil
	}

	if strings.TrimSpace(cfg.Email) != "" && strings.TrimSpace(cfg.Password) != "" {
		if err := s.authLocked(ctx, cfg, "/api/v1/auth/login", map[string]string{
			"email":    cfg.Email,
			"password": cfg.Password,
		}); err != nil {
			if lastErr != nil {
				return "", lastErr
			}
			return "", err
		}
		return s.accessToken, nil
	}

	if lastErr != nil {
		return "", lastErr
	}
	return "", ErrClaudePoolNoCredentials
}

func (s *ClaudePoolService) authLocked(ctx context.Context, cfg ClaudePoolRuntimeConfig, path string, payload map[string]string) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ErrClaudePoolLoginFailed.WithCause(err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Upstream+path, strings.NewReader(string(raw)))
	if err != nil {
		return ErrClaudePoolLoginFailed.WithCause(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return claudePoolErrorWithMessage(ErrClaudePoolUpstreamFailed, "网络请求失败").WithCause(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var env claudePoolAuthEnvelope
	_ = json.Unmarshal(body, &env)

	if resp.StatusCode != http.StatusOK || env.Data == nil || env.Data.AccessToken == "" {
		if env.Reason == "TURNSTILE_VERIFICATION_FAILED" || strings.Contains(strings.ToLower(env.Message), "turnstile") {
			return ErrClaudePoolTurnstile
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return infraerrors.Unauthorized("CLAUDE_POOL_LOGIN_REJECTED", claudePoolFirstNonEmpty(env.Message, "登录失败"))
		}
		return claudePoolErrorWithMessage(ErrClaudePoolLoginFailed, claudePoolFirstNonEmpty(env.Message, "登录失败"))
	}

	s.accessToken = env.Data.AccessToken
	if env.Data.RefreshToken != "" {
		s.refreshToken = env.Data.RefreshToken
	}
	if env.Data.ExpiresIn > 0 {
		s.tokenExpiresAt = s.now().Add(time.Duration(env.Data.ExpiresIn) * time.Second)
	} else {
		s.tokenExpiresAt = time.Time{}
	}
	return nil
}

func (s *ClaudePoolService) clearTokenLocked() {
	s.rejectedStatic = s.accessToken
	s.accessToken = ""
	s.tokenExpiresAt = time.Time{}
}

func (s *ClaudePoolService) getLocked(ctx context.Context, url, token string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, ErrClaudePoolUpstreamFailed.WithCause(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, claudePoolErrorWithMessage(ErrClaudePoolUpstreamFailed, "网络请求失败").WithCause(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, 0, claudePoolErrorWithMessage(ErrClaudePoolUpstreamFailed, "读取响应失败").WithCause(err)
	}
	return body, resp.StatusCode, nil
}

func claudePoolFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// claudePoolErrorWithMessage 复制一个带自定义文案的应用错误（不修改全局变量）。
func claudePoolErrorWithMessage(base *infraerrors.ApplicationError, message string) *infraerrors.ApplicationError {
	if base == nil {
		return nil
	}
	clone := *base
	clone.Message = message
	return &clone
}
