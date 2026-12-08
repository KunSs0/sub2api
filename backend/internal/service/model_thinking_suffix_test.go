package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func newThinkingSuffixTestAccount(mapping map[string]any, rules map[string]any) *Account {
	credentials := map[string]any{}
	if mapping != nil {
		credentials["model_mapping"] = mapping
	}
	if rules != nil {
		credentials["thinking_suffix"] = rules
	}
	return &Account{Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: credentials}
}

func TestNormalizeThinkingLevel(t *testing.T) {
	tests := map[string]string{
		"":         "",
		"none":     "low",
		"minimal":  "low",
		"low":      "low",
		" LOW ":    "low",
		"medium":   "medium",
		"high":     "high",
		"xhigh":    "high",
		"max":      "high",
		"turbo":    "",
		"disabled": "",
	}
	for raw, want := range tests {
		t.Run(raw, func(t *testing.T) {
			require.Equal(t, want, normalizeThinkingLevel(raw))
		})
	}
}

func TestApplyThinkingSuffixToModel(t *testing.T) {
	mapping := map[string]any{"gemini-4-argon": "[官逆]gemini-4-argon"}

	t.Run("appends explicit level", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{"gemini-4-argon": map[string]any{"enabled": true}})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "medium")
		require.Equal(t, "[官逆]gemini-4-argon-medium", got)
	})

	t.Run("falls back to configured default level", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{
			"gemini-4-argon": map[string]any{"enabled": true, "default_level": "low"},
		})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "")
		require.Equal(t, "[官逆]gemini-4-argon-low", got)
	})

	t.Run("defaults to high when unset", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{"gemini-4-argon": true})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "")
		require.Equal(t, "[官逆]gemini-4-argon-high", got)
	})

	t.Run("string shorthand sets default level", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{"gemini-4-argon": "medium"})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "")
		require.Equal(t, "[官逆]gemini-4-argon-medium", got)
	})

	t.Run("disabled rule leaves model untouched", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{
			"gemini-4-argon": map[string]any{"enabled": false, "default_level": "low"},
		})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "high")
		require.Equal(t, "[官逆]gemini-4-argon", got)
	})

	t.Run("unconfigured model untouched", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{"gemini-4-neon": true})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "high")
		require.Equal(t, "[官逆]gemini-4-argon", got)
	})

	t.Run("already suffixed upstream untouched", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{"gemini-4-argon": true})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon-high", "low")
		require.Equal(t, "[官逆]gemini-4-argon-high", got)
	})

	t.Run("rule keyed by upstream value also applies", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{"[官逆]gemini-4-argon": true})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "low")
		require.Equal(t, "[官逆]gemini-4-argon-low", got)
	})

	t.Run("key rule wins over value rule", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{
			"gemini-4-argon":      map[string]any{"enabled": true, "default_level": "medium"},
			"[官逆]gemini-4-argon": true,
		})
		got := applyThinkingSuffixToModel(account, "gemini-4-argon", "[官逆]gemini-4-argon", "")
		require.Equal(t, "[官逆]gemini-4-argon-medium", got)
	})

	t.Run("request by mapped value uses public-name rule", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(
			map[string]any{"gemini-4-argon": "[官逆]gemini-4-argon"},
			map[string]any{"gemini-4-argon": map[string]any{"enabled": true, "default_level": "high"}},
		)
		got := applyThinkingSuffixToModel(account, "[官逆]gemini-4-argon", "[官逆]gemini-4-argon", "")
		require.Equal(t, "[官逆]gemini-4-argon-high", got)
	})

	t.Run("models prefix matches rule key", func(t *testing.T) {
		account := newThinkingSuffixTestAccount(mapping, map[string]any{"gemini-4-argon": true})
		got := applyThinkingSuffixToModel(account, "models/gemini-4-argon", "[官逆]gemini-4-argon", "low")
		require.Equal(t, "[官逆]gemini-4-argon-low", got)
	})

	t.Run("nil account untouched", func(t *testing.T) {
		require.Equal(t, "m", applyThinkingSuffixToModel(nil, "m", "m", "high"))
	})
}

func TestThinkingLevelFromClaudeBody(t *testing.T) {
	tests := map[string]string{
		`{"output_config":{"effort":"high"}}`:                            "high",
		`{"output_config":{"effort":"xhigh"}}`:                           "high",
		`{"output_config":{"effort":"medium"}}`:                          "medium",
		`{"output_config":{"effort":"low"}}`:                             "low",
		`{"output_config":{"effort":"none"}}`:                            "low",
		`{"thinking":{"type":"disabled"},"output_config":{"effort":"high"}}`: "low",
		`{"thinking":{"type":"enabled","budget_tokens":1024}}`:           "low",
		`{"thinking":{"type":"enabled","budget_tokens":4096}}`:           "medium",
		`{"thinking":{"type":"enabled","budget_tokens":32000}}`:          "high",
		`{}`: "",
	}
	for body, want := range tests {
		t.Run(body, func(t *testing.T) {
			require.Equal(t, want, thinkingLevelFromClaudeBody([]byte(body)))
		})
	}
}

func TestThinkingLevelFromOpenAIBody(t *testing.T) {
	tests := map[string]string{
		`{"reasoning":{"effort":"high"}}`: "high",
		`{"reasoning":{"effort":"minimal"}}`: "low",
		`{"reasoning_effort":"medium"}`:   "medium",
		`{"reasoning":{"effort":"turbo"}}`: "",
		`{}`: "",
	}
	for body, want := range tests {
		t.Run(body, func(t *testing.T) {
			require.Equal(t, want, thinkingLevelFromOpenAIBody([]byte(body)))
		})
	}
}

func TestThinkingLevelFromGeminiBody(t *testing.T) {
	tests := map[string]string{
		`{"generationConfig":{"thinkingConfig":{"thinkingLevel":"medium"}}}`: "medium",
		`{"generationConfig":{"thinkingConfig":{"thinkingBudget":0}}}`:       "low",
		`{"generationConfig":{"thinkingConfig":{"thinkingBudget":4096}}}`:    "medium",
		`{"generationConfig":{"thinkingConfig":{"thinkingBudget":16000}}}`:   "high",
		`{"generationConfig":{"thinkingConfig":{"thinkingBudget":-1}}}`:      "high",
		`{"generationConfig":{"thinkingConfig":{}}}`:                         "",
		`{"contents":[]}`:                                                    "",
	}
	for body, want := range tests {
		t.Run(body, func(t *testing.T) {
			require.Equal(t, want, thinkingLevelFromGeminiBody([]byte(body)))
		})
	}
}
