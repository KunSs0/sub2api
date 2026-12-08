package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func newGeminiVariantTestAccount(mapping map[string]any) *Account {
	return &Account{
		Platform:    PlatformGemini,
		Type:        AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": mapping},
	}
}

func TestGeminiThinkingVariantLevelFromClaudeBody(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantLevel  string
	}{
		{name: "effort high", body: `{"output_config":{"effort":"high"}}`, wantLevel: "high"},
		{name: "effort xhigh folds to high", body: `{"output_config":{"effort":"xhigh"}}`, wantLevel: "high"},
		{name: "effort medium stays medium", body: `{"output_config":{"effort":"medium"}}`, wantLevel: "medium"},
		{name: "effort low", body: `{"output_config":{"effort":"low"}}`, wantLevel: "low"},
		{name: "effort none folds to low", body: `{"output_config":{"effort":"none"}}`, wantLevel: "low"},
		{name: "thinking disabled wins", body: `{"thinking":{"type":"disabled"},"output_config":{"effort":"high"}}`, wantLevel: "low"},
		{name: "budget low", body: `{"thinking":{"type":"enabled","budget_tokens":1024}}`, wantLevel: "low"},
		{name: "budget medium", body: `{"thinking":{"type":"enabled","budget_tokens":4096}}`, wantLevel: "medium"},
		{name: "budget high", body: `{"thinking":{"type":"enabled","budget_tokens":32000}}`, wantLevel: "high"},
		{name: "no thinking params", body: `{}`, wantLevel: ""},
		{name: "unknown effort ignored", body: `{"output_config":{"effort":"turbo"}}`, wantLevel: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.wantLevel, geminiThinkingVariantLevelFromClaudeBody([]byte(tt.body)))
		})
	}
}

func TestGeminiThinkingVariantLevelFromBody(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantLevel string
	}{
		{name: "level high", body: `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"high"}}}`, wantLevel: "high"},
		{name: "level medium", body: `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"medium"}}}`, wantLevel: "medium"},
		{name: "budget zero", body: `{"generationConfig":{"thinkingConfig":{"thinkingBudget":0}}}`, wantLevel: "low"},
		{name: "budget medium", body: `{"generationConfig":{"thinkingConfig":{"thinkingBudget":4096}}}`, wantLevel: "medium"},
		{name: "budget high", body: `{"generationConfig":{"thinkingConfig":{"thinkingBudget":16000}}}`, wantLevel: "high"},
		{name: "budget dynamic", body: `{"generationConfig":{"thinkingConfig":{"thinkingBudget":-1}}}`, wantLevel: "high"},
		{name: "no thinking config", body: `{"contents":[]}`, wantLevel: ""},
		{name: "empty thinking config", body: `{"generationConfig":{"thinkingConfig":{}}}`, wantLevel: ""},
		{name: "invalid json", body: `{`, wantLevel: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.wantLevel, geminiThinkingVariantLevelFromBody([]byte(tt.body)))
		})
	}
}

func TestResolveGeminiThinkingVariantModel(t *testing.T) {
	variantMapping := map[string]any{
		"gemini-4-argon-high":   "[官逆]gemini-4-argon-high",
		"gemini-4-argon-medium": "[官逆]gemini-4-argon-medium",
		"gemini-4-argon-low":    "[官逆]gemini-4-argon-low",
	}
	selfMapped := map[string]any{
		"gemini-4-argon":        "gemini-4-argon",
		"gemini-4-argon-high":   "[官逆]gemini-4-argon-high",
		"gemini-4-argon-medium": "[官逆]gemini-4-argon-medium",
		"gemini-4-argon-low":    "[官逆]gemini-4-argon-low",
	}

	t.Run("explicit level picks variant", func(t *testing.T) {
		account := newGeminiVariantTestAccount(variantMapping)
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "medium")
		require.Equal(t, "[官逆]gemini-4-argon-medium", got)
	})

	t.Run("missing level defaults to high when bare name unmapped", func(t *testing.T) {
		account := newGeminiVariantTestAccount(variantMapping)
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "")
		require.Equal(t, "[官逆]gemini-4-argon-high", got)
	})

	t.Run("missing level keeps bare name when explicitly mapped", func(t *testing.T) {
		account := newGeminiVariantTestAccount(selfMapped)
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "")
		require.Equal(t, "gemini-4-argon", got)
	})

	t.Run("explicit level overrides explicit bare mapping", func(t *testing.T) {
		account := newGeminiVariantTestAccount(selfMapped)
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "low")
		require.Equal(t, "[官逆]gemini-4-argon-low", got)
	})

	t.Run("no variant mapping keeps mapped model", func(t *testing.T) {
		account := newGeminiVariantTestAccount(map[string]any{"gemini-4-argon": "gemini-4-argon"})
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "high")
		require.Equal(t, "gemini-4-argon", got)
	})

	t.Run("suffixed request is not rewritten", func(t *testing.T) {
		account := newGeminiVariantTestAccount(selfMapped)
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon-low", account.GetMappedModel("gemini-4-argon-low"), "high")
		require.Equal(t, "[官逆]gemini-4-argon-low", got)
	})

	t.Run("missing preferred level falls back to deeper variant", func(t *testing.T) {
		account := newGeminiVariantTestAccount(map[string]any{
			"gemini-4-argon-high": "[官逆]gemini-4-argon-high",
			"gemini-4-argon-low":  "[官逆]gemini-4-argon-low",
		})
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "medium")
		require.Equal(t, "[官逆]gemini-4-argon-high", got)
	})

	t.Run("explicit level overrides fixed variant mapping", func(t *testing.T) {
		account := newGeminiVariantTestAccount(map[string]any{
			"gemini-4-argon":      "[官逆]gemini-4-argon-high",
			"gemini-4-argon-high": "[官逆]gemini-4-argon-high",
			"gemini-4-argon-low":  "[官逆]gemini-4-argon-low",
		})
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "low")
		require.Equal(t, "[官逆]gemini-4-argon-low", got)
	})

	t.Run("fixed variant mapping kept without explicit level", func(t *testing.T) {
		account := newGeminiVariantTestAccount(map[string]any{
			"gemini-4-argon":      "[官逆]gemini-4-argon-high",
			"gemini-4-argon-high": "[官逆]gemini-4-argon-high",
		})
		got := resolveGeminiThinkingVariantModel(account, "gemini-4-argon", account.GetMappedModel("gemini-4-argon"), "")
		require.Equal(t, "[官逆]gemini-4-argon-high", got)
	})
}

func TestAccountIsModelSupportedWithThinkingVariants(t *testing.T) {
	account := newGeminiVariantTestAccount(map[string]any{
		"gemini-4-argon-high":   "[官逆]gemini-4-argon-high",
		"gemini-4-argon-medium": "[官逆]gemini-4-argon-medium",
		"gemini-4-argon-low":    "[官逆]gemini-4-argon-low",
	})
	require.True(t, account.IsModelSupported("gemini-4-argon"))
	require.False(t, account.IsModelSupported("gemini-4-carbon"))

	other := newGeminiVariantTestAccount(map[string]any{"claude-*": "claude-sonnet-4-5"})
	require.False(t, other.IsModelSupported("gemini-4-argon"))
}
