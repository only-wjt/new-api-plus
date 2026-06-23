package trajectory

// collector.go
// 轨迹采集器：把命中条件的 LLM call 完整 request/response 按 Anthropic 原生 call-level 落盘。
// 移植自 sub2api trajectory_collector.go，适配 new-api：
//   - 包级单例（Init/Get），不再绑定 GatewayService。
//   - 配置走 GetSettings()（common.OptionMap + 5s 缓存）。
//   - logger 走 common.SysLog；marshal 走 common.MarshalNoEscape*（Rule 1，中文可读）。
//
// 设计铁律：完全旁路、异步写盘、判断失败静默返回、绝不阻塞主转发链路。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

// 采集目录环境变量名。采集/打包开关由后台设置控制。
const (
	trajectoryDirEnv     = "TRAJECTORY_DIR" // 输出目录，默认 /data/trajectories
	trajectoryDefaultDir = "/data/trajectories"

	// OpenAI 原生格式采集的独立产物（与 Claude 数据物理隔离，互不污染统计/打包）。
	openaiSessionsSubDir = "sessions_openai"
	openaiManifestFile   = "manifest_openai.json"
	openaiJSONLFile      = "all_calls_openai.jsonl"
)

// 脱敏正则：替换疑似 API key / token，避免 PII 残留（不会误伤 thinking 文本或 base64 signature）。
var trajectorySecretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`sk-ant-[A-Za-z0-9_\-]{10,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`),
}

// tlog 统一日志前缀。
func tlog(format string, args ...any) {
	common.SysLog("[trajectory] " + fmt.Sprintf(format, args...))
}

// marshalNoEscape / marshalNoEscapeIndent 走 common 包装（Rule 1）。
func marshalNoEscape(v interface{}) ([]byte, error)       { return common.MarshalNoEscape(v) }
func marshalNoEscapeIndent(v interface{}) ([]byte, error) { return common.MarshalNoEscapeIndent(v) }

// trajectoryTopRecord 交付格式的顶层结构。
type trajectoryTopRecord struct {
	SessionID      string                 `json:"session_id"`
	RequestID      string                 `json:"request_id"`
	Timestamp      string                 `json:"timestamp"`
	ThinkingEffort string                 `json:"thinking_effort"`
	Request        json.RawMessage        `json:"request"`
	Response       trajectoryResponseWrap `json:"response"`
}

type trajectoryResponseWrap struct {
	ResponseData json.RawMessage `json:"response_data"`
}

// TrajectoryCollector 轨迹采集器，负责异步落盘与 manifest 维护。
type TrajectoryCollector struct {
	dir         string
	enabled     bool
	mu          sync.Mutex // 保护 all_calls.jsonl 追加与 manifest 读改写
	redact      bool
	startedAt   time.Time     // 进程启动（采集器创建）时刻，用于 stats
	packEnabled bool          // 启动时是否开启自动打包（仅用于日志/stats 兜底）
	packMu      sync.Mutex    // 保护 pack_state.json 读改写 / 同 sid 段切分
	writeSem    chan struct{} // 落盘并发信号量：限制同时在飞的 write goroutine 数，防 body 堆积 OOM

	statDropped atomic.Int64 // 因落盘并发超限被丢弃的样本数

	// 运行时统计计数器（atomic，本进程累计；跨重启清零，磁盘累计另从 manifest 读）。
	statEvaluated       atomic.Int64
	statMatched         atomic.Int64
	statSubmitted       atomic.Int64
	statSaved           atomic.Int64
	statSaveFailed      atomic.Int64
	statStreamSaved     atomic.Int64
	statNonStreamSaved  atomic.Int64
	statEndTurnSaved    atomic.Int64
	statToolUseEndSaved atomic.Int64
	statInputTokens     atomic.Int64
	statOutputTokens    atomic.Int64
	statModelOpus46     atomic.Int64
	statModelOpus47     atomic.Int64

	// 响应侧质检拒收计数。
	statRejectedNoSignature        atomic.Int64
	statRejectedBadStopReason      atomic.Int64
	statRejectedRequestBadThinking atomic.Int64

	statSellable atomic.Int64 // 累计打包成功的段数
	lastPackAt   atomic.Int64 // 上次成功打包的 unix 时刻（秒）

	openaiMu        sync.Mutex   // 保护 all_calls_openai.jsonl 追加与 manifest_openai 读改写
	statOpenAISaved atomic.Int64 // OpenAI 原样存成功落盘数
}

