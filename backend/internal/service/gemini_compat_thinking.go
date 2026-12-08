package service

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// geminiThinkingParam 是上游模型接受的思考参数形态。
type geminiThinkingParam int

const (
	geminiThinkingParamNone geminiThinkingParam = iota
	geminiThinkingParamBudget
	geminiThinkingParamLevel
)

const (
	gemini25ProMaxThinkingBudget       = 32768
	gemini25ProMinThinkingBudget       = 128
	gemini25FlashMaxThinkingBudget     = 24576
	gemini25FlashLiteMinThinkingBudget = 512
)

// geminiThinkingParamForModel 按上游模型名判断思考参数形态：2.5 系列用 thinkingBudget，
// 3 及以上用 thinkingLevel。2.5 之前的版本、无法解析版本号的名字、图像/语音/向量类模型
// 不写思考参数。
func geminiThinkingParamForModel(model string) geminiThinkingParam {
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	rest, ok := strings.CutPrefix(name, "gemini-")
	if !ok {
		return geminiThinkingParamNone
	}
	for _, kind := range []string{"image", "tts", "embedding", "live", "audio"} {
		if strings.Contains(rest, kind) {
			return geminiThinkingParamNone
		}
	}
	version, _, _ := strings.Cut(rest, "-")
	majorText, minorText, _ := strings.Cut(version, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil {
		return geminiThinkingParamNone
	}
	minor := 0
	if minorText != "" {
		if minor, err = strconv.Atoi(minorText); err != nil {
			return geminiThinkingParamNone
		}
	}
	switch {
	case major >= 3:
		return geminiThinkingParamLevel
	case major == 2 && minor >= 5:
		return geminiThinkingParamBudget
	default:
		return geminiThinkingParamNone
	}
}

// geminiModelNameCarriesThinkingTier 判断模型名是否以档位后缀结尾（如 -low/-high），
// 这类名字由上游按名字选档，不再叠加思考档位参数。
func geminiModelNameCarriesThinkingTier(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	for _, suffix := range []string{"-minimal", "-low", "-medium", "-high", "-xhigh", "-max", "-tiered"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// claudeThinkingIntent 是 Anthropic 请求体里与思考相关的意图。
type claudeThinkingIntent struct {
	thinkingType string // enabled / adaptive / disabled / 空
	tier         string // minimal / low / medium / high / 空
	budgetTokens int    // thinking.type=enabled 时的 budget_tokens
}

// parseClaudeThinkingIntent 读取 Anthropic 请求的思考参数。thinking.type=disabled 优先于
// output_config.effort；effort 归一到 minimal/low/medium/high，未识别的取值视为未指定。
func parseClaudeThinkingIntent(claudeBody []byte) claudeThinkingIntent {
	intent := claudeThinkingIntent{
		thinkingType: strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "thinking.type").String())),
	}
	if intent.thinkingType == "disabled" {
		intent.tier = "minimal"
		return intent
	}
	switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "output_config.effort").String())) {
	case "none", "minimal":
		intent.tier = "minimal"
	case "low":
		intent.tier = "low"
	case "medium":
		intent.tier = "medium"
	case "high", "xhigh", "max":
		intent.tier = "high"
	}
	if intent.thinkingType == "enabled" {
		intent.budgetTokens = int(gjson.GetBytes(claudeBody, "thinking.budget_tokens").Int())
	}
	return intent
}

// claudeRequestEnablesThinking 判断 Anthropic 请求是否开启了思考输出。
func claudeRequestEnablesThinking(claudeBody []byte) bool {
	switch parseClaudeThinkingIntent(claudeBody).thinkingType {
	case "enabled", "adaptive":
		return true
	default:
		return false
	}
}

// geminiThinkingLevelFor 把思考意图映射为 thinkingLevel；返回空串表示交给模型默认档位。
// minimal 只发给 flash 系列，其余模型用 low；medium 只发给 flash 系列、Gemini 3.1 Pro
// 与 Gemini 4 Carbon，其余模型用 high。未指定档位时保留上游默认值。
func geminiThinkingLevelFor(model string, intent claudeThinkingIntent) string {
	tier := intent.tier
	if tier == "" && intent.budgetTokens > 0 {
		switch {
		case intent.budgetTokens <= 1024:
			tier = "low"
		case intent.budgetTokens <= 8192:
			tier = "medium"
		default:
			tier = "high"
		}
	}
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	isFlash := strings.Contains(name, "flash")
	if tier == "minimal" && !isFlash {
		tier = "low"
	}
	if tier == "medium" && !isFlash && !strings.HasPrefix(name, "gemini-3.1-pro") && name != "gemini-4-carbon" {
		tier = "high"
	}
	return tier
}

