package service

import (
	"context"
	"time"
)

type requestStartedAtKey struct{}

// WithRequestStartedAt 在网关入口记录请求到达本系统的时间。
func WithRequestStartedAt(ctx context.Context, at time.Time) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if at.IsZero() {
		return ctx
	}
	return context.WithValue(ctx, requestStartedAtKey{}, at)
}

// RequestStartedAtFromContext 读取请求到达本系统的时间；未记录时返回 nil。
func RequestStartedAtFromContext(ctx context.Context) *time.Time {
	if ctx == nil {
		return nil
	}
	at, ok := ctx.Value(requestStartedAtKey{}).(time.Time)
	if !ok || at.IsZero() {
		return nil
	}
	value := at
	return &value
}

// firstNonNilTime 返回第一个非空时间，用于合并显式入参与上下文来源。
func firstNonNilTime(values ...*time.Time) *time.Time {
	for _, value := range values {
		if value != nil && !value.IsZero() {
			return value
		}
	}
	return nil
}