var globalCollector *TrajectoryCollector

// Init 在 main 启动流程（option 加载之后）调用一次，构造包级采集器单例。
func Init() {
	dir := strings.TrimSpace(os.Getenv(trajectoryDirEnv))
	if dir == "" {
		dir = trajectoryDefaultDir
	}
	tc := &TrajectoryCollector{
		dir:       dir,
		enabled:   true,
		redact:    true,
		startedAt: time.Now().UTC(),
		writeSem:  make(chan struct{}, trajectoryWriteConcurrency()),
	}
	tc.packEnabled = GetSettings().AutoPackEnabled
	globalCollector = tc
	applyTrajectoryMemLimit()
	tlog("collector ready, output dir=%s", dir)
}

// trajectoryWriteConcurrency 落盘并发上限（在飞 write goroutine 数）。
// 由 TRAJECTORY_WRITE_CONCURRENCY 调整，默认 32。每个 in-flight goroutine 持有 req+resp 两份
// body 拷贝（超长会话各数 MB），不限制则高并发下大量大 body 常驻内存。
func trajectoryWriteConcurrency() int {
	const def = 32
	raw := strings.TrimSpace(os.Getenv("TRAJECTORY_WRITE_CONCURRENCY"))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	if n > 1024 {
		n = 1024
	}
	return n
}

// applyTrajectoryMemLimit 按环境变量 TRAJECTORY_MEM_LIMIT_MB 设置 Go 软内存上限（GOMEMLIMIT），
// 让运行时在接近上限时更积极 GC，兜底防止采集/打包把堆推到极高水位。
// 未设置或非法时不改动（保持默认行为）。若进程已通过 GOMEMLIMIT 环境变量设置则不覆盖。
func applyTrajectoryMemLimit() {
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) != "" {
		return
	}
	raw := strings.TrimSpace(os.Getenv("TRAJECTORY_MEM_LIMIT_MB"))
	if raw == "" {
		return
	}
	mb, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || mb <= 0 {
		return
	}
	limit := mb * 1024 * 1024
	debug.SetMemoryLimit(limit)
	tlog("GOMEMLIMIT set to %d MiB via TRAJECTORY_MEM_LIMIT_MB", mb)
}

// Get 返回采集器单例（未初始化返回 nil）。
func Get() *TrajectoryCollector { return globalCollector }

// Enabled 返回采集器是否开启。
func (tc *TrajectoryCollector) Enabled() bool {
	return tc != nil && tc.enabled
}

// settings 返回当前配置快照（保留 ctx 形参以贴合移植代码，实际走 GetSettings 缓存）。
func (tc *TrajectoryCollector) settings(_ context.Context) Settings {
	return GetSettings()
}

// qualityCheckResponse 落盘级结构性质检。返回空串表示通过。
// 规则：1) stop_reason ∈ {end_turn,tool_use,max_tokens,stop_sequence}；
//  2. 每个 thinking 块都必须 thinking 非空且 signature 非空（有 thinking 块才要求）。
func qualityCheckResponse(responseData []byte) string {
	switch gjson.GetBytes(responseData, "stop_reason").String() {
	case "end_turn", "tool_use", "max_tokens", "stop_sequence":
	default:
		return "bad_stop_reason"
	}
	var badThinking bool
	gjson.GetBytes(responseData, "content").ForEach(func(_, item gjson.Result) bool {
		if item.Get("type").String() != "thinking" {
			return true
		}
		think := strings.TrimSpace(item.Get("thinking").String())
		sig := strings.TrimSpace(item.Get("signature").String())
		if think == "" || sig == "" {
			badThinking = true
			return false
		}
		return true
	})
	if badThinking {
		return "no_signature"
	}
	return ""
}

// qualityCheckRequestMessages 对请求侧 messages 历史里的 thinking 块做同等体检。
func qualityCheckRequestMessages(reqBody []byte) string {
	var bad bool
	gjson.GetBytes(reqBody, "messages").ForEach(func(_, msg gjson.Result) bool {
		msg.Get("content").ForEach(func(_, item gjson.Result) bool {
			if item.Get("type").String() != "thinking" {
				return true
			}
			think := strings.TrimSpace(item.Get("thinking").String())
			sig := strings.TrimSpace(item.Get("signature").String())
			if think == "" || sig == "" {
				bad = true
				return false
			}
			return true
		})
		return !bad
	})
	if bad {
		return "request_bad_thinking"
	}
	return ""
}

