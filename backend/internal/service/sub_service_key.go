package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// apiKeySubServiceRepo 子服务 Key 管理所需的仓储能力。
//
// 使用窄接口 + 类型断言，避免扩大 APIKeyRepository 影响既有实现与测试桩。
type apiKeySubServiceRepo interface {
	// GetByUserIDAndName 按用户 + Key 名称精确查询未删除的 Key。
	GetByUserIDAndName(ctx context.Context, userID int64, name string) (*APIKey, error)
	// ListByExactName 跨用户按 Key 名称精确查询，需预加载 User 供运营列表展示。
	ListByExactName(ctx context.Context, name string) ([]APIKey, error)
	// UpdateGroupIDByExactName 批量迁移同名字 Key 的分组，返回受影响 Key 的明文用于失效鉴权缓存。
	UpdateGroupIDByExactName(ctx context.Context, name string, groupID int64) ([]string, error)
}

func (s *APIKeyService) subServiceRepo() (apiKeySubServiceRepo, error) {
	repo, ok := s.apiKeyRepo.(apiKeySubServiceRepo)
	if !ok {
		return nil, infraerrors.InternalServer("SUB_SERVICE_REPO_UNAVAILABLE", "sub service repository is not available")
	}
	return repo, nil
}

// EnsureSubServiceKey 幂等开通子服务 Key：
//   - 已存在同名 Key：直接返回；若该 Key 未绑定分组，则补绑到服务指定分组
//   - 不存在：按服务指定分组创建
//
// 分组由管理员在子服务配置中指定，因此这里不校验用户的 canUserBindGroup 限制。
func (s *APIKeyService) EnsureSubServiceKey(ctx context.Context, userID int64, svc *SubService) (*APIKey, bool, error) {
	if s == nil || s.apiKeyRepo == nil || s.groupRepo == nil {
		return nil, false, ErrServiceUnavailable
	}
	if svc == nil {
		return nil, false, ErrSubServiceNotFound
	}
	if !svc.IsKeyService() {
		return nil, false, ErrSubServiceNotKey
	}
	if !svc.Enabled {
		return nil, false, ErrSubServiceDisabled
	}
	if svc.GroupID == nil || *svc.GroupID <= 0 {
		return nil, false, ErrSubServiceNoGroup
	}

	group, err := s.groupRepo.GetByID(ctx, *svc.GroupID)
	if err != nil || group == nil {
		return nil, false, ErrSubServiceGroupInvalid
	}
	if group.Status != StatusActive {
		return nil, false, ErrSubServiceGroupInvalid
	}

	repo, err := s.subServiceRepo()
	if err != nil {
		return nil, false, err
	}

	name := html.EscapeString(strings.TrimSpace(svc.KeyName))
	if name == "" {
		name = svc.ID
	}

	existing, err := repo.GetByUserIDAndName(ctx, userID, name)
	if err != nil && !errors.Is(err, ErrAPIKeyNotFound) {
		return nil, false, fmt.Errorf("get sub service key: %w", err)
	}
	if existing != nil {
		if existing.GroupID == nil {
			gid := *svc.GroupID
			existing.GroupID = &gid
			existing.Group = group
			if err := s.apiKeyRepo.Update(ctx, existing, APIKeyUpdateFields{GroupID: true}); err != nil {
				return nil, false, fmt.Errorf("bind sub service key group: %w", err)
			}
			s.InvalidateAuthCacheByKey(ctx, existing.Key)
		}
		return existing, false, nil
	}

	key, err := s.GenerateKey()
	if err != nil {
		return nil, false, fmt.Errorf("generate key: %w", err)
	}

	gid := *svc.GroupID
	apiKey := &APIKey{
		UserID:  userID,
		Key:     key,
		Name:    name,
		GroupID: &gid,
		Status:  StatusActive,
	}
	if err := s.apiKeyRepo.Create(ctx, apiKey); err != nil {
		// 并发场景下另一请求可能已创建，回读后返回既有 Key。
		if again, readErr := repo.GetByUserIDAndName(ctx, userID, name); readErr == nil && again != nil {
			return again, false, nil
		}
		return nil, false, fmt.Errorf("create sub service key: %w", err)
	}

	s.InvalidateAuthCacheByKey(ctx, apiKey.Key)
	s.compileAPIKeyIPRules(apiKey)
	return apiKey, true, nil
}

// ListSubServiceKeys 返回归属于某个子服务的全部 Key（跨用户）。
func (s *APIKeyService) ListSubServiceKeys(ctx context.Context, svc *SubService) ([]APIKey, error) {
	if s == nil || s.apiKeyRepo == nil || svc == nil {
		return nil, ErrServiceUnavailable
	}
	if !svc.IsKeyService() {
		return nil, ErrSubServiceNotKey
	}
	repo, err := s.subServiceRepo()
	if err != nil {
		return nil, err
	}
	name := html.EscapeString(strings.TrimSpace(svc.KeyName))
	if name == "" {
		name = svc.ID
	}
	return repo.ListByExactName(ctx, name)
}

// MigrateSubServiceKeys 把某个子服务的全部 Key 迁移到目标分组。
// 返回受影响的 Key 数量。
func (s *APIKeyService) MigrateSubServiceKeys(ctx context.Context, svc *SubService, groupID int64) (int64, error) {
	if s == nil || s.apiKeyRepo == nil || s.groupRepo == nil || svc == nil {
		return 0, ErrServiceUnavailable
	}
	if !svc.IsKeyService() {
		return 0, ErrSubServiceNotKey
	}
	if groupID <= 0 {
		return 0, infraerrors.BadRequest("INVALID_GROUP_ID", "group_id must be positive")
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil || group == nil {
		return 0, ErrSubServiceGroupInvalid
	}
	if group.Status != StatusActive {
		return 0, ErrSubServiceGroupInvalid
	}

	repo, err := s.subServiceRepo()
	if err != nil {
		return 0, err
	}
	name := html.EscapeString(strings.TrimSpace(svc.KeyName))
	if name == "" {
		name = svc.ID
	}
	keys, err := repo.UpdateGroupIDByExactName(ctx, name, groupID)
	if err != nil {
		return 0, err
	}
	for _, key := range keys {
		s.InvalidateAuthCacheByKey(ctx, key)
	}
	return int64(len(keys)), nil
}
