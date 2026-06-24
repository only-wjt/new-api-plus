package trajectory

// hooks.go
// 转发链路集成入口（合并 sub2api 的 inject + begin + submit）。
// 采集上下文通过 gin.Context 跨包传递：hook(a) 在 relay 包写入，hook(b/c/d) 在 claude 包读取。
// 全程 fail-safe：任一前置条件不满足静默返回，绝不影响转发。

import (
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// gin.Context 中存放采集上下文的 key。
const captureKey = "trajectory_capture"

// 采集格式维度：决定下游用 Anthropic 专用管线还是 OpenAI 原样存管线。
const (
	formatClaude = "claude"
	formatOpenAI = "openai"
	formatGemini = "gemini"
)

// trajectoryCapture 单次请求的采集上下文，挂在 gin.Context 上。
// 同一请求内由单个 goroutine 顺序访问（流式消费 SSE 的循环），无需加锁。
type trajectoryCapture struct {
	sessionID      string
	requestID      string
	model          string
	thinkingEffort string
	format         string // formatClaude / formatOpenAI
	timestamp      time.Time
	requestBody    []byte
	streamEvents   []string
	stream         bool
}

// appendStreamEvent 累积一个流式 SSE data 事件（去掉 "data: " 前缀后的 JSON）。
func (cap *trajectoryCapture) appendStreamEvent(data string) {
	if cap == nil {
		return
	}
	if data == "" || data == "[DONE]" {
		return
	}
	cap.streamEvents = append(cap.streamEvents, data)
}

// finalizeRequestID 确保 capture 有 request_id：优先上游 x-request-id，缺失生成本地 ID。
func (cap *trajectoryCapture) finalizeRequestID(upstreamRequestID string) {
	if cap == nil {
		return
	}
	if cap.requestID != "" {
		return
	}
	if strings.TrimSpace(upstreamRequestID) != "" {
		cap.requestID = strings.TrimSpace(upstreamRequestID)
		return
	}
	cap.requestID = newLocalRequestID()
}

func getCapture(c *gin.Context) *trajectoryCapture {
	if c == nil {
		return nil
	}
	v, ok := c.Get(captureKey)
	if !ok {
		return nil
	}
	cap, _ := v.(*trajectoryCapture)
	return cap
}

// admin 判定缓存：relay 热路径 token 鉴权 context 只有 id 没有 role，必须查 DB；加 30s 缓存降压。
type adminCacheEntry struct {
	isAdmin bool
	exp     int64
}

var adminCache sync.Map

const adminCacheTTL = 30 * time.Second

func apiKeyIsAdmin(c *gin.Context) bool {
	if c == nil {
		return false
	}
	id := c.GetInt("id")
	if id <= 0 {
		return false
	}
	now := time.Now().UnixNano()
	if v, ok := adminCache.Load(id); ok {
		if e, ok := v.(adminCacheEntry); ok && now < e.exp {
			return e.isAdmin
		}
	}
	isAdmin := model.IsAdmin(id)
	adminCache.Store(id, adminCacheEntry{isAdmin: isAdmin, exp: now + int64(adminCacheTTL)})
	return isAdmin
}

// BeforeForward 转发前钩子(a)：门禁判定 + 可选注入 + 建采集上下文。
// 返回（可能注入后的）最终 body —— 调用方必须用返回值替换实际发出的 body。
func BeforeForward(c *gin.Context, modelName, effort string, stream bool, body []byte) []byte {
	tc := Get()
	if tc == nil || !tc.Enabled() || c == nil {
		return body
	}
	s := GetSettings()
	if !s.Enabled {
		return body
	}
	tc.statEvaluated.Add(1)
	// 先判模型范围（无 DB），再判 admin（有 DB，命中范围才查）。
	if !modelInScope(modelName, s) {
		return body
	}
	if s.AdminOnly && !apiKeyIsAdmin(c) {
		return body
	}
	tc.statMatched.Add(1)

	finalBody := body
	if s.InjectEnabled {
		finalBody = injectForCollection(body)
	}

	reqCopy := make([]byte, len(finalBody))
	copy(reqCopy, finalBody)
	cap := &trajectoryCapture{
		sessionID:      orUUID(sessionHash(body)),
		model:          modelName,
		thinkingEffort: normalizeThinkingEffort(effort, finalBody),
		format:         formatClaude,
		timestamp:      time.Now().UTC(),
		requestBody:    reqCopy,
		stream:         stream,
	}
	c.Set(captureKey, cap)
	return finalBody
}

// normalizeThinkingEffort 统一客户1打包使用的 thinking effort 口径。
// 优先使用 output_config.effort；老式 thinking.enabled/adaptive 请求没有 effort 时，按 high 兜底。
func normalizeThinkingEffort(effort string, reqBody []byte) string {
	if v := strings.ToLower(strings.TrimSpace(effort)); v != "" {
		return v
	}
	if v := strings.ToLower(strings.TrimSpace(gjson.GetBytes(reqBody, "output_config.effort").String())); v != "" {
		return v
	}
	switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(reqBody, "thinking.type").String())) {
	case "enabled", "adaptive":
		return "high"
	default:
		return ""
	}
}