// Submit 异步提交一条采集记录。responseData 为完整 Anthropic message body（已解码）。
func (tc *TrajectoryCollector) Submit(cap *trajectoryCapture, responseData []byte) {
	if !tc.Enabled() || cap == nil {
		return
	}
	if len(responseData) == 0 || len(cap.requestBody) == 0 {
		return
	}
	if reason := qualityCheckRequestMessages(cap.requestBody); reason != "" {
		tc.statRejectedRequestBadThinking.Add(1)
		tlog("reject sample: session=%s reason=%s", cap.sessionID, reason)
		return
	}
	if reason := qualityCheckResponse(responseData); reason != "" {
		switch reason {
		case "no_signature":
			tc.statRejectedNoSignature.Add(1)
		case "bad_stop_reason":
			tc.statRejectedBadStopReason.Add(1)
		}
		tlog("reject sample: session=%s reason=%s", cap.sessionID, reason)
		return
	}
	// 落盘并发闸：超限时直接丢弃本样本（旁路系统，丢采集可接受，绝不能拖垮主服务/堆积大 body）。
	// 在拷贝 body 之前抢占，避免过载时白白复制数 MB。
	select {
	case tc.writeSem <- struct{}{}:
		// 取得令牌，继续
	default:
		tc.statDropped.Add(1)
		return
	}

	reqCopy := make([]byte, len(cap.requestBody))
	copy(reqCopy, cap.requestBody)
	respCopy := make([]byte, len(responseData))
	copy(respCopy, responseData)

	rec := &trajectoryTopRecord{
		SessionID:      cap.sessionID,
		RequestID:      cap.requestID,
		Timestamp:      cap.timestamp.UTC().Format("2006-01-02T15:04:05.000Z"),
		ThinkingEffort: strings.ToLower(strings.TrimSpace(cap.thinkingEffort)),
		Request:        json.RawMessage(reqCopy),
		Response:       trajectoryResponseWrap{ResponseData: json.RawMessage(respCopy)},
	}

	tc.statSubmitted.Add(1)
	model := cap.model
	stream := cap.stream
	sid := rec.SessionID

	go func() {
		defer func() {
			<-tc.writeSem // 释放令牌
			if r := recover(); r != nil {
				tlog("panic while writing trajectory: %v", r)
			}
		}()
		if err := tc.write(rec); err != nil {
			tc.statSaveFailed.Add(1)
			tlog("write trajectory failed: session=%s request=%s err=%v", rec.SessionID, rec.RequestID, err)
			return
		}
		tc.recordSaveStats(model, stream, respCopy)

		if tc.settings(context.Background()).AutoPackEnabled && gjson.GetBytes(respCopy, "stop_reason").String() == "end_turn" {
			tc.tryPackSegment(sid)
		}
	}()
}

// SubmitOpenAI 异步提交一条 OpenAI 原生格式采集记录（原样存）。
// 与 Submit 的区别：不做 Anthropic 专用质检（qualityCheckResponse 要求顶层 stop_reason，
// OpenAI 没有会被全拒）、不重组、不触发自动打包；写入独立的 sessions_openai/ 目录。
// 仍复用 writeSem 并发闸 + 异步 goroutine + 脱敏，保证旁路、不阻塞主链路、不堆积大 body。
func (tc *TrajectoryCollector) SubmitOpenAI(cap *trajectoryCapture, responseData []byte) {
	if !tc.Enabled() || cap == nil {
		return
	}
	if len(responseData) == 0 || len(cap.requestBody) == 0 {
		return
	}
	// 极轻校验：响应至少要像个 OpenAI 响应（含 choices）或是我们打包的流式结构（含 events）。
	if !gjson.GetBytes(responseData, "choices").Exists() && !gjson.GetBytes(responseData, "events").Exists() {
		return
	}

	// 落盘并发闸：超限直接丢（旁路系统可接受），在拷贝大 body 前抢占。
	select {
	case tc.writeSem <- struct{}{}:
	default:
		tc.statDropped.Add(1)
		return
	}

	reqCopy := make([]byte, len(cap.requestBody))
	copy(reqCopy, cap.requestBody)
	respCopy := make([]byte, len(responseData))
	copy(respCopy, responseData)

	rec := &trajectoryTopRecord{
		SessionID:      cap.sessionID,
		RequestID:      cap.requestID,
		Timestamp:      cap.timestamp.UTC().Format("2006-01-02T15:04:05.000Z"),
		ThinkingEffort: strings.ToLower(strings.TrimSpace(cap.thinkingEffort)),
		Request:        json.RawMessage(reqCopy),
		Response:       trajectoryResponseWrap{ResponseData: json.RawMessage(respCopy)},
	}

	tc.statSubmitted.Add(1)

	go func() {
		defer func() {
			<-tc.writeSem
			if r := recover(); r != nil {
				tlog("panic while writing openai trajectory: %v", r)
			}
		}()
		if err := tc.writeOpenAI(rec); err != nil {
			tc.statSaveFailed.Add(1)
			tlog("write openai trajectory failed: session=%s request=%s err=%v", rec.SessionID, rec.RequestID, err)
			return
		}
		tc.statOpenAISaved.Add(1)
		tc.statSaved.Add(1)
	}()
}

