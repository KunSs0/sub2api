package service

import (
	"context"
	"net/url"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrClaudePoolNotConfigured = infraerrors.ServiceUnavailable("CLAUDE_POOL_NOT_CONFIGURED", "claude pool sub service is not configured")
	ErrClaudePoolDisabled      = infraerrors.Forbidden("CLAUDE_POOL_DISABLED", "claude pool sub service is disabled")
	ErrClaudePoolForbidden     = infraerrors.Forbidden("CLAUDE_POOL_FORBIDDEN", "claude pool is not visible to this user")
	ErrClaudePoolUpstreamURL   = infraerrors.BadRequest("CLAUDE_POOL_UPSTREAM_INVALID", "upstream must be an http(s) URL")
	ErrClaudePoolAllowedUsers  = infraerrors.BadRequest("CLAUDE_POOL_ALLOWED_USERS_INVALID", "allowed user ids must be positive and at most 500 entries")
)

// claudePoolConfigRaw 读取 claude-pool 子服务的原始配置条目。
func (s *SettingService) claudePoolConfigRaw(ctx context.Context) (subServiceConfig, error) {
	if s == nil || s.settingRepo == nil {
		return subServiceConfig{}, ErrServiceUnavailable
	}
	configs, err := s.loadSubServiceConfigs(ctx)
	if err != nil {
		return subServiceConfig{}, err
	}
	cfg := configs[ClaudePoolSubServiceID]
	cfg.ID = ClaudePoolSubServiceID
	return cfg, nil
}

// GetClaudePoolConfig 返回 Claude 号池子服务的对外配置视图。
func (s *SettingService) GetClaudePoolConfig(ctx context.Context) (*ClaudePoolConfig, error) {
	cfg, err := s.claudePoolConfigRaw(ctx)
	if err != nil {
		return nil, err
	}
	return claudePoolConfigView(cfg), nil
}

// ClaudePoolRuntimeConfig 是给取数服务用的内部配置（含明文密码）。
type ClaudePoolRuntimeConfig struct {
	Enabled         bool
	Upstream        string
	Email           string
	Password        string
	AccessToken     string
	RefreshToken    string
	CacheTTLSeconds int
	PollSeconds     int
	AllowedUserIDs  []int64
}

// ClaudePoolRuntimeConfig 读取取数服务所需的完整配置。
func (s *SettingService) ClaudePoolRuntimeConfig(ctx context.Context) (ClaudePoolRuntimeConfig, error) {
	cfg, err := s.claudePoolConfigRaw(ctx)
	if err != nil {
		return ClaudePoolRuntimeConfig{}, err
	}
	view := claudePoolConfigView(cfg)
	return ClaudePoolRuntimeConfig{
		Enabled:         view.Enabled,
		Upstream:        view.Upstream,
		Email:           view.Email,
		Password:        cfg.ClaudePoolPassword,
		AccessToken:     cfg.ClaudePoolAccessToken,
		RefreshToken:    cfg.ClaudePoolRefreshToken,
		CacheTTLSeconds: view.CacheTTLSeconds,
		PollSeconds:     view.PollSeconds,
		AllowedUserIDs:  view.AllowedUserIDs,
	}, nil
}

