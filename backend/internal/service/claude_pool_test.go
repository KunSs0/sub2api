package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------- fakes

type claudePoolSettingRepo struct {
	mu     sync.Mutex
	values map[string]string
}

func newClaudePoolSettingRepo() *claudePoolSettingRepo {
	return &claudePoolSettingRepo{values: map[string]string{}}
}

func (r *claudePoolSettingRepo) Get(ctx context.Context, key string) (*Setting, error) {
	value, _ := r.GetValue(ctx, key)
	return &Setting{Key: key, Value: value}, nil
}

func (r *claudePoolSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.values[key], nil
}

func (r *claudePoolSettingRepo) Set(_ context.Context, key, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values[key] = value
	return nil
}

func (r *claudePoolSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func (r *claudePoolSettingRepo) SetMultiple(_ context.Context, values map[string]string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, value := range values {
		r.values[key] = value
	}
	return nil
}

func (r *claudePoolSettingRepo) GetAll(context.Context) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]string, len(r.values))
	for key, value := range r.values {
		out[key] = value
	}
	return out, nil
}

func (r *claudePoolSettingRepo) Delete(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.values, key)
	return nil
}

type claudePoolClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *claudePoolClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *claudePoolClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type claudePoolUpstream struct {
	logins    atomic.Int32
	refreshes atomic.Int32
	poolHits  atomic.Int32

	turnstile    atomic.Bool
	down         atomic.Bool
	failFirstHit atomic.Bool
}

const claudePoolTestToken = "pool-test-token"

var claudePoolSample = map[string]any{
	"stale":      false,
	"fetched_at": "2026-12-09T14:00:00+08:00",
	"items": []any{
		map[string]any{
			"name":        "claude-a",
			"status":      "active",
			"observed_at": "2026-12-09T13:59:00+08:00",
			"usage_windows": []any{
				map[string]any{"kind": "five_hour", "utilization": 12.5, "resets_at": "2026-12-09T18:00:00+08:00"},
				map[string]any{"kind": "seven_day", "utilization": 63.0, "resets_at": "2026-12-15T00:00:00+08:00"},
			},
		},
	},
}

func (u *claudePoolUpstream) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		u.logins.Add(1)
		if u.turnstile.Load() {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":400,"message":"turnstile verification failed","reason":"TURNSTILE_VERIFICATION_FAILED"}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"access_token":"` + claudePoolTestToken + `","refresh_token":"rt-test","expires_in":86400}}`))
	})
	mux.HandleFunc("/api/v1/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		u.refreshes.Add(1)
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"access_token":"` + claudePoolTestToken + `","refresh_token":"rt-test","expires_in":86400}}`))
	})
	mux.HandleFunc("/pool-status/api", func(w http.ResponseWriter, r *http.Request) {
		u.poolHits.Add(1)
		if u.down.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"INTERNAL","message":"boom"}`))
			return
		}
		if u.failFirstHit.CompareAndSwap(true, false) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"请先登录"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+claudePoolTestToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"请先登录"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(claudePoolSample)
	})
	return mux
}

func newClaudePoolFixture(t *testing.T) (*SettingService, *ClaudePoolService, *claudePoolUpstream, *claudePoolClock) {
	t.Helper()
	repo := newClaudePoolSettingRepo()
	settings := NewSettingService(repo, nil)

	upstream := &claudePoolUpstream{}
	server := httptest.NewServer(upstream.handler())
	t.Cleanup(server.Close)

	clock := &claudePoolClock{t: time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)}

	_, err := settings.UpdateClaudePoolConfig(context.Background(), ClaudePoolConfigUpdate{
		Upstream:        ptrString(server.URL + "/"),
		Email:           ptrString("ops@example.com"),
		Password:        ptrString("secret"),
		CacheTTLSeconds: ptrInt(30),
		PollSeconds:     ptrInt(60),
		AllowedUserIDs:  []int64{7},
	})
	require.NoError(t, err)

	pool := NewClaudePoolService(settings)
	pool.now = clock.Now
	return settings, pool, upstream, clock
}

func ptrString(v string) *string { return &v }
func ptrInt(v int) *int          { return &v }

// ---------------------------------------------------------------- tests