// writeOpenAI 把一条 OpenAI 记录写盘：sessions_openai/{session}/{ts}__{req}.json
// + 追加 all_calls_openai.jsonl + 更新 manifest_openai.json。与 write 同构但目录/清单独立。
func (tc *TrajectoryCollector) writeOpenAI(rec *trajectoryTopRecord) error {
	pretty, err := marshalNoEscapeIndent(rec)
	if err != nil {
		return fmt.Errorf("marshal pretty: %w", err)
	}
	compact, err := marshalNoEscape(rec)
	if err != nil {
		return fmt.Errorf("marshal compact: %w", err)
	}
	if tc.redact {
		pretty = tc.redactSecrets(pretty)
		compact = tc.redactSecrets(compact)
	}

	tsFile := strings.NewReplacer(":", "-", ".", "-").Replace(rec.Timestamp)
	sessionDir := filepath.Join(tc.dir, openaiSessionsSubDir, sanitizePathSegment(rec.SessionID))
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		return fmt.Errorf("mkdir session dir: %w", err)
	}
	callFileName := fmt.Sprintf("%s__%s.json", tsFile, sanitizePathSegment(rec.RequestID))
	callPath := filepath.Join(sessionDir, callFileName)
	if err := os.WriteFile(callPath, pretty, 0o644); err != nil {
		return fmt.Errorf("write call file: %w", err)
	}

	tc.openaiMu.Lock()
	defer tc.openaiMu.Unlock()

	if err := tc.appendJSONLOpenAI(compact); err != nil {
		return fmt.Errorf("append jsonl: %w", err)
	}

	relCallPath := filepath.ToSlash(filepath.Join(openaiSessionsSubDir, sanitizePathSegment(rec.SessionID), callFileName))
	sum := sha256.Sum256(compact)
	if err := tc.updateManifestOpenAI(rec, relCallPath, hex.EncodeToString(sum[:])); err != nil {
		return fmt.Errorf("update manifest: %w", err)
	}
	return nil
}

// appendJSONLOpenAI 向 all_calls_openai.jsonl 追加一行紧凑 JSON。
func (tc *TrajectoryCollector) appendJSONLOpenAI(compact []byte) error {
	path := filepath.Join(tc.dir, openaiJSONLFile)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	line := append(append([]byte{}, compact...), '\n')
	_, err = f.Write(line)
	return err
}

// updateManifestOpenAI 读-改-写 manifest_openai.json，追加本条记录并刷新统计。
func (tc *TrajectoryCollector) updateManifestOpenAI(rec *trajectoryTopRecord, relCallPath, sha string) error {
	path := filepath.Join(tc.dir, openaiManifestFile)
	mf := &manifestFile{
		BatchID:   "trajectories_openai",
		Format:    "OpenAI native chat/completions raw request/response",
		JSONLRule: "one line = one LLM call",
	}
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		_ = common.Unmarshal(data, mf)
	}
	mf.sessionSet = make(map[string]struct{}, len(mf.Sessions))
	for _, s := range mf.Sessions {
		mf.sessionSet[s] = struct{}{}
	}

	for _, r := range mf.Records {
		if r.RequestID == rec.RequestID {
			return nil
		}
	}

	mf.Records = append(mf.Records, manifestRecord{
		SessionID:         rec.SessionID,
		RequestID:         rec.RequestID,
		Timestamp:         rec.Timestamp,
		CallFile:          relCallPath,
		SHA256CompactJSON: sha,
	})
	if _, ok := mf.sessionSet[rec.SessionID]; !ok {
		mf.sessionSet[rec.SessionID] = struct{}{}
		mf.Sessions = append(mf.Sessions, rec.SessionID)
	}
	mf.SessionCount = len(mf.Sessions)
	mf.CallCount = len(mf.Records)
	mf.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")

	out, err := marshalNoEscapeIndent(mf)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// recordSaveStats 在一条记录成功落盘后更新运行时统计。