// UpdateClaudePoolConfig 保存管理端提交的 Claude 号池配置。
func (s *SettingService) UpdateClaudePoolConfig(ctx context.Context, in ClaudePoolConfigUpdate) (*ClaudePoolConfig, error) {
	if s == nil || s.settingRepo == nil {
		return nil, ErrServiceUnavailable
	}

	configs, err := s.loadSubServiceConfigs(ctx)
	if err != nil {
		return nil, err
	}
	cfg := configs[ClaudePoolSubServiceID]
	cfg.ID = ClaudePoolSubServiceID

	if in.Upstream != nil {
		upstream, err := normalizeClaudePoolUpstream(*in.Upstream)
		if err != nil {
			return nil, err
		}
		cfg.ClaudePoolUpstream = upstream
	}
	if in.Email != nil {
		cfg.ClaudePoolEmail = strings.TrimSpace(*in.Email)
	}
	if in.Password != nil && strings.TrimSpace(*in.Password) != "" {
		cfg.ClaudePoolPassword = *in.Password
	}
	if in.AccessToken != nil && strings.TrimSpace(*in.AccessToken) != "" {
		cfg.ClaudePoolAccessToken = strings.TrimSpace(*in.AccessToken)
	}
	if in.RefreshToken != nil && strings.TrimSpace(*in.RefreshToken) != "" {
		cfg.ClaudePoolRefreshToken = strings.TrimSpace(*in.RefreshToken)
	}
	if in.ClearTokens != nil && *in.ClearTokens {
		cfg.ClaudePoolAccessToken = ""
		cfg.ClaudePoolRefreshToken = ""
	}
	if in.Enabled != nil {
		value := *in.Enabled
		cfg.Enabled = &value
	}
	if in.CacheTTLSeconds != nil {
		cfg.ClaudePoolCacheTTLSeconds = clampInt(*in.CacheTTLSeconds, claudePoolMinCacheTTLSeconds, claudePoolMaxCacheTTLSeconds)
	}
	if in.PollSeconds != nil {
		cfg.ClaudePoolPollSeconds = clampInt(*in.PollSeconds, claudePoolMinPollSeconds, claudePoolMaxPollSeconds)
	}
	if in.AllowedUserIDs != nil {
		ids, err := normalizeClaudePoolAllowedUserIDs(in.AllowedUserIDs)
		if err != nil {
			return nil, err
		}
		cfg.ClaudePoolAllowedUserIDs = ids
	}

	configs[ClaudePoolSubServiceID] = cfg
	if err := s.saveSubServiceConfigs(ctx, configs); err != nil {
		return nil, err
	}
	return claudePoolConfigView(cfg), nil
}

// ClaudePoolVisibleTo 判断某个用户能否看到/访问 Claude 号池。
// 管理员始终可见；子服务关闭后任何人都不可见（含管理员）。
func (s *SettingService) ClaudePoolVisibleTo(ctx context.Context, userID int64, isAdmin bool) (bool, error) {
	cfg, err := s.claudePoolConfigRaw(ctx)
	if err != nil {
		return false, err
	}
	if cfg.Enabled != nil && !*cfg.Enabled {
		return false, nil
	}
	// 没有配置任何可见用户时，入口一律不显示（管理员也不例外）。
	if len(cfg.ClaudePoolAllowedUserIDs) == 0 {
		return false, nil
	}
	if isAdmin {
		return true, nil
	}
	for _, id := range cfg.ClaudePoolAllowedUserIDs {
		if id == userID && userID > 0 {
			return true, nil
		}
	}
	return false, nil
}

func claudePoolConfigView(cfg subServiceConfig) *ClaudePoolConfig {
	cacheTTL := cfg.ClaudePoolCacheTTLSeconds
	if cacheTTL <= 0 {
		cacheTTL = claudePoolDefaultCacheTTLSeconds
	}
	poll := cfg.ClaudePoolPollSeconds
	if poll <= 0 {
		poll = claudePoolDefaultPollSeconds
	}
	allowed := cfg.ClaudePoolAllowedUserIDs
	if allowed == nil {
		allowed = []int64{}
	}
	return &ClaudePoolConfig{
		Enabled:         cfg.Enabled == nil || *cfg.Enabled,
		Upstream:        cfg.ClaudePoolUpstream,
		Email:           cfg.ClaudePoolEmail,
		HasPassword:     strings.TrimSpace(cfg.ClaudePoolPassword) != "",
		HasAccessToken:  strings.TrimSpace(cfg.ClaudePoolAccessToken) != "",
		HasRefreshToken: strings.TrimSpace(cfg.ClaudePoolRefreshToken) != "",
		CacheTTLSeconds: cacheTTL,
		PollSeconds:     poll,
		AllowedUserIDs:  allowed,
	}
}

func normalizeClaudePoolUpstream(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrClaudePoolUpstreamURL
	}
	return strings.TrimRight(value, "/"), nil
}

func normalizeClaudePoolAllowedUserIDs(ids []int64) ([]int64, error) {
	if len(ids) > claudePoolMaxAllowedUsers {
		return nil, ErrClaudePoolAllowedUsers
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, ErrClaudePoolAllowedUsers
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func clampInt(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
