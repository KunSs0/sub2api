package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsUpstreamInflightBalance403(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		msg      string
		body     []byte
		expected bool
	}{
		{
			name:     "english upstream message",
			msg:      "Insufficient available balance for this request (including input/context, concurrent reservations and the protected minimum balance). Shorten the conversation, reduce output length or concurrency, or top up.",
			expected: true,
		},
		{
			name:     "chinese upstream message",
			msg:      "扣除保护余额及进行中请求的预留后，当前可用余额不足以覆盖本次请求，请缩短上下文、减少输出或并发，或充值。",
			expected: true,
		},
		{
			name:     "matched from response body",
			body:     []byte(`{"error":{"message":"Insufficient available balance for this request (protected minimum balance)"}}`),
			expected: true,
		},
		{
			name:     "unrelated 403 stays untouched",
			msg:      "Access forbidden: account may be suspended",
			expected: false,
		},
		{
			name:     "empty",
			expected: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.expected, isUpstreamInflightBalance403(tc.msg, tc.body))
		})
	}
}