// BeforeForwardOpenAI 转发前钩子(a) —— OpenAI 原生格式链路专用。
// 与 BeforeForward 同构，区别：
//   - format=openai，下游走 OpenAI 原样存管线（不重组、不做 Anthropic 质检、独立目录）。
//   - 不调 injectForCollection（那是 Anthropic thinking/system 注入，对 OpenAI 不安全）。
//   - sessionID 走 sessionHashOpenAI（OpenAI 无 metadata.user_id）。
//
// 返回值即原 body（OpenAI 路径不注入），调用方仍以返回值为准以保持调用约定一致。
func BeforeForwardOpenAI(c *gin.Context, modelName, effort string, stream bool, body []byte) []byte {
	tc := Get()
	if tc == nil || !tc.Enabled() || c == nil {
		return body
	}
	s := GetSettings()
	if !s.Enabled {
		return body
	}
	tc.statEvaluated.Add(1)
	if !modelInScope(modelName, s) {
		return body
	}
	if s.AdminOnly && !apiKeyIsAdmin(c) {
		return body
	}
	tc.statMatched.Add(1)

	reqCopy := make([]byte, len(body))
	copy(reqCopy, body)
	cap := &trajectoryCapture{
		sessionID:      orUUID(sessionHashOpenAI(body)),
		model:          modelName,
		thinkingEffort: strings.ToLower(strings.TrimSpace(effort)),
		format:         formatOpenAI,
		timestamp:      time.Now().UTC(),
		requestBody:    reqCopy,
		stream:         stream,
	}
	c.Set(captureKey, cap)
	return body
}

// BeforeForwardGemini 转发前钩子(a) —— Gemini 原生格式链路专用。
func BeforeForwardGemini(c *gin.Context, modelName string, stream bool, body []byte) []byte {
	tc := Get()
	if tc == nil || !tc.Enabled() || c == nil {
		return body
	}
	s := GetSettings()
	if !s.Enabled {
		return body
	}
	tc.statEvaluated.Add(1)
	if !modelInScope(modelName, s) {
		return body
	}
	if s.AdminOnly && !apiKeyIsAdmin(c) {
		return body
	}
	tc.statMatched.Add(1)

	reqCopy := make([]byte, len(body))
	copy(reqCopy, body)
	cap := &trajectoryCapture{
		sessionID:   orUUID(sessionHashGemini(body)),
		model:       modelName,
		format:      formatGemini,
		timestamp:   time.Now().UTC(),
		requestBody: reqCopy,
		stream:      stream,
	}
	c.Set(captureKey, cap)
	return body
}

// AppendStreamEvent 流式钩子(b)：逐 SSE event 累积（纯内存）。
func AppendStreamEvent(c *gin.Context, data string) {
	cap := getCapture(c)
	if cap == nil {
		return
	}
	cap.appendStreamEvent(data)
}

