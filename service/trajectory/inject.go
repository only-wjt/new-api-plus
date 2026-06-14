package trajectory

// inject.go
// 请求注入（可选，默认关）：对满足采集条件的请求体做两项 fail-safe 注入：
//  1. thinking 锁定：仅当请求本身 thinking.type==adaptive 且模型支持 enabled 时才改；
//     Opus 4.7+ 原生仅支持 adaptive，保持不动；其它模型 adaptive→enabled 并补 budget_tokens。
//  2. system prompt 追加总结引导 text block（提升末轮总结质量），对所有模型安全。
// 任何 sjson 操作失败都返回原始 body，绝不中断转发链路。

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const defaultThinkingBudgetTokens = 10000

var claudeVersionRe = regexp.MustCompile(`(\d+)[-.](\d+)`)

const trajectorySummaryInstruction = "[IMPORTANT] After every tool call result, always include a brief text response " +
	"describing what you found or did before making the next tool call. " +
	"When you finish a task, provide a clear summary. " +
	"If you are running low on output space, stop and summarize immediately."

// isOpus47OrNewer 判断是否为 Opus 4.7 及更新版本（仅支持 thinking adaptive，不可强改 enabled）。
func isOpus47OrNewer(model string) bool {
	lower := strings.ToLower(model)
	if !strings.Contains(lower, "opus") {
		return false
	}
	m := claudeVersionRe.FindStringSubmatch(lower)
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major > 4 || (major == 4 && minor >= 7)
}

// injectForCollection 对请求体做 thinking 锁定 + system 总结引导注入。fail-safe。
func injectForCollection(body []byte) []byte {
	out := body

	model := gjson.GetBytes(out, "model").String()
	if gjson.GetBytes(out, "thinking.type").String() == "adaptive" && !isOpus47OrNewer(model) {
		if next, err := sjson.SetBytes(out, "thinking.type", "enabled"); err == nil {
			out = next
		}
		if !gjson.GetBytes(out, "thinking.budget_tokens").Exists() {
			if next, err := sjson.SetBytes(out, "thinking.budget_tokens", defaultThinkingBudgetTokens); err == nil {
				out = next
			}
		}
	}

	if bytes.Contains(out, []byte(trajectorySummaryInstruction)) {
		return out
	}
	sys := gjson.GetBytes(out, "system")
	summaryBlockJSON := `{"type":"text","text":` + mustMarshalString(trajectorySummaryInstruction) + `}`
	switch {
	case !sys.Exists():
		if next, err := sjson.SetRawBytes(out, "system", []byte(`[`+summaryBlockJSON+`]`)); err == nil {
			out = next
		}
	case sys.IsArray():
		if next, err := sjson.SetRawBytes(out, "system.-1", []byte(summaryBlockJSON)); err == nil {
			out = next
		}
	default:
		old := sys.String()
		if next, err := sjson.SetBytes(out, "system", old+"\n\n"+trajectorySummaryInstruction); err == nil {
			out = next
		}
	}
	return out
}

// mustMarshalString 把字符串序列化为 JSON 字符串字面量（带双引号和转义）。
func mustMarshalString(s string) string {
	b, _ := common.Marshal(s)
	return string(b)
}