func (tc *TrajectoryCollector) recordSaveStats(model string, stream bool, responseData []byte) {
	tc.statSaved.Add(1)
	if stream {
		tc.statStreamSaved.Add(1)
	} else {
		tc.statNonStreamSaved.Add(1)
	}
	switch gjson.GetBytes(responseData, "stop_reason").String() {
	case "end_turn":
		tc.statEndTurnSaved.Add(1)
	case "tool_use":
		tc.statToolUseEndSaved.Add(1)
	}
	tc.statInputTokens.Add(gjson.GetBytes(responseData, "usage.input_tokens").Int())
	tc.statOutputTokens.Add(gjson.GetBytes(responseData, "usage.output_tokens").Int())
	lower := strings.ToLower(model)
	switch {
	case strings.Contains(lower, "opus-4-6"):
		tc.statModelOpus46.Add(1)
	case strings.Contains(lower, "opus-4-7"):
		tc.statModelOpus47.Add(1)
	}
}

// write 把一条记录写盘：sessions/{session}/{ts}__{req}.json + 追加 all_calls.jsonl + 更新 manifest.json。
func (tc *TrajectoryCollector) write(rec *trajectoryTopRecord) error {
	pretty, err := marshalNoEscapeIndent(rec)
	if err != nil {
		return fmt.Errorf("marshal pretty: %w", err)
	}
	compact, err := marshalNoEscape(rec)
	if err != nil {
		return fmt.Errorf("marshal compact: %w", err)
	}
	if tc.redact {
		pretty = tc.redactSecrets(pretty)
		compact = tc.redactSecrets(compact)
	}

	tsFile := strings.NewReplacer(":", "-", ".", "-").Replace(rec.Timestamp)
	sessionDir := filepath.Join(tc.dir, "sessions", sanitizePathSegment(rec.SessionID))
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		return fmt.Errorf("mkdir session dir: %w", err)
	}
	callFileName := fmt.Sprintf("%s__%s.json", tsFile, sanitizePathSegment(rec.RequestID))
	callPath := filepath.Join(sessionDir, callFileName)
	if err := os.WriteFile(callPath, pretty, 0o644); err != nil {
		return fmt.Errorf("write call file: %w", err)
	}

	tc.mu.Lock()
	defer tc.mu.Unlock()

	if err := tc.appendJSONL(compact); err != nil {
		return fmt.Errorf("append jsonl: %w", err)
	}

	relCallPath := filepath.ToSlash(filepath.Join("sessions", sanitizePathSegment(rec.SessionID), callFileName))
	sum := sha256.Sum256(compact)
	if err := tc.updateManifest(rec, relCallPath, hex.EncodeToString(sum[:])); err != nil {
		return fmt.Errorf("update manifest: %w", err)
	}
	return nil
}