// geminiThinkingBudgetFor 把思考意图映射为 Gemini 2.5 的 thinkingBudget；ok=false 表示交给
// 模型动态预算。Pro 不能关闭思考（最小 128，最大 32768），Flash 为 0–24576，
// Flash-Lite 的正预算最小 512。
func geminiThinkingBudgetFor(model string, intent claudeThinkingIntent) (budget int, ok bool) {
	name := strings.ToLower(model)
	isPro := strings.Contains(name, "pro")
	maxBudget, minPositive := gemini25FlashMaxThinkingBudget, 1
	switch {
	case isPro:
		maxBudget, minPositive = gemini25ProMaxThinkingBudget, gemini25ProMinThinkingBudget
	case strings.Contains(name, "flash-lite"):
		minPositive = gemini25FlashLiteMinThinkingBudget
	}
	switch intent.tier {
	case "minimal":
		if isPro {
			return gemini25ProMinThinkingBudget, true
		}
		return 0, true
	case "low":
		budget = 1024
	case "medium":
		budget = 8192
	case "high":
		budget = maxBudget
	default:
		if intent.budgetTokens <= 0 {
			return 0, false
		}
		budget = intent.budgetTokens
	}
	budget = min(max(budget, minPositive), maxBudget)
	return budget, true
}

// applyGeminiCompatThinkingConfig 把兼容入口（Anthropic 形态请求体）的思考意图写进转换后的
// Gemini 请求 generationConfig.thinkingConfig。includeThoughts 为 true 时要求上游返回
// 思考摘要（thought=true 的 part）；思考被关闭（预算为 0）时不要求。
func applyGeminiCompatThinkingConfig(geminiReq, claudeBody []byte, upstreamModel string, includeThoughts bool) []byte {
	param := geminiThinkingParamForModel(upstreamModel)
	if param == geminiThinkingParamNone {
		return geminiReq
	}
	intent := parseClaudeThinkingIntent(claudeBody)
	out := geminiReq
	thinkingOff := false
	if !geminiModelNameCarriesThinkingTier(upstreamModel) {
		switch param {
		case geminiThinkingParamLevel:
			if level := geminiThinkingLevelFor(upstreamModel, intent); level != "" {
				out = setGeminiThinkingField(out, "thinkingLevel", level)
			}
		case geminiThinkingParamBudget:
			if budget, ok := geminiThinkingBudgetFor(upstreamModel, intent); ok {
				out = setGeminiThinkingField(out, "thinkingBudget", budget)
				thinkingOff = budget == 0
			}
		}
	}
	if includeThoughts && !thinkingOff {
		out = setGeminiThinkingField(out, "includeThoughts", true)
	}
	return out
}

// geminiThinkingVariantLevelFromClaudeBody 返回 Claude 形态请求体显式指定的思考档位
// （low/medium/high），未显式指定时返回空串。用于把裸 Gemini 模型名解析到账号映射表里
// 对应的档位变体；与 geminiThinkingLevelFor 不同，这里不做"非 flash 不给 medium"这类
// 能力折算——档位直接对应上游变体名。
func geminiThinkingVariantLevelFromClaudeBody(claudeBody []byte) string {
	intent := parseClaudeThinkingIntent(claudeBody)
	switch intent.tier {
	case "minimal", "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	}
	if intent.budgetTokens <= 0 {
		return ""
	}
	switch {
	case intent.budgetTokens <= geminiThinkingBudgetLowMax:
		return "low"
	case intent.budgetTokens <= geminiThinkingBudgetMediumMax:
		return "medium"
	default:
		return "high"
	}
}

// geminiThinkingVariantLevelFromBody 返回 Gemini 原生请求体 generationConfig.thinkingConfig
// 显式指定的思考档位，未携带 thinkingConfig 时返回空串（不改变模型名，交上游默认行为）。
func geminiThinkingVariantLevelFromBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var probe geminiThinkingConfigProbe
	if err := json.Unmarshal(body, &probe); err != nil || probe.GenerationConfig.ThinkingConfig == nil {
		return ""
	}
	tc := probe.GenerationConfig.ThinkingConfig
	switch strings.ToLower(strings.TrimSpace(tc.ThinkingLevel)) {
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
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
		return "high" // -1 = 动态思考，档位变体里取最深的 high
	case budget <= geminiThinkingBudgetLowMax:
		return "low"
	case budget <= geminiThinkingBudgetMediumMax:
		return "medium"
	default:
		return "high"
	}
}

