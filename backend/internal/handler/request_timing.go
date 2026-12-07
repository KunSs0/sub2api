package handler

import (
	"time"

	"github.com/gin-gonic/gin"
)

const requestStartedAtGinKey = "request_started_at"

// requestStartedAtFromGin 读取中间件记录的请求到达时间（网关入口）。
func requestStartedAtFromGin(c *gin.Context) *time.Time {
	if c == nil {
		return nil
	}
	value, ok := c.Get(requestStartedAtGinKey)
	if !ok {
		return nil
	}
	at, ok := value.(time.Time)
	if !ok || at.IsZero() {
		return nil
	}
	startedAt := at
	return &startedAt
}
