package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCheckInRoutesRespectUserAndAdminAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := gin.New()
	h := &handler.Handlers{
		Admin:           &handler.AdminHandlers{SubService: adminhandler.NewSubServiceHandler(nil, nil, nil, nil, service.NewActivityBalanceGrantService(db))},
		CheckInActivity: handler.NewCheckInActivityHandler(service.NewCheckInActivityService(db), &config.Config{RunMode: config.RunModeSimple}),
	}
	userAuth := middleware.JWTAuthMiddleware(func(c *gin.Context) {
		if c.GetHeader("Authorization") != "Bearer user-test" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Next()
	})
	adminAuth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		switch c.GetHeader("Authorization") {
		case "":
			c.AbortWithStatus(http.StatusUnauthorized)
		case "Bearer admin-test":
			c.Next()
		default:
			c.AbortWithStatus(http.StatusForbidden)
		}
	})
	pass := func(c *gin.Context) { c.Next() }
	v1 := r.Group("/api/v1")
	RegisterUserRoutes(v1, h, userAuth, pass, nil, nil)
	RegisterAdminRoutes(v1, h, adminAuth, pass, pass, nil, nil)
	serve := func(method, path, token, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, request)
		return recorder
	}
	for _, endpoint := range []struct{ method, path string }{
		{http.MethodGet, "/activities"},
		{http.MethodGet, "/activities/check-in"},
		{http.MethodPost, "/activities/check-in/sign"},
		{http.MethodGet, "/activities/check-in/rewards"},
	} {
		require.Equal(t, http.StatusUnauthorized, serve(endpoint.method, endpoint.path, "", "").Code, endpoint.path)
	}
	const adminPath = "/admin/sub-services/check-in"
	for _, endpoint := range []struct{ method, suffix string }{
		{http.MethodGet, "/config"},
		{http.MethodPut, "/config"},
		{http.MethodPost, "/simulate"},
		{http.MethodGet, "/rewards"},
	} {
		path := adminPath + endpoint.suffix
		require.Equal(t, http.StatusUnauthorized, serve(endpoint.method, path, "", "").Code, path)
		require.Equal(t, http.StatusForbidden, serve(endpoint.method, path, "user-test", "").Code, path)
	}

	t.Run("reward user email is admin-only", func(t *testing.T) {
		const usersJoin = " LEFT JOIN users u ON u.id = r.user_id"
		const rewardsFrom = " FROM check_in_activity_rewards r"
		const usageJoin = " LEFT JOIN check_in_activity_usage_daily d ON d.user_id = r.user_id AND d.business_date = COALESCE(r.spend_date, r.business_date)"
		const order = " ORDER BY r.business_date DESC, r.user_id DESC, r.kind LIMIT $2 OFFSET $3"
		rewardRow := func(userID int64, email string) *sqlmock.Rows {
			return sqlmock.NewRows([]string{"user_id", "date", "kind", "status", "amount_cents", "spend_date", "ordinary_spent", "paid_at", "expires_at", "config_version", "user_email"}).
				AddRow(userID, "2026-12-05", "fixed", "paid", 69, "", "0", nil, nil, 1, email)
		}

		const emailFilter = " WHERE LOWER(u.email) = LOWER($1)"
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)"+rewardsFrom+usersJoin+emailFilter) + "$").
			WithArgs("Member@example.test").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("r.config_version, COALESCE(u.email, '')"+rewardsFrom+usageJoin+usersJoin+emailFilter+order)+"$").
			WithArgs("Member@example.test", 20, int64(0)).WillReturnRows(rewardRow(2, "member@example.test"))
		mock.ExpectCommit()
		admin := serve(http.MethodGet, adminPath+"/rewards?user_email=%20Member%40example.test%20", "admin-test", "")
		require.Equal(t, http.StatusOK, admin.Code, admin.Body.String())
		require.Contains(t, admin.Body.String(), `"user_email":"member@example.test"`)

		const userFilter = " WHERE r.user_id = $1"
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)"+rewardsFrom+userFilter) + "$").
			WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(regexp.QuoteMeta("r.config_version, ''"+rewardsFrom+usageJoin+userFilter+order)+"$").
			WithArgs(int64(1), 20, int64(0)).WillReturnRows(rewardRow(1, ""))
		mock.ExpectCommit()
		user := serve(http.MethodGet, "/activities/check-in/rewards?user_id=2&user_email=member%40example.test", "user-test", "")
		require.Equal(t, http.StatusOK, user.Code, user.Body.String())
		require.Contains(t, user.Body.String(), `"user_id":1`)
		require.NotContains(t, user.Body.String(), `"user_email"`)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	const grantPath = "/admin/sub-services/balance-grants"
	require.Equal(t, http.StatusUnauthorized, serve(http.MethodGet, grantPath, "", "").Code)
	require.Equal(t, http.StatusForbidden, serve(http.MethodGet, grantPath, "user-test", "").Code)
	require.Equal(t, http.StatusBadRequest, serve(http.MethodGet, grantPath+"?user_id=-1", "admin-test", "").Code)
	require.Equal(t, http.StatusBadRequest, serve(http.MethodGet, grantPath+"?cause=invalid-cause", "admin-test", "").Code)

	const filters = " FROM activity_balance_grants WHERE user_id = $1 AND cause = $2 AND source_no = $3"
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)"+filters)).WithArgs(int64(1), "recharge_bonus", "201").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, user_id, cause, source_no, amount, balance_type, granted_at, expires_at"+filters+" ORDER BY granted_at DESC, id DESC LIMIT $4 OFFSET $5")).
		WithArgs(int64(1), "recharge_bonus", "201", 20, int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "cause", "source_no", "amount", "balance_type", "granted_at", "expires_at"}).
			AddRow(10, 1, "recharge_bonus", "201", "2.00000000", "ordinary", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), nil))
	mock.ExpectCommit()
	grants := serve(http.MethodGet, grantPath+"?user_id=1&cause=recharge_bonus&source_no=201", "admin-test", "")
	require.Equal(t, http.StatusOK, grants.Code, grants.Body.String())
	var grantResponse struct {
		Data service.ActivityBalanceGrantPage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(grants.Body.Bytes(), &grantResponse))
	require.Len(t, grantResponse.Data.Items, 1)
	require.Equal(t, "201", grantResponse.Data.Items[0].SourceNo)
	require.Equal(t, "2", grantResponse.Data.Items[0].Amount)
	require.NoError(t, mock.ExpectationsWereMet())

	list := serve(http.MethodGet, "/activities", "user-test", "")
	require.Equal(t, http.StatusOK, list.Code)
	require.Contains(t, list.Body.String(), `"available":false`)
	require.Equal(t, http.StatusForbidden, serve(http.MethodPost, "/activities/check-in/sign", "user-test", "").Code)

	// A draft simulation uses no database. Signing on Sunday pays the
	// rebate for Saturday's spending immediately.
	seed := int64(89)
	input := service.CheckInSimulationInput{
		Config: service.CheckInConfig{
			Audience: "all", FixedEnabled: true, WeeklyRewardCents: 500, MinRewardCents: 65, MaxRewardCents: 78,
			IncentiveEnabled: true, ThresholdCents: 10_000, RebateBPS: 500, CreditValidDays: 7,
		},
		WeekStart: "2026-12-07", Days: make([]service.CheckInSimulationDayInput, 7), Seed: &seed,
	}
	input.Days[0] = service.CheckInSimulationDayInput{Signed: true, SpendCents: 10_000}
	input.Days[6] = service.CheckInSimulationDayInput{Signed: true, SpendCents: 12_000}
	body, err := json.Marshal(input)
	require.NoError(t, err)
	preview := serve(http.MethodPost, adminPath+"/simulate", "admin-test", string(body))
	require.Equal(t, http.StatusOK, preview.Code, preview.Body.String())
	var output struct {
		Data service.CheckInSimulation `json:"data"`
	}
	require.NoError(t, json.Unmarshal(preview.Body.Bytes(), &output))
	require.Len(t, output.Data.Days, 7)
	require.Equal(t, 2, output.Data.Days[6].Ordinal)
	require.Zero(t, output.Data.Days[0].IncentiveCents)
	require.Equal(t, int64(600), output.Data.Days[6].IncentiveCents)
	require.Equal(t, "2026-12-06", output.Data.Days[0].SpendDate)
	require.Equal(t, "2026-12-12", output.Data.Days[6].SpendDate)
	require.Equal(t, "2026-12-13", output.Data.Days[6].PayoutDate)
}
