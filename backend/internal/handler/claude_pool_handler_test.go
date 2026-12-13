package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type claudePoolHandlerSettingRepo struct {
	values map[string]string
}

func (r *claudePoolHandlerSettingRepo) Get(_ context.Context, key string) (*service.Setting, error) {
	return &service.Setting{Key: key, Value: r.values[key]}, nil
}

func (r *claudePoolHandlerSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	return r.values[key], nil
}

func (r *claudePoolHandlerSettingRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}

func (r *claudePoolHandlerSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func (r *claudePoolHandlerSettingRepo) SetMultiple(_ context.Context, values map[string]string) error {
	for key, value := range values {
		r.values[key] = value
	}
	return nil
}

func (r *claudePoolHandlerSettingRepo) GetAll(context.Context) (map[string]string, error) {
	out := make(map[string]string, len(r.values))
	for key, value := range r.values {
		out[key] = value
	}
	return out, nil
}

func (r *claudePoolHandlerSettingRepo) Delete(_ context.Context, key string) error {
	delete(r.values, key)
	return nil
}

func newClaudePoolHandlerTestRig(t *testing.T) (*gin.Engine, *service.SettingService) {
	t.Helper()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/pool-status/api" {
			_, _ = w.Write([]byte(`{"code":0,"data":{"access_token":"tok","expires_in":3600}}`))
			return
		}
		_, _ = w.Write([]byte(`{"stale":false,"fetched_at":"2026-12-09T14:00:00+08:00","items":[` +
			`{"name":"claude-a","status":"active","observed_at":"2026-12-09T13:59:00+08:00",` +
			`"usage_windows":[{"kind":"five_hour","utilization":12.5,"resets_at":"2026-12-09T18:00:00+08:00"}]}]}`))
	}))
	t.Cleanup(upstream.Close)

	repo := &claudePoolHandlerSettingRepo{values: map[string]string{}}
	settings := service.NewSettingService(repo, nil)
	upstreamURL := upstream.URL
	email := "ops@example.com"
	password := "secret"
	_, err := settings.UpdateClaudePoolConfig(context.Background(), service.ClaudePoolConfigUpdate{
		Upstream:       &upstreamURL,
		Email:          &email,
		Password:       &password,
		AllowedUserIDs: []int64{7},
	})
	require.NoError(t, err)

	pool := service.NewClaudePoolService(settings)
	h := NewClaudePoolHandler(settings, pool)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	withSubject := func(userID int64, role string) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID})
			c.Set(string(middleware.ContextKeyUserRole), role)
			c.Next()
		}
	}
	router.GET("/claude-pool", withSubject(7, "user"), h.Snapshot)
	router.GET("/claude-pool/access", withSubject(7, "user"), h.Access)
	router.GET("/forbidden-pool", withSubject(9, "user"), h.Snapshot)
	router.GET("/forbidden-access", withSubject(9, "user"), h.Access)
	router.GET("/admin-pool", withSubject(9, "admin"), h.Snapshot)
	return router, settings
}

func TestClaudePoolHandlerAllowlistedUser(t *testing.T) {
	router, _ := newClaudePoolHandlerTestRig(t)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/claude-pool", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "claude-a")

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/claude-pool/access", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"visible":true`)
}

func TestClaudePoolHandlerRejectsOtherUsers(t *testing.T) {
	router, _ := newClaudePoolHandlerTestRig(t)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/forbidden-pool", nil))
	require.Equal(t, http.StatusForbidden, w.Code)
	require.Contains(t, w.Body.String(), "CLAUDE_POOL_FORBIDDEN")

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/forbidden-access", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"visible":false`)
}

func TestClaudePoolHandlerAdminAlwaysVisible(t *testing.T) {
	router, _ := newClaudePoolHandlerTestRig(t)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin-pool", nil))
	require.Equal(t, http.StatusOK, w.Code)
}
