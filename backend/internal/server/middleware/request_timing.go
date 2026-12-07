package middleware

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// RequestTiming 在网关入口记录请求到达本系统的时间，供用量记录展示首字前的等待。
func RequestTiming() gin.HandlerFunc {
	return func(c *gin.Context) {
		now := time.Now()
		if c.Request != nil {
			ctx := service.WithRequestStartedAt(c.Request.Context(), now)
			c.Request = c.Request.WithContext(ctx)
		}
		c.Set("request_started_at", now)
		c.Next()
	}
}
