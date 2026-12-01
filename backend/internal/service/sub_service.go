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

// SubService 是接入本平台的子服务（例如 photnt）。
//
// 子服务由代码中的注册表预先确定，管理端只负责“指定分组 / 启停”，
// 不支持运行期新增或删除。新增子服务 = 在 subServiceRegistry 增加一条定义。
type SubService struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Description string `json:"description,omitempty"`
	GroupID     *int64 `json:"group_id"` // 管理员指定的分组；为空表示尚未配置
	KeyName     string `json:"key_name"` // 自动开通的 Key 名称，同时作为归属标识
	Enabled     bool   `json:"enabled"`
	SortOrder   int    `json:"sort_order"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// SubServiceDefinition 是子服务的静态定义（编译期确定）。
type SubServiceDefinition struct {
	ID          string
	DisplayName string
	Description string
	KeyName     string
	SortOrder   int
}

// subServiceRegistry 预置的子服务清单。
//
// 新增子服务：在这里追加一条定义，然后在管理端为其指定分组即可。
var subServiceRegistry = []SubServiceDefinition{
	{
		ID:          "photnt",
		DisplayName: "Photnt 图像",
		Description: "photnt 图像应用",
		KeyName:     "photnt",
		SortOrder:   10,
	},
}

var (
	ErrSubServiceNotFound     = infraerrors.NotFound("SUB_SERVICE_NOT_FOUND", "sub service not found")
	ErrSubServiceDisabled     = infraerrors.Forbidden("SUB_SERVICE_DISABLED", "sub service is disabled")
	ErrSubServiceNoGroup      = infraerrors.BadRequest("SUB_SERVICE_GROUP_REQUIRED", "sub service group is not configured")
	ErrSubServiceGroupInvalid = infraerrors.BadRequest("SUB_SERVICE_GROUP_INVALID", "sub service group is not available")
)

// subServiceConfig 是管理端可写的子服务配置（settings.sub_services 中的一条）。
type subServiceConfig struct {
	ID      string `json:"id"`
	GroupID *int64 `json:"group_id"`
	Enabled *bool  `json:"enabled"`
}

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
		item := SubService{
			ID:          definition.ID,
			DisplayName: definition.DisplayName,
			Description: definition.Description,
			KeyName:     definition.KeyName,
			SortOrder:   definition.SortOrder,
			Enabled:     true,
		}
		if cfg, ok := configs[definition.ID]; ok {
			item.GroupID = cfg.GroupID
			if cfg.Enabled != nil {
				item.Enabled = *cfg.Enabled
			}
		}
		out = append(out, item)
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

	item := &SubService{
		ID:          definition.ID,
		DisplayName: definition.DisplayName,
		Description: definition.Description,
		KeyName:     definition.KeyName,
		SortOrder:   definition.SortOrder,
		Enabled:     true,
	}
	if cfg, ok := configs[definition.ID]; ok {
		item.GroupID = cfg.GroupID
		if cfg.Enabled != nil {
			item.Enabled = *cfg.Enabled
		}
	}
	return item, nil
}

// UpdateSubServiceConfig 更新预置子服务的分组与启停状态。
func (s *SettingService) UpdateSubServiceConfig(ctx context.Context, id string, groupID *int64, enabled *bool) (*SubService, error) {
	if s == nil || s.settingRepo == nil {
		return nil, ErrServiceUnavailable
	}
	id = strings.ToLower(strings.TrimSpace(id))
	if _, ok := findSubServiceDefinition(id); !ok {
		return nil, ErrSubServiceNotFound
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