// appendJSONL 向 all_calls.jsonl 追加一行紧凑 JSON。
func (tc *TrajectoryCollector) appendJSONL(compact []byte) error {
	path := filepath.Join(tc.dir, "all_calls.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	line := append(append([]byte{}, compact...), '\n')
	_, err = f.Write(line)
	return err
}

// manifestFile manifest.json 的结构。
type manifestFile struct {
	BatchID      string              `json:"batch_id"`
	UpdatedAt    string              `json:"updated_at"`
	Format       string              `json:"format"`
	JSONLRule    string              `json:"jsonl_rule"`
	SessionCount int                 `json:"session_count"`
	CallCount    int                 `json:"call_count"`
	Sessions     []string            `json:"sessions"`
	Records      []manifestRecord    `json:"records"`
	sessionSet   map[string]struct{} `json:"-"`
}

type manifestRecord struct {
	SessionID         string `json:"session_id"`
	RequestID         string `json:"request_id"`
	Timestamp         string `json:"timestamp"`
	CallFile          string `json:"call_file"`
	SHA256CompactJSON string `json:"sha256_compact_json"`
}

// updateManifest 读-改-写 manifest.json，追加本条记录并刷新统计。
func (tc *TrajectoryCollector) updateManifest(rec *trajectoryTopRecord, relCallPath, sha string) error {
	path := filepath.Join(tc.dir, "manifest.json")
	mf := &manifestFile{
		BatchID:   "trajectories",
		Format:    "Anthropic native API call-level raw request/response",
		JSONLRule: "one line = one LLM call",
	}
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		_ = common.Unmarshal(data, mf)
	}
	mf.sessionSet = make(map[string]struct{}, len(mf.Sessions))
	for _, s := range mf.Sessions {
		mf.sessionSet[s] = struct{}{}
	}

	for _, r := range mf.Records {
		if r.RequestID == rec.RequestID {
			return nil
		}
	}

	mf.Records = append(mf.Records, manifestRecord{
		SessionID:         rec.SessionID,
		RequestID:         rec.RequestID,
		Timestamp:         rec.Timestamp,
		CallFile:          relCallPath,
		SHA256CompactJSON: sha,
	})
	if _, ok := mf.sessionSet[rec.SessionID]; !ok {
		mf.sessionSet[rec.SessionID] = struct{}{}
		mf.Sessions = append(mf.Sessions, rec.SessionID)
	}
	mf.SessionCount = len(mf.Sessions)
	mf.CallCount = len(mf.Records)
	mf.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")

	out, err := marshalNoEscapeIndent(mf)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// redactSecrets 替换疑似密钥的子串为占位符。
func (tc *TrajectoryCollector) redactSecrets(data []byte) []byte {
	for _, re := range trajectorySecretPatterns {
		data = re.ReplaceAll(data, []byte("[REDACTED_SECRET]"))
	}
	return data
}

// sanitizePathSegment 清洗路径片段，防止目录穿越。
func sanitizePathSegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unknown"
	}
	replacer := strings.NewReplacer("/", "_", "\\", "_", "..", "_", ":", "_", "\x00", "")
	return replacer.Replace(s)
}

// =============================================================================
// SSE → Anthropic message 重组
// =============================================================================

// reassembleAnthropicMessage 把流式 SSE 的 data 事件序列重组为完整的 Anthropic message body。
func reassembleAnthropicMessage(events []string) ([]byte, error) {
	var message map[string]any
	partialJSON := make(map[int]*strings.Builder)

	for _, raw := range events {
		var ev map[string]any
		if err := common.UnmarshalJsonStr(raw, &ev); err != nil {
			continue
		}
		evType, _ := ev["type"].(string)
		switch evType {
		case "message_start":
			if msg, ok := ev["message"].(map[string]any); ok {
				message = msg
				if _, ok := message["content"]; !ok {
					message["content"] = []any{}
				}
			}

		case "content_block_start":
			if message == nil {
				continue
			}
			idx := toInt(ev["index"])
			block, _ := ev["content_block"].(map[string]any)
			if block == nil {
				block = map[string]any{}
			}
			ensureContentLen(message, idx+1)
			content := message["content"].([]any)
			content[idx] = block
			message["content"] = content
			if bt, _ := block["type"].(string); bt == "tool_use" {
				partialJSON[idx] = &strings.Builder{}
			}

		case "content_block_delta":
			if message == nil {
				continue
			}
			idx := toInt(ev["index"])
			delta, _ := ev["delta"].(map[string]any)
			if delta == nil {
				continue
			}
			content, ok := message["content"].([]any)
			if !ok || idx < 0 || idx >= len(content) {
				continue
			}
			block, _ := content[idx].(map[string]any)
			if block == nil {
				continue
			}
			switch dt, _ := delta["type"].(string); dt {
			case "text_delta":
				block["text"] = asString(block["text"]) + asString(delta["text"])
			case "thinking_delta":
				block["thinking"] = asString(block["thinking"]) + asString(delta["thinking"])
			case "signature_delta":
				block["signature"] = asString(block["signature"]) + asString(delta["signature"])
			case "input_json_delta":
				if b := partialJSON[idx]; b != nil {
					b.WriteString(asString(delta["partial_json"]))
				}
			}

		case "content_block_stop":
			if message == nil {
				continue
			}
			idx := toInt(ev["index"])
			content, ok := message["content"].([]any)
			if !ok || idx < 0 || idx >= len(content) {
				continue
			}
			block, _ := content[idx].(map[string]any)
			if block == nil {
				continue
			}
			if b := partialJSON[idx]; b != nil {
				jsonStr := strings.TrimSpace(b.String())
				if jsonStr == "" {
					block["input"] = map[string]any{}
				} else {
					var input any
					if err := common.UnmarshalJsonStr(jsonStr, &input); err == nil {
						block["input"] = input
					} else {
						block["input"] = map[string]any{}
					}
				}
			}

		case "message_delta":
			if message == nil {
				continue
			}
			if delta, ok := ev["delta"].(map[string]any); ok {
				if sr, exists := delta["stop_reason"]; exists {
					message["stop_reason"] = sr
				}
				if ss, exists := delta["stop_sequence"]; exists {
					message["stop_sequence"] = ss
				}
			}
			if u, ok := ev["usage"].(map[string]any); ok {
				mergeUsageInto(message, u)
			}

		case "message_stop":
		}
	}

	if message == nil {
		return nil, fmt.Errorf("no message_start event in stream")
	}
	return common.Marshal(message)
}

