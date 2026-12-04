package service

import (
	"context"
	"strings"
)

// ListMonitorAPIKeys 返回所有渠道监控配置中使用的 API Key（已解密、去重）。
//
// 渠道监控会以自身配置的 Key 调用网关（部分监控直接指向本实例），这些请求会写入
// 用量日志。管理端「用量」页据此把监控流量与正常使用区分开。
func (s *ChannelMonitorService) ListMonitorAPIKeys(ctx context.Context) ([]string, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}

	const pageSize = 200
	keys := make([]string, 0, 8)
	seen := make(map[string]struct{}, 8)

	for page := 1; page <= 50; page++ {
		items, total, err := s.List(ctx, ChannelMonitorListParams{Page: page, PageSize: pageSize})
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item == nil {
				continue
			}
			key := strings.TrimSpace(item.APIKey)
			if key == "" {
				continue
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
		if len(items) == 0 || int64(page*pageSize) >= total {
			break
		}
	}
	return keys, nil
}