// SubmitStream 流式钩子(c)：流读完后重组完整 Anthropic message 并异步提交（仅 Claude 格式）。
func SubmitStream(c *gin.Context, upstreamRequestID string) {
	tc := Get()
	if tc == nil {
		return
	}
	cap := getCapture(c)
	if cap == nil || len(cap.streamEvents) == 0 {
		return
	}
	respBody, err := reassembleAnthropicMessage(cap.streamEvents)
	if err != nil {
		tlog("reassemble failed: session=%s err=%v", cap.sessionID, err)
		return
	}
	cap.finalizeRequestID(upstreamRequestID)
	tc.Submit(cap, respBody)
}

// SubmitNonStream 非流式钩子(d)：用上游完整原生 body 异步提交（仅 Claude 格式）。
func SubmitNonStream(c *gin.Context, upstreamRequestID string, respBody []byte) {
	tc := Get()
	if tc == nil {
		return
	}
	cap := getCapture(c)
	if cap == nil {
		return
	}
	cap.finalizeRequestID(upstreamRequestID)
	tc.Submit(cap, respBody)
}

// SubmitStreamOpenAI 流式钩子(c) —— OpenAI 原生格式专用。
// 不重组为完整 message（"原样存"），把累积的 SSE delta 事件原样打包后异步落盘。
func SubmitStreamOpenAI(c *gin.Context, upstreamRequestID string) {
	tc := Get()
	if tc == nil {
		return
	}
	cap := getCapture(c)
	if cap == nil || cap.format != formatOpenAI || len(cap.streamEvents) == 0 {
		return
	}
	respBody := packOpenAIStreamEvents(cap.streamEvents)
	cap.finalizeRequestID(upstreamRequestID)
	tc.SubmitOpenAI(cap, respBody)
}

// SubmitNonStreamOpenAI 非流式钩子(d) —— OpenAI 原生格式专用。原样存上游响应体。
func SubmitNonStreamOpenAI(c *gin.Context, upstreamRequestID string, respBody []byte) {
	tc := Get()
	if tc == nil {
		return
	}
	cap := getCapture(c)
	if cap == nil || cap.format != formatOpenAI {
		return
	}
	cap.finalizeRequestID(upstreamRequestID)
	tc.SubmitOpenAI(cap, respBody)
}

// SubmitStreamGemini 流式钩子(c) —— Gemini 原生格式专用，原样打包 SSE JSON 事件。
func SubmitStreamGemini(c *gin.Context, upstreamRequestID string) {
	tc := Get()
	if tc == nil {
		return
	}
	cap := getCapture(c)
	if cap == nil || cap.format != formatGemini || len(cap.streamEvents) == 0 {
		return
	}
	respBody := packOpenAIStreamEvents(cap.streamEvents)
	cap.finalizeRequestID(upstreamRequestID)
	tc.SubmitGemini(cap, respBody)
}

// SubmitNonStreamGemini 非流式钩子(d) —— Gemini 原生格式专用。原样存上游响应体。
func SubmitNonStreamGemini(c *gin.Context, upstreamRequestID string, respBody []byte) {
	tc := Get()
	if tc == nil {
		return
	}
	cap := getCapture(c)
	if cap == nil || cap.format != formatGemini {
		return
	}
	cap.finalizeRequestID(upstreamRequestID)
	tc.SubmitGemini(cap, respBody)
}

// packOpenAIStreamEvents 把 OpenAI 流式 SSE 的 data 事件序列原样打包成一个 JSON 对象：
//
//	{"stream":true,"events":[<原始chunk1>,<原始chunk2>,...]}
//
// 不做重组/聚合——"原样存"的语义就是保留完整 delta 序列，供后续按需还原。
func packOpenAIStreamEvents(events []string) []byte {
	var b strings.Builder
	b.WriteString(`{"stream":true,"events":[`)
	first := true
	for _, e := range events {
		e = strings.TrimSpace(e)
		if e == "" || e == "[DONE]" {
			continue
		}
		if !first {
			b.WriteByte(',')
		}
		b.WriteString(e) // 原始 chunk 本身即合法 JSON，直接拼入数组
		first = false
	}
	b.WriteString(`]}`)
	return []byte(b.String())
}