// ensureContentLen 确保 message.content 至少有 n 个元素，不足补空对象。
func ensureContentLen(message map[string]any, n int) {
	content, ok := message["content"].([]any)
	if !ok {
		content = []any{}
	}
	for len(content) < n {
		content = append(content, map[string]any{})
	}
	message["content"] = content
}

// mergeUsageInto 把 delta usage 合并到 message.usage（覆盖同名字段）。
func mergeUsageInto(message map[string]any, delta map[string]any) {
	usage, ok := message["usage"].(map[string]any)
	if !ok {
		usage = map[string]any{}
	}
	for k, v := range delta {
		usage[k] = v
	}
	message["usage"] = usage
}

// toInt 把 any（通常 float64）转为 int。
func toInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	return 0
}

// asString 把 any 安全转为 string（非 string 返回空）。
func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// newLocalRequestID 生成本地 request_id（上游未返回 x-request-id 时使用）。
func newLocalRequestID() string {
	return "req_local_" + uuid.NewString()
}

// TrajectoryStats 采集统计快照，供 admin 接口返回 JSON。
type TrajectoryStats struct {
	Enabled   bool   `json:"enabled"`
	Dir       string `json:"dir"`
	StartedAt string `json:"started_at"`
	UptimeSec int64  `json:"uptime_sec"`

	Evaluated      int64 `json:"evaluated"`
	Matched        int64 `json:"matched"`
	Submitted      int64 `json:"submitted"`
	Saved          int64 `json:"saved"`
	SaveFailed     int64 `json:"save_failed"`
	Dropped        int64 `json:"dropped"`
	StreamSaved    int64 `json:"stream_saved"`
	NonStreamSaved int64 `json:"non_stream_saved"`

	OpenAISaved         int64 `json:"openai_saved"`           // 本进程 OpenAI 原样存落盘数
	OpenAIDiskSessions  int   `json:"openai_disk_sessions"`   // sessions_openai 累计 session 数
	OpenAIDiskCallCount int   `json:"openai_disk_call_count"` // sessions_openai 累计 call 数

	EndTurnSaved int64 `json:"end_turn_saved"`
	ToolUseEnd   int64 `json:"tool_use_end_saved"`

	RejectedNoSignature        int64   `json:"rejected_no_signature"`
	RejectedBadStopReason      int64   `json:"rejected_bad_stop_reason"`
	RejectedRequestBadThinking int64   `json:"rejected_request_bad_thinking"`
	RejectedTotal              int64   `json:"rejected_total"`
	RejectRate                 float64 `json:"reject_rate"`

	TotalInputTokens  int64 `json:"total_input_tokens"`
	TotalOutputTokens int64 `json:"total_output_tokens"`

	ModelOpus46 int64 `json:"model_opus_4_6_saved"`
	ModelOpus47 int64 `json:"model_opus_4_7_saved"`

	MatchRate   float64 `json:"match_rate"`
	SaveRate    float64 `json:"save_rate"`
	EndTurnRate float64 `json:"end_turn_rate"`

	DiskSessionCount int `json:"disk_session_count"`
	DiskCallCount    int `json:"disk_call_count"`

	PackEnabled      bool   `json:"pack_enabled"`
	SellableDir      string `json:"sellable_dir"`
	SellableCount    int    `json:"sellable_count"`
	UnqualifiedCount int    `json:"unqualified_count"`
	PendingCount     int    `json:"pending_count"`
	LastPackAt       string `json:"last_pack_at"`
}

