package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

type fakeBalanceHTTPUpstream struct{}

func (fakeBalanceHTTPUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return http.DefaultClient.Do(req)
}

func (fakeBalanceHTTPUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return fakeBalanceHTTPUpstream{}.Do(req, proxyURL, accountID, concurrency)
}

func newBalanceTestService() *UpstreamBalanceService {
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	return NewUpstreamBalanceService(nil, fakeBalanceHTTPUpstream{}, cfg)
}

func TestUpstreamBalanceRootURL(t *testing.T) {
	t.Parallel()

	require.Equal(t, "https://a.example.com", upstreamBalanceRootURL("https://a.example.com/"))
	require.Equal(t, "https://a.example.com", upstreamBalanceRootURL("https://a.example.com/v1"))
	require.Equal(t, "https://a.example.com", upstreamBalanceRootURL(" https://a.example.com/v1/ "))
	require.Equal(t, "https://a.example.com/api", upstreamBalanceRootURL("https://a.example.com/api"))
}

func TestQuerySub2APIUsage(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/usage", r.URL.Path)
		require.Equal(t, "Bearer sk-test", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"balance":12.5,"unit":"USD","planName":"vip","quota":{"limit":20,"used":7.5}}`))
	}))
	defer server.Close()

	account := &Account{
		ID:       1,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "sk-test",
			"base_url": server.URL,
		},
	}

	svc := newBalanceTestService()
	snapshot := svc.querySub2APIUsage(context.Background(), account)
	require.NotNil(t, snapshot)
	require.Equal(t, UpstreamBalanceStatusOK, snapshot.Status)
	require.NotNil(t, snapshot.Balance)
	require.InDelta(t, 12.5, *snapshot.Balance, 1e-9)
	require.Equal(t, "sub2api", snapshot.Source)
	require.Equal(t, "vip", snapshot.PlanName)
	require.Equal(t, "USD", snapshot.Unit)
}

func TestQueryNewAPIUserSelf(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/user/self", r.URL.Path)
		require.Equal(t, "Bearer access-token", r.Header.Get("Authorization"))
		require.Equal(t, "42", r.Header.Get("New-Api-User"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"quota":2500000,"used_quota":500000,"group":"default"}}`))
	}))
	defer server.Close()

	account := &Account{
		ID:       2,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":              "sk-test",
			"base_url":             server.URL + "/v1",
			"balance_access_token": "access-token",
			"balance_user_id":      "42",
		},
	}

	svc := newBalanceTestService()
	snapshot := svc.queryNewAPIUserSelf(context.Background(), account)
	require.NotNil(t, snapshot)
	require.Equal(t, UpstreamBalanceStatusOK, snapshot.Status)
	require.NotNil(t, snapshot.Balance)
	require.InDelta(t, 5.0, *snapshot.Balance, 1e-9)
	require.NotNil(t, snapshot.QuotaLimit)
	require.InDelta(t, 6.0, *snapshot.QuotaLimit, 1e-9)
	require.Equal(t, "newapi", snapshot.Source)
}
