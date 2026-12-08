package service

import (
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

// 思考强度后缀拼接。
//
// 部分上游把同一个模型按思考强度拆成多个模型名（gemini-4-argon-low/-medium/-high）。
// 账号在 credentials.thinking_suffix 里给某个公开模型打开开关后，网关读取请求里的思考
// 强度，把 -low/-medium/-high 拼到映射后的上游模型名末尾；请求没写强度时用配置的默认
// 档位兜底。没有打开开关的模型完全不受影响，与平台、模型名无关。
//
// 配置形态（键是请求里的公开模型名，与 model_mapping 的 from 对应）：
//
//	"thinking_suffix": {
//	  "gemini-4-argon": { "enabled": true, "default_level": "high" },
//	  "gpt-6.2-sol": true
//	}
//
// true 等价于 {"enabled": true}，默认档位按 high 兜底。

const (
	thinkingLevelLow    = "low"
	thinkingLevelMedium = "medium"
	thinkingLevelHigh   = "high"
)

// thinkingSuffixLevels 是已知的档位后缀，用于避免在已经带档位的上游名上重复拼接。
var thinkingSuffixLevels = []string{"-minimal", "-low", "-medium", "-high", "-xhigh", "-max", "-tiered"}

// thinkingSuffixRule 是单个模型的拼接配置。
type thinkingSuffixRule struct {
	Enabled      bool
	DefaultLevel string
}

// normalizeThinkingLevel 把请求里的各种强度写法归一成 low/medium/high。
// 返回空串表示请求没有指定强度。
func normalizeThinkingLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "none", "minimal", "low":
		return thinkingLevelLow
	case "medium":
		return thinkingLevelMedium
	case "high", "xhigh", "max", "ultra":
		return thinkingLevelHigh
	}
	return ""
}

// thinkingSuffixRule 读取账号为某个公开模型配置的拼接规则。
func (a *Account) thinkingSuffixRule(requestedModel string) (thinkingSuffixRule, bool) {
	if a == nil {
		return thinkingSuffixRule{}, false
	}
	raw, ok := a.Credentials["thinking_suffix"].(map[string]any)
	if !ok || len(raw) == 0 {
		return thinkingSuffixRule{}, false
	}
	model := strings.TrimSpace(requestedModel)
	entry, exists := raw[model]
	if !exists {
		if trimmed := strings.TrimPrefix(model, "models/"); trimmed != model {
			entry, exists = raw[trimmed]
		}
	}
	if !exists {
		return thinkingSuffixRule{}, false
	}
	rule := thinkingSuffixRule{DefaultLevel: thinkingLevelHigh}
	switch value := entry.(type) {
	case bool:
		rule.Enabled = value
	case string:
		rule.Enabled = true
		if level := normalizeThinkingLevel(value); level != "" {
			rule.DefaultLevel = level
		}
	case map[string]any:
		enabled, _ := value["enabled"].(bool)
		rule.Enabled = enabled
		defaultLevel, _ := value["default_level"].(string)
		if level := normalizeThinkingLevel(defaultLevel); level != "" {
			rule.DefaultLevel = level
		}
	}
	if !rule.Enabled {
		return thinkingSuffixRule{}, false
	}
	return rule, true
}

// hasThinkingTierSuffix 判断模型名是否已带档位后缀。
func hasThinkingTierSuffix(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	for _, suffix := range thinkingSuffixLevels {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// thinkingLevelFromClaudeBody 返回 Claude 形态请求体指定的思考档位。
// effort 优先于 thinking 配置，与 geminiThinkingLevelFor 的取值口径一致。
func thinkingLevelFromClaudeBody(claudeBody []byte) string {
	intent := parseClaudeThinkingIntent(claudeBody)
	switch intent.tier {
	case "minimal", "low":
		return thinkingLevelLow
	case "medium":
		return thinkingLevelMedium
	case "high":
		return thinkingLevelHigh
	}
	if intent.budgetTokens <= 0 {
		return ""
	}
	switch {
	case intent.budgetTokens <= geminiThinkingBudgetLowMax:
		return thinkingLevelLow
	case intent.budgetTokens <= geminiThinkingBudgetMediumMax:
		return thinkingLevelMedium
	default:
		return thinkingLevelHigh
	}
}

// thinkingLevelFromOpenAIBody 返回 OpenAI（Responses / Chat Completions）请求体里的
// 思考强度：Responses 用 reasoning.effort，Chat Completions 用 reasoning_effort。
func thinkingLevelFromOpenAIBody(body []byte) string {
	for _, path := range []string{"reasoning.effort", "reasoning_effort"} {
		if level := normalizeThinkingLevel(gjson.GetBytes(body, path).String()); level != "" {
			return level
		}
	}
	return ""
}

// thinkingLevelFromGeminiBody 返回 Gemini 原生请求体 generationConfig.thinkingConfig 的档位。
func thinkingLevelFromGeminiBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var probe geminiThinkingConfigProbe
	if err := json.Unmarshal(body, &probe); err != nil || probe.GenerationConfig.ThinkingConfig == nil {
		return ""
	}
	tc := probe.GenerationConfig.ThinkingConfig
	switch strings.ToLower(strings.TrimSpace(tc.ThinkingLevel)) {
	case "low", "medium", "high":
		return strings.ToLower(strings.TrimSpace(tc.ThinkingLevel))
	}
	if tc.ThinkingBudget == nil {
		return ""
	}
	budget, err := tc.ThinkingBudget.Float64()
	if err != nil {
		return ""
	}
	switch {
	case budget < 0:
		return thinkingLevelHigh // -1 = 动态思考，档位后缀取最深的 high
	case budget <= geminiThinkingBudgetLowMax:
		return thinkingLevelLow
	case budget <= geminiThinkingBudgetMediumMax:
		return thinkingLevelMedium
	default:
		return thinkingLevelHigh
	}
}

// applyThinkingSuffixToModel 在账号为 requestedModel 打开开关时，把思考档位后缀拼到
// 映射后的上游模型名末尾。level 为空时用配置的默认档位；上游名已带档位后缀时不重复拼接。
func applyThinkingSuffixToModel(account *Account, requestedModel, mappedModel, level string) string {
	if account == nil || strings.TrimSpace(mappedModel) == "" {
		return mappedModel
	}
	rule, ok := account.thinkingSuffixRule(requestedModel)
	if !ok {
		return mappedModel
	}
	effective := normalizeThinkingLevel(level)
	if effective == "" {
		effective = rule.DefaultLevel
	}
	if effective == "" {
		effective = thinkingLevelHigh
	}
	if hasThinkingTierSuffix(mappedModel) {
		return mappedModel
	}
	return mappedModel + "-" + effective
}
