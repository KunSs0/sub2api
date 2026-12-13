package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	SubServiceTypeKey      = "key"
	SubServiceTypeActivity = "activity"
	SubServiceTypePool     = "pool"
	CheckInSubServiceID    = "check-in"
	ClaudePoolSubServiceID = "claude-pool"
)

// SubService is a built-in service with a type-specific configuration surface.
type SubService struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	DisplayName string    `json:"display_name"`
	Description string    `json:"description,omitempty"`
	GroupID     *int64    `json:"group_id"`
	KeyName     string    `json:"key_name"`
	Enabled     bool      `json:"enabled"`
	SortOrder   int       `json:"sort_order"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s *SubService) IsKeyService() bool {
	return s != nil && (s.Type == SubServiceTypeKey || s.Type == "")
}

// SubServiceDefinition 是子服务的静态定义（编译期确定）。
type SubServiceDefinition struct {
	ID          string
	Type        string
	DisplayName string
	Description string
	KeyName     string
	SortOrder   int
}

var subServiceRegistry = []SubServiceDefinition{
	{
		ID:          "photnt",
		Type:        SubServiceTypeKey,
		DisplayName: "Photnt 图像",
		Description: "photnt 图像应用",
		KeyName:     "photnt",
		SortOrder:   10,
	},
	{
		ID:          CheckInSubServiceID,
		Type:        SubServiceTypeActivity,
		DisplayName: "签到活动",
		Description: "管理周签到、固定奖励和消费激励",
		SortOrder:   20,
	},
	{
		ID:          ClaudePoolSubServiceID,
		Type:        SubServiceTypePool,
		DisplayName: "Claude 号池",
		Description: "监控号池的可调度账号与窗口用量，可指定可见用户",
		KeyName:     ClaudePoolSubServiceID,
		SortOrder:   30,
	},
}

var (
	ErrSubServiceNotFound     = infraerrors.NotFound("SUB_SERVICE_NOT_FOUND", "sub service not found")
	ErrSubServiceNotKey       = infraerrors.BadRequest("SUB_SERVICE_NOT_KEY", "this operation is only available for API key services")
	ErrSubServiceDisabled     = infraerrors.Forbidden("SUB_SERVICE_DISABLED", "sub service is disabled")
	ErrSubServiceNoGroup      = infraerrors.BadRequest("SUB_SERVICE_GROUP_REQUIRED", "sub service group is not configured")
	ErrSubServiceGroupInvalid = infraerrors.BadRequest("SUB_SERVICE_GROUP_INVALID", "sub service group is not available")
)

// subServiceConfig 是管理端可写的子服务配置（settings.sub_services 中的一条）。
//
// Claude 号池（pool 类型）在这一条上额外保存上游地址、账号密码、缓存/轮询参数
// 与可见用户白名单；密码只留在服务端，读取时用 HasPassword 掩码。
type subServiceConfig struct {
	ID      string `json:"id"`
	GroupID *int64 `json:"group_id"`
	Enabled *bool  `json:"enabled"`

	ClaudePoolUpstream        string  `json:"claude_pool_upstream,omitempty"`
	ClaudePoolEmail           string  `json:"claude_pool_email,omitempty"`
	ClaudePoolPassword        string  `json:"claude_pool_password,omitempty"`
	ClaudePoolCacheTTLSeconds int     `json:"claude_pool_cache_ttl_seconds,omitempty"`
	ClaudePoolPollSeconds     int     `json:"claude_pool_poll_seconds,omitempty"`
	ClaudePoolAllowedUserIDs  []int64 `json:"claude_pool_allowed_user_ids,omitempty"`
	ClaudePoolAccessToken     string  `json:"claude_pool_access_token,omitempty"`
	ClaudePoolRefreshToken    string  `json:"claude_pool_refresh_token,omitempty"`
}

// ClaudePoolConfig 是 Claude 号池子服务对外的配置视图（不含明文密码）。
type ClaudePoolConfig struct {
	Enabled         bool    `json:"enabled"`
	Upstream        string  `json:"upstream"`
	Email           string  `json:"email"`
	HasPassword     bool    `json:"has_password"`
	HasAccessToken  bool    `json:"has_access_token"`
	HasRefreshToken bool    `json:"has_refresh_token"`
	CacheTTLSeconds int     `json:"cache_ttl_seconds"`
	PollSeconds     int     `json:"poll_seconds"`
	AllowedUserIDs  []int64 `json:"allowed_user_ids"`
}

// ClaudePoolConfigUpdate 是管理端提交的配置；指针字段为 nil 表示保持原值，
// Password 为空字符串同样表示不修改。
type ClaudePoolConfigUpdate struct {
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

const (
	claudePoolDefaultCacheTTLSeconds = 30
	claudePoolDefaultPollSeconds     = 60
	claudePoolMinCacheTTLSeconds     = 5
	claudePoolMaxCacheTTLSeconds     = 3600
	claudePoolMinPollSeconds         = 15
	claudePoolMaxPollSeconds         = 3600
	claudePoolMaxAllowedUsers        = 500
)

// SubServiceRegistry 返回预置子服务定义（副本）。
func SubServiceRegistry() []SubServiceDefinition {
	out := make([]SubServiceDefinition, len(subServiceRegistry))
	copy(out, subServiceRegistry)
	return out
}

func findSubServiceDefinition(id string) (SubServiceDefinition, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, definition := range subServiceRegistry {
		if definition.ID == id {
			return definition, true
		}
	}
	return SubServiceDefinition{}, false
}

// ListSubServices 返回全部预置子服务及其当前配置。
func (s *SettingService) ListSubServices(ctx context.Context) ([]SubService, error) {
	if s == nil || s.settingRepo == nil {
		return nil, ErrServiceUnavailable
	}
	configs, err := s.loadSubServiceConfigs(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]SubService, 0, len(subServiceRegistry))
	for _, definition := range subServiceRegistry {
		out = append(out, resolveSubService(definition, configs[definition.ID]))
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetSubService 按 ID 读取单个预置子服务的当前配置。
func (s *SettingService) GetSubService(ctx context.Context, id string) (*SubService, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	definition, ok := findSubServiceDefinition(id)
	if !ok {
		return nil, ErrSubServiceNotFound
	}
	if s == nil || s.settingRepo == nil {
		return nil, ErrServiceUnavailable
	}

	configs, err := s.loadSubServiceConfigs(ctx)
	if err != nil {
		return nil, err
	}

	item := resolveSubService(definition, configs[definition.ID])
	return &item, nil
}

func resolveSubService(definition SubServiceDefinition, cfg subServiceConfig) SubService {
	item := SubService{
		ID:          definition.ID,
		Type:        definition.Type,
		DisplayName: definition.DisplayName,
		Description: definition.Description,
		KeyName:     definition.KeyName,
		SortOrder:   definition.SortOrder,
	}
	if item.IsKeyService() {
		item.GroupID = cfg.GroupID
		item.Enabled = cfg.Enabled == nil || *cfg.Enabled
	}
	if item.Type == SubServiceTypePool {
		item.Enabled = cfg.Enabled == nil || *cfg.Enabled
	}
	return item
}

// UpdateSubServiceConfig 更新预置子服务的分组与启停状态。
func (s *SettingService) UpdateSubServiceConfig(ctx context.Context, id string, groupID *int64, enabled *bool) (*SubService, error) {
	if s == nil || s.settingRepo == nil {
		return nil, ErrServiceUnavailable
	}
	id = strings.ToLower(strings.TrimSpace(id))
	definition, ok := findSubServiceDefinition(id)
	if !ok {
		return nil, ErrSubServiceNotFound
	}
	if definition.Type != SubServiceTypeKey {
		return nil, ErrSubServiceNotKey
	}

	configs, err := s.loadSubServiceConfigs(ctx)
	if err != nil {
		return nil, err
	}

	cfg := configs[id]
	cfg.ID = id
	if groupID != nil {
		if *groupID <= 0 {
			cfg.GroupID = nil
		} else {
			gid := *groupID
			cfg.GroupID = &gid
		}
	}
	if enabled != nil {
		value := *enabled
		cfg.Enabled = &value
	}
	configs[id] = cfg

	if err := s.saveSubServiceConfigs(ctx, configs); err != nil {
		return nil, err
	}
	return s.GetSubService(ctx, id)
}

func (s *SettingService) loadSubServiceConfigs(ctx context.Context) (map[string]subServiceConfig, error) {
	raw, err := s.settingRepo.GetValue(ctx, SettingKeySubServices)
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return map[string]subServiceConfig{}, nil
		}
		return nil, err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return map[string]subServiceConfig{}, nil
	}

	var items []subServiceConfig
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, infraerrors.InternalServer("SUB_SERVICE_CONFIG_INVALID", "sub service config is invalid").WithCause(err)
	}

	out := make(map[string]subServiceConfig, len(items))
	for _, item := range items {
		item.ID = strings.ToLower(strings.TrimSpace(item.ID))
		if item.ID == "" {
			continue
		}
		out[item.ID] = item
	}
	return out, nil
}

func (s *SettingService) saveSubServiceConfigs(ctx context.Context, configs map[string]subServiceConfig) error {
	items := make([]subServiceConfig, 0, len(configs))
	for _, cfg := range configs {
		items = append(items, cfg)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ID < items[j].ID })

	encoded, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return s.settingRepo.Set(ctx, SettingKeySubServices, string(encoded))
}

// parseSubServiceConfigs 供测试与诊断使用。
func parseSubServiceConfigs(raw string) (map[string]subServiceConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return map[string]subServiceConfig{}, nil
	}
	var items []subServiceConfig
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, err
	}
	out := make(map[string]subServiceConfig, len(items))
	for _, item := range items {
		item.ID = strings.ToLower(strings.TrimSpace(item.ID))
		if item.ID == "" {
			continue
		}
		out[item.ID] = item
	}
	return out, nil
}