func TestClaudePoolConfigRoundTripAndVisibility(t *testing.T) {
	settings, _, _, _ := newClaudePoolFixture(t)
	ctx := context.Background()

	cfg, err := settings.GetClaudePoolConfig(ctx)
	require.NoError(t, err)
	require.True(t, cfg.Enabled)
	require.Equal(t, "ops@example.com", cfg.Email)
	require.True(t, cfg.HasPassword)
	require.Equal(t, 30, cfg.CacheTTLSeconds)
	require.Equal(t, 60, cfg.PollSeconds)
	require.Equal(t, []int64{7}, cfg.AllowedUserIDs)

	viewport, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{
		AllowedUserIDs:  []int64{7, 7, 9},
		CacheTTLSeconds: ptrInt(2),
		PollSeconds:     ptrInt(5),
	})
	require.NoError(t, err)
	require.Equal(t, []int64{7, 9}, viewport.AllowedUserIDs)
	require.Equal(t, claudePoolMinCacheTTLSeconds, viewport.CacheTTLSeconds)
	require.Equal(t, claudePoolMinPollSeconds, viewport.PollSeconds)

	visible, err := settings.ClaudePoolVisibleTo(ctx, 9, false)
	require.NoError(t, err)
	require.True(t, visible)

	visible, err = settings.ClaudePoolVisibleTo(ctx, 8, false)
	require.NoError(t, err)
	require.False(t, visible)

	visible, err = settings.ClaudePoolVisibleTo(ctx, 8, true)
	require.NoError(t, err)
	require.True(t, visible)

	disabled := false
	_, err = settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{Enabled: &disabled})
	require.NoError(t, err)

	visible, err = settings.ClaudePoolVisibleTo(ctx, 7, true)
	require.NoError(t, err)
	require.False(t, visible, "关闭子服务后管理员也不可见")
}

func TestClaudePoolConfigRejectsBadUpstream(t *testing.T) {
	settings, _, _, _ := newClaudePoolFixture(t)
	_, err := settings.UpdateClaudePoolConfig(context.Background(), ClaudePoolConfigUpdate{
		Upstream: ptrString("ftp://example.com"),
	})
	require.ErrorIs(t, err, ErrClaudePoolUpstreamURL)
}

func TestClaudePoolSnapshotLogsInAndCaches(t *testing.T) {
	_, pool, upstream, clock := newClaudePoolFixture(t)
	ctx := context.Background()

	first, err := pool.Snapshot(ctx, false)
	require.NoError(t, err)
	require.Len(t, first.Items, 1)
	require.Equal(t, "claude-a", first.Items[0].Name)
	require.Len(t, first.Items[0].UsageWindows, 2)
	require.False(t, first.Stale)
	require.Equal(t, int32(1), upstream.logins.Load())
	require.Equal(t, int32(1), upstream.poolHits.Load())

	second, err := pool.Snapshot(ctx, false)
	require.NoError(t, err)
	require.Equal(t, int32(1), upstream.poolHits.Load(), "TTL 内应命中缓存")
	require.False(t, second.Stale)

	clock.Advance(31 * time.Second)
	_, err = pool.Snapshot(ctx, false)
	require.NoError(t, err)
	require.Equal(t, int32(2), upstream.poolHits.Load(), "TTL 过期后重新取数")
}

func TestClaudePoolSnapshotRetriesAfterUnauthorized(t *testing.T) {
	_, pool, upstream, _ := newClaudePoolFixture(t)
	upstream.failFirstHit.Store(true)

	snapshot, err := pool.Snapshot(context.Background(), false)
	require.NoError(t, err)
	require.Len(t, snapshot.Items, 1)
	require.Equal(t, int32(2), upstream.poolHits.Load())
	require.Equal(t, int32(1), upstream.logins.Load(), "401 后应先用 refresh_token 续期")
	require.Equal(t, int32(1), upstream.refreshes.Load())
}

func TestClaudePoolSnapshotTurnstile(t *testing.T) {
	_, pool, upstream, _ := newClaudePoolFixture(t)
	upstream.turnstile.Store(true)

	_, err := pool.Snapshot(context.Background(), false)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrClaudePoolTurnstile), "应返回人机验证错误，实际: %v", err)
}

func TestClaudePoolSnapshotServesStaleOnFailure(t *testing.T) {
	_, pool, upstream, clock := newClaudePoolFixture(t)
	ctx := context.Background()

	_, err := pool.Snapshot(ctx, false)
	require.NoError(t, err)

	upstream.down.Store(true)
	clock.Advance(31 * time.Second)

	snapshot, err := pool.Snapshot(ctx, false)
	require.NoError(t, err)
	require.True(t, snapshot.Stale)
	require.Len(t, snapshot.Items, 1)
}

func TestClaudePoolSnapshotRequiresConfig(t *testing.T) {
	settings := NewSettingService(newClaudePoolSettingRepo(), nil)
	pool := NewClaudePoolService(settings)

	_, err := pool.Snapshot(context.Background(), false)
	require.ErrorIs(t, err, ErrClaudePoolNotConfigured)

	_, err = settings.UpdateClaudePoolConfig(context.Background(), ClaudePoolConfigUpdate{
		Upstream: ptrString("https://pool.example.com"),
	})
	require.NoError(t, err)

	_, err = pool.Snapshot(context.Background(), false)
	require.ErrorIs(t, err, ErrClaudePoolNoCredentials)
}

