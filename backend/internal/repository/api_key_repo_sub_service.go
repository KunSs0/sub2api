package repository

import (
	"context"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// 以下方法实现 service.apiKeySubServiceRepo 所需的窄接口，
// 用于子服务（sub service）维度的 Key 查询与批量迁移。

func (r *apiKeyRepository) GetByUserIDAndName(ctx context.Context, userID int64, name string) (*service.APIKey, error) {
	m, err := r.activeQuery().
		Where(apikey.UserIDEQ(userID), apikey.NameEQ(name)).
		WithUser().
		WithGroup().
		Only(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrAPIKeyNotFound
		}
		return nil, err
	}
	return apiKeyEntityToService(m), nil
}

func (r *apiKeyRepository) ListByExactName(ctx context.Context, name string) ([]service.APIKey, error) {
	rows, err := r.activeQuery().
		Where(apikey.NameEQ(name)).
		WithUser().
		WithGroup().
		Order(dbent.Desc(apikey.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]service.APIKey, 0, len(rows))
	for _, row := range rows {
		out = append(out, *apiKeyEntityToService(row))
	}
	return out, nil
}

func (r *apiKeyRepository) UpdateGroupIDByExactName(ctx context.Context, name string, groupID int64) ([]string, error) {
	rows, err := r.activeQuery().
		Where(apikey.NameEQ(name)).
		Select(apikey.FieldID, apikey.FieldKey).
		All(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []string{}, nil
	}

	ids := make([]int64, 0, len(rows))
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		keys = append(keys, row.Key)
	}

	if _, err := r.client.APIKey.Update().
		Where(apikey.IDIn(ids...), apikey.DeletedAtIsNil()).
		SetGroupID(groupID).
		Save(ctx); err != nil {
		return nil, err
	}
	return keys, nil
}