// resolveGeminiThinkingVariantModel 为裸 Gemini 模型名按思考档位挑选账号映射表里带后缀的
// 上游变体（gemini-4-argon + high → 映射键 gemini-4-argon-high 的目标）。只在账号显式配置了
// 档位变体时生效，因此没有这些上游模型的账号行为不变。level 为空时由
// defaultGeminiThinkingVariantLevel 兜底；未配置变体时原样返回 mappedModel。
func resolveGeminiThinkingVariantModel(account *Account, requestedModel, mappedModel, level string) string {
	if account == nil {
		return mappedModel
	}
	model := strings.TrimPrefix(strings.TrimSpace(requestedModel), "models/")
	if !strings.HasPrefix(model, "gemini-") || hasGeminiThinkingVariantSuffix(model) {
		return mappedModel
	}
	mapping := account.GetModelMapping()
	if len(mapping) == 0 {
		return mappedModel
	}
	if level == "" {
		level = defaultGeminiThinkingVariantLevel(account, requestedModel)
	}
	if level == "" {
		return mappedModel
	}
	// 首选档位缺失时按 high → medium → low → tiered 降级，取账号配置里存在的变体。
	for _, candidate := range []string{level, "high", "medium", "low", "tiered"} {
		if candidate == "" {
			continue
		}
		if target, exists := mapping[model+"-"+candidate]; exists && strings.TrimSpace(target) != "" {
			return target
		}
	}
	return mappedModel
}

// defaultGeminiThinkingVariantLevel 处理请求没写思考档位的情况：裸名本身已在映射表里
// （精确或通配符）时保持原样，尊重既有配置；只配置了档位变体时按 high 兜底，避免把
// 上游不存在的裸名直接发出。
func defaultGeminiThinkingVariantLevel(account *Account, requestedModel string) string {
	mapping := account.GetModelMapping()
	if len(mapping) == 0 || mappingSupportsRequestedModel(mapping, strings.TrimSpace(requestedModel)) {
		return ""
	}
	return "high"
}

func setGeminiThinkingField(body []byte, field string, value any) []byte {
	updated, err := sjson.SetBytes(body, "generationConfig.thinkingConfig."+field, value)
	if err != nil {
		return body
	}
	return updated
}

// isGeminiThoughtPart 判断响应 part 是否为思考摘要。
func isGeminiThoughtPart(part map[string]any) bool {
	thought, _ := part["thought"].(bool)
	return thought
}

// dropClaudeHistoryThinkingBlocks 删除 Anthropic 请求历史消息里的 thinking/redacted_thinking 块，
// 只含思考块的消息整条删除；与 convertClaudeMessagesToGeminiContents 的取舍一致，供签名降级
// 重试在把思考块改写成正文之前使用。
func dropClaudeHistoryThinkingBlocks(claudeBody []byte) []byte {
	var req map[string]any
	if err := json.Unmarshal(claudeBody, &req); err != nil {
		return claudeBody
	}
	messages, ok := req["messages"].([]any)
	if !ok {
		return claudeBody
	}
	changed := false
	kept := make([]any, 0, len(messages))
	for _, m := range messages {
		mm, ok := m.(map[string]any)
		if !ok {
			kept = append(kept, m)
			continue
		}
		blocks, ok := mm["content"].([]any)
		if !ok {
			kept = append(kept, m)
			continue
		}
		filtered := make([]any, 0, len(blocks))
		for _, block := range blocks {
			if bm, ok := block.(map[string]any); ok {
				if bt, _ := bm["type"].(string); bt == "thinking" || bt == "redacted_thinking" {
					continue
				}
			}
			filtered = append(filtered, block)
		}
		if len(filtered) == len(blocks) {
			kept = append(kept, m)
			continue
		}
		// 原消息是多块，转换器会过滤空白正文块；删掉思考块后同样过滤，避免剩下的单块空白正文被原样发出。
		nonBlank := filtered[:0]
		for _, block := range filtered {
			if bm, ok := block.(map[string]any); ok {
				if bt, _ := bm["type"].(string); bt == "text" {
					if text, _ := bm["text"].(string); strings.TrimSpace(text) == "" {
						continue
					}
				}
			}
			nonBlank = append(nonBlank, block)
		}
		filtered = nonBlank
		changed = true
		if len(filtered) == 0 {
			continue
		}
		mm["content"] = filtered
		kept = append(kept, mm)
	}
	if !changed {
		return claudeBody
	}
	req["messages"] = kept
	out, err := json.Marshal(req)
	if err != nil {
		return claudeBody
	}
	return out
}

// dropChatReasoningContentParts 删除 Chat Completions assistant 消息 content 数组里
// type 为 thinking/reasoning 的部分；字符串形态的 content 原样返回。
func dropChatReasoningContentParts(content json.RawMessage) json.RawMessage {
	if !bytes.HasPrefix(bytes.TrimSpace(content), []byte("[")) {
		return content
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(content, &parts); err != nil {
		return content
	}
	kept := make([]json.RawMessage, 0, len(parts))
	for _, part := range parts {
		switch gjson.GetBytes(part, "type").String() {
		case "thinking", "reasoning":
			continue
		}
		kept = append(kept, part)
	}
	if len(kept) == len(parts) {
		return content
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return content
	}
	return out
}