func TestClaudePoolConfigMaskKeepsPassword(t *testing.T) {
	settings, _, _, _ := newClaudePoolFixture(t)
	ctx := context.Background()

	_, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{
		Email:    ptrString("next@example.com"),
		Password: ptrString("   "),
	})
	require.NoError(t, err)

	runtimeCfg, err := settings.ClaudePoolRuntimeConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, "next@example.com", runtimeCfg.Email)
	require.Equal(t, "secret", runtimeCfg.Password, "空白密码不应覆盖原值")
}

func TestClaudePoolItemsNormalizeNullList(t *testing.T) {
	settings, _, _, _ := newClaudePoolFixture(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/auth") {
			_, _ = w.Write([]byte(`{"code":0,"data":{"access_token":"t","expires_in":3600}}`))
			return
		}
		_, _ = w.Write([]byte(`{"stale":false,"items":null}`))
	}))
	t.Cleanup(server.Close)

	_, err := settings.UpdateClaudePoolConfig(context.Background(), ClaudePoolConfigUpdate{
		Upstream: ptrString(server.URL),
	})
	require.NoError(t, err)

	pool := NewClaudePoolService(settings)
	snapshot, err := pool.Snapshot(context.Background(), false)
	require.NoError(t, err)
	require.NotNil(t, snapshot.Items)
	require.Empty(t, snapshot.Items)
}

func TestClaudePoolUsesConfiguredAccessToken(t *testing.T) {
	settings, pool, upstream, _ := newClaudePoolFixture(t)
	ctx := context.Background()

	empty := ""
	_, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{
		Email:       &empty,
		Password:    &empty,
		AccessToken: ptrString(claudePoolTestToken),
	})
	require.NoError(t, err)

	snapshot, err := pool.Snapshot(ctx, false)
	require.NoError(t, err)
	require.Len(t, snapshot.Items, 1)
	require.Equal(t, int32(0), upstream.logins.Load(), "有预置访问令牌时不应再走登录")
}

func TestClaudePoolUsesConfiguredRefreshToken(t *testing.T) {
	settings, pool, upstream, _ := newClaudePoolFixture(t)
	ctx := context.Background()

	empty := ""
	_, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{
		Email:        &empty,
		Password:     &empty,
		RefreshToken: ptrString("rt-test"),
	})
	require.NoError(t, err)

	snapshot, err := pool.Snapshot(ctx, false)
	require.NoError(t, err)
	require.Len(t, snapshot.Items, 1)
	require.Equal(t, int32(1), upstream.refreshes.Load())
	require.Equal(t, int32(0), upstream.logins.Load())
}

func TestClaudePoolRejectsStaleAccessTokenOnce(t *testing.T) {
	settings, pool, upstream, _ := newClaudePoolFixture(t)
	ctx := context.Background()

	empty := ""
	_, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{
		Email:       &empty,
		Password:    &empty,
		AccessToken: ptrString("expired-token"),
	})
	require.NoError(t, err)

	_, err = pool.Snapshot(ctx, false)
	require.ErrorIs(t, err, ErrClaudePoolNoCredentials, "过期预置令牌不应被反复重试")
	require.Equal(t, int32(1), upstream.poolHits.Load(), "预置令牌失效后不应反复请求上游")
}

func TestClaudePoolClearTokens(t *testing.T) {
	settings, _, _, _ := newClaudePoolFixture(t)
	ctx := context.Background()

	_, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{
		RefreshToken: ptrString("rt-test"),
	})
	require.NoError(t, err)

	clear := true
	cfg, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{ClearTokens: &clear})
	require.NoError(t, err)
	require.False(t, cfg.HasRefreshToken)

	runtimeCfg, err := settings.ClaudePoolRuntimeConfig(ctx)
	require.NoError(t, err)
	require.Empty(t, runtimeCfg.RefreshToken)
}

func TestClaudePoolVisibilityRequiresAllowlist(t *testing.T) {
	settings, _, _, _ := newClaudePoolFixture(t)
	ctx := context.Background()

	clear := []int64{}
	_, err := settings.UpdateClaudePoolConfig(ctx, ClaudePoolConfigUpdate{AllowedUserIDs: clear})
	require.NoError(t, err)

	visible, err := settings.ClaudePoolVisibleTo(ctx, 7, true)
	require.NoError(t, err)
	require.False(t, visible, "白名单为空时管理员也不显示入口")

	visible, err = settings.ClaudePoolVisibleTo(ctx, 7, false)
	require.NoError(t, err)
	require.False(t, visible)
}
