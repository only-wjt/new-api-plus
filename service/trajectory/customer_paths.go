package trajectory

import (
	"path/filepath"
	"strings"
)

const (
	// byModelSubDir 统一交付根目录：所有客户导出不再按客户分目录，直接按 model 分。
	// 形态：{root}/by-model/{canonicalModel}/sessions/{sid}/。
	// 历史数据仍保留在旧的 customers/ 目录下，不迁移、不清理。
	// 注意：客户导出链路已停用，此目录保留仅供历史/手动触发，新采集不再写入。
	byModelSubDir = "by-model"

	// collectedSubDir 纯采集根目录：原样全量留存，按 {family}/{model} 分类。
	// 形态：{root}/collected/{family}/{canonicalModel}/sessions/{sid}/{ts}__{req}.json。
	collectedSubDir = "collected"

	modelDirOpus46 = "claude-opus-4-6"
	modelDirOpus48 = "claude-opus-4-8"

	// 采集大类目录名。
	familyClaude = "claude"
	familyGPT    = "gpt"
	familyGemini = "gemini"
	familyOther  = "other"
)

// modelFamily 推导采集大类：优先按模型名判定，模型名认不出时回退到 API 格式。
//   - 含 claude → claude；含 gpt → gpt；含 gemini → gemini。
//   - 都不含时按 format（formatClaude/formatOpenAI/formatGemini）回退；再不行归 other。
func modelFamily(model, format string) string {
	lower := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.Contains(lower, "claude"):
		return familyClaude
	case strings.Contains(lower, "gpt"):
		return familyGPT
	case strings.Contains(lower, "gemini"):
		return familyGemini
	}
	switch format {
	case formatClaude:
		return familyClaude
	case formatOpenAI:
		return familyGPT
	case formatGemini:
		return familyGemini
	default:
		return familyOther
	}
}

// collectModelDir 返回某次采集落点的 model 目录：{root}/collected/{family}/{canonicalModel}。
func collectModelDir(root, model, format string) string {
	return filepath.Join(root, collectedSubDir, modelFamily(model, format), canonicalTrajectoryModel(model))
}

// collectModelSessionsDir 返回 session 落点：{root}/collected/{family}/{canonicalModel}/sessions。
func collectModelSessionsDir(root, model, format string) string {
	return filepath.Join(collectModelDir(root, model, format), "sessions")
}

// collectModelManifestPath 返回该 family/model 的清单路径：.../{canonicalModel}/manifest.json。
func collectModelManifestPath(root, model, format string) string {
	return filepath.Join(collectModelDir(root, model, format), "manifest.json")
}

// modelDir 返回某模型的交付根目录：{root}/by-model/{canonicalModel}。
func modelDir(root, model string) string {
	return filepath.Join(root, byModelSubDir, canonicalTrajectoryModel(model))
}

// modelSessionsDir 返回某模型的 session 交付目录：{root}/by-model/{canonicalModel}/sessions。
func modelSessionsDir(root, model string) string {
	return filepath.Join(modelDir(root, model), "sessions")
}

func canonicalTrajectoryModel(model string) string {
	lower := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.Contains(lower, "opus-4-6"):
		return modelDirOpus46
	case strings.Contains(lower, "opus-4-7"):
		return "claude-opus-4-7"
	case strings.Contains(lower, "opus-4-8"):
		return modelDirOpus48
	case strings.Contains(lower, "gpt-5"):
		return "gpt-5"
	case strings.Contains(lower, "gemini-3"):
		return "gemini-3"
	default:
		return sanitizePathSegment(lower)
	}
}

func isCustomer3Model(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(lower, "opus-4-8")
}