// ratio 安全除法，分母为 0 返回 0，结果保留 4 位小数。
func ratio(num, den int64) float64 {
	if den <= 0 {
		return 0
	}
	r := float64(num) / float64(den)
	return float64(int64(r*10000+0.5)) / 10000
}

// Stats 返回当前采集统计快照（运行时计数 + 磁盘累计）。
func (tc *TrajectoryCollector) Stats() TrajectoryStats {
	if tc == nil {
		return TrajectoryStats{Enabled: false}
	}
	saved := tc.statSaved.Load()
	st := TrajectoryStats{
		Enabled:                    tc.enabled,
		Dir:                        tc.dir,
		StartedAt:                  tc.startedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UptimeSec:                  int64(time.Since(tc.startedAt).Seconds()),
		Evaluated:                  tc.statEvaluated.Load(),
		Matched:                    tc.statMatched.Load(),
		Submitted:                  tc.statSubmitted.Load(),
		Saved:                      saved,
		SaveFailed:                 tc.statSaveFailed.Load(),
		Dropped:                    tc.statDropped.Load(),
		StreamSaved:                tc.statStreamSaved.Load(),
		NonStreamSaved:             tc.statNonStreamSaved.Load(),
		EndTurnSaved:               tc.statEndTurnSaved.Load(),
		ToolUseEnd:                 tc.statToolUseEndSaved.Load(),
		RejectedNoSignature:        tc.statRejectedNoSignature.Load(),
		RejectedBadStopReason:      tc.statRejectedBadStopReason.Load(),
		RejectedRequestBadThinking: tc.statRejectedRequestBadThinking.Load(),
		TotalInputTokens:           tc.statInputTokens.Load(),
		TotalOutputTokens:          tc.statOutputTokens.Load(),
		ModelOpus46:                tc.statModelOpus46.Load(),
		ModelOpus47:                tc.statModelOpus47.Load(),
	}
	st.RejectedTotal = st.RejectedNoSignature + st.RejectedBadStopReason + st.RejectedRequestBadThinking
	st.MatchRate = ratio(st.Matched, st.Evaluated)
	st.SaveRate = ratio(st.Saved, st.Submitted)
	st.EndTurnRate = ratio(st.EndTurnSaved, saved)
	st.RejectRate = ratio(st.RejectedTotal, st.Matched)

	st.OpenAISaved = tc.statOpenAISaved.Load()

	sessions, calls := tc.readManifestCounts()
	st.DiskSessionCount = sessions
	st.DiskCallCount = calls

	oaiSessions, oaiCalls := tc.readManifestCountsAt(openaiManifestFile)
	st.OpenAIDiskSessions = oaiSessions
	st.OpenAIDiskCallCount = oaiCalls

	runtimeSettings := tc.settings(context.Background())
	st.Enabled = runtimeSettings.Enabled
	st.PackEnabled = runtimeSettings.AutoPackEnabled
	st.SellableDir = filepath.Join(tc.dir, sellableSubDir)
	sellable, unqualified, pending, lastPackAt := tc.packStatsSnapshot()
	st.SellableCount = sellable
	st.UnqualifiedCount = unqualified
	st.PendingCount = pending
	st.LastPackAt = lastPackAt
	return st
}

// readManifestCounts 从 manifest.json 读取累计 session / call 数量。
func (tc *TrajectoryCollector) readManifestCounts() (int, int) {
	return tc.readManifestCountsAt("manifest.json")
}

// readManifestCountsAt 从指定清单文件读取累计 session / call 数量（兼容 OpenAI 独立清单）。
func (tc *TrajectoryCollector) readManifestCountsAt(name string) (int, int) {
	path := filepath.Join(tc.dir, name)
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return 0, 0
	}
	var mf manifestFile
	if err := common.Unmarshal(data, &mf); err != nil {
		return 0, 0
	}
	return mf.SessionCount, mf.CallCount
}
