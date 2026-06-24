package trajectory

// packer.go
// 轨迹打包器（v2，段语义 + 即时打包）：客户1 交付（opus-4-6、call 级分段 zip）。
// 移植自 sub2api trajectory_packer.go：collector 每次落盘 call 后看 stop_reason==end_turn
// 立即调 tryPackSegment，把 [NextStartCall .. 当前最后一个 call] 窗口判定并打包。
// 段不合格不打包、不永久判死，等下个 end_turn 用更长窗口再判（方案 A）。

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/tidwall/gjson"
)

const packStateFile = "pack_state.json"

// validator 阈值（normal 档）。
var (
	packMinAssistantTurns = 5
	packMaxToolErrorRate  = 0.25
)

// 客户1 专属模型过滤：只打 opus-4-6 的段（与全局采集列表解耦）。
var trajectoryCallLevelModelMarkers = []string{"opus-4-6"}

// packMaxWindowCalls 自动打包单个待判窗口的硬上限（call 数）。
// 防止超长会话（Claude Code 每个 call 内嵌完整历史，磁盘 ~O(N²)）反复全量读入内存导致 OOM。
// 超过则跳过该 session 的自动打包并标记 Skip，留待管理员手动导出。
const packMaxWindowCalls = 200

// packState pack_state.json 的结构。
type packState struct {
	UpdatedAt string                      `json:"updated_at"`
	Sessions  map[string]packSessionState `json:"sessions"`
}

type packSessionState struct {
	PackedSegments []packedSegment `json:"packed_segments,omitempty"`
	NextStartCall  int             `json:"next_start_call"`
	LastCheckedAt  string          `json:"last_checked_at,omitempty"`

	// Skip：该 session 已被永久跳过自动打包（非目标模型/effort 或窗口超限），
	// 后续 tryPackSegment 命中即 return，不再读盘解析。SkipReason 记录原因。
	Skip       bool   `json:"skip,omitempty"`
	SkipReason string `json:"skip_reason,omitempty"`

	// v1 兼容字段（仅迁移期使用）
	Status    string `json:"status,omitempty"`
	Reason    string `json:"reason,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
	ZipFile   string `json:"zip_file,omitempty"`
	CallCount int    `json:"call_count,omitempty"`
}

type packedSegment struct {
	SeqNo     int    `json:"seq_no"`
	StartCall int    `json:"start_call"`
	EndCall   int    `json:"end_call"`
	ZipFile   string `json:"zip_file"`
	PackedAt  string `json:"packed_at"`
	CallCount int    `json:"call_count"`
}

// tryPackSegment 在 stop_reason==end_turn 的 call 落盘成功后调用。持有 packMu。
func (tc *TrajectoryCollector) tryPackSegment(sid string) {
	if tc == nil || !tc.settings(context.Background()).AutoPackEnabled || strings.TrimSpace(sid) == "" {
		return
	}

	tc.packMu.Lock()
	defer tc.packMu.Unlock()

	sessionDir := filepath.Join(tc.dir, "sessions", sanitizePathSegment(sid))
	files := tc.listSessionCallFiles(sessionDir)
	if len(files) == 0 {
		return
	}

	state := tc.loadPackStateLocked()
	ss := tc.ensureSessionStateLocked(state, sid, len(files))

	// 快速路径 0：已永久跳过的 session，直接 return，不读盘。
	// 消灭日志里满屏 "effort 不在允许集 (will retry...)" 的反复全量重读（OOM 主因）。
	if ss.Skip {
		return
	}

	startIdx := ss.NextStartCall
	endIdx := len(files) - 1
	if startIdx > endIdx {
		return
	}

	// 快速路径 1：窗口超硬上限 → 跳过该 session 自动打包。
	// 仅靠文件计数判断，不读任何文件内容，确保超长会话第一次就被拦在重读之前（OOM 主防线）。
	windowLen := endIdx - startIdx + 1
	if windowLen > packMaxWindowCalls {
		ss.Skip = true
		ss.SkipReason = fmt.Sprintf("window_too_large(%d>%d)", windowLen, packMaxWindowCalls)
		ss.LastCheckedAt = time.Now().UTC().Format(time.RFC3339)
		state.Sessions[sid] = ss
		state.UpdatedAt = ss.LastCheckedAt
		tc.savePackStateLocked(state)
		tlog("session skipped for auto-pack: session=%s window=[%d,%d] len=%d exceeds cap=%d (use manual export)",
			sid, startIdx, endIdx, windowLen, packMaxWindowCalls)
		return
	}

	lastFile := files[endIdx]

	// 快速路径 2：只读「最后一个 call」探测末轮是否 end_turn + 模型/effort 是否目标。
	// 这一步只读 1 个文件，避免对非目标 session 做整窗口 O(N²) 全量读取。
	lastCallData, err := os.ReadFile(lastFile)
	if err != nil || !gjson.ValidBytes(lastCallData) {
		return
	}
	if gjson.GetBytes(lastCallData, "response.response_data.stop_reason").String() != "end_turn" {
		return
	}

	// 模型/effort 预判：非 opus-4-6 或 effort 不在白名单 → 永久跳过该 session。
	if reason := tc.quickPackEligibility(lastCallData); reason != "" {
		ss.Skip = true
		ss.SkipReason = reason
		ss.LastCheckedAt = time.Now().UTC().Format(time.RFC3339)
		state.Sessions[sid] = ss
		state.UpdatedAt = ss.LastCheckedAt
		tc.savePackStateLocked(state)
		tlog("session skipped for auto-pack: session=%s reason=%s (won't retry)", sid, reason)
		return
	}

	// ---- 到这里才做较重的整窗口读取（已限定目标模型 + 窗口受控）----
	segmentFiles := files[startIdx : endIdx+1]
	calls, parsed := tc.parseSegmentCalls(segmentFiles)
	if len(calls) == 0 {
		return
	}
	ok, reason := tc.validateSegment(calls)
	now := time.Now()
	ss.LastCheckedAt = now.UTC().Format(time.RFC3339)
	if !ok {
		state.Sessions[sid] = ss
		state.UpdatedAt = ss.LastCheckedAt
		tc.savePackStateLocked(state)
		tlog("segment unqualified: session=%s window=[%d,%d] reason=%s (will retry on next end_turn)",
			sid, startIdx, endIdx, reason)
		return
	}

	seqNo := len(ss.PackedSegments) + 1
	zipFile, perr := tc.packSegment(sid, seqNo, parsed)
	if perr != nil {
		tlog("pack segment failed: session=%s seq=%d window=[%d,%d] err=%v",
			sid, seqNo, startIdx, endIdx, perr)
		return
	}

	ss.PackedSegments = append(ss.PackedSegments, packedSegment{
		SeqNo:     seqNo,
		StartCall: startIdx,
		EndCall:   endIdx,
		ZipFile:   filepath.Base(zipFile),
		PackedAt:  now.UTC().Format(time.RFC3339),
		CallCount: endIdx - startIdx + 1,
	})
	ss.NextStartCall = endIdx + 1
	state.Sessions[sid] = ss
	state.UpdatedAt = ss.LastCheckedAt
	tc.savePackStateLocked(state)

	tc.statSellable.Add(1)
	tc.lastPackAt.Store(now.Unix())
	tlog("segment packed (sellable): session=%s seq=%d window=[%d,%d] calls=%d zip=%s",
		sid, seqNo, startIdx, endIdx, endIdx-startIdx+1, filepath.Base(zipFile))
}

// quickPackEligibility 仅用最后一个 call 的数据快速判断该 session 是否值得自动打包。
// 返回空串=值得继续；非空=跳过原因（非目标模型 / effort 不在白名单）。
// 只解析单文件的两个标量字段，开销极小。
func (tc *TrajectoryCollector) quickPackEligibility(lastCallData []byte) string {
	model := strings.ToLower(gjson.GetBytes(lastCallData, "request.model").String())
	matchedModel := false
	for _, m := range trajectoryCallLevelModelMarkers {
		m = strings.ToLower(strings.TrimSpace(m))
		if m != "" && strings.Contains(model, m) {
			matchedModel = true
			break
		}
	}
	if !matchedModel {
		return "model_not_target"
	}

	effort := normalizeThinkingEffort(gjson.GetBytes(lastCallData, "thinking_effort").String(), []byte(gjson.GetBytes(lastCallData, "request").Raw))
	for _, allowed := range tc.settings(context.Background()).AllowedEfforts {
		if effort == strings.ToLower(strings.TrimSpace(allowed)) {
			return ""
		}
	}
	return "effort_not_allowed"
}

// listSessionCallFiles 列出 session 目录下所有 *.json，按文件名（时间戳）排序。
func (tc *TrajectoryCollector) listSessionCallFiles(sessionDir string) []string {
	files, _ := filepath.Glob(filepath.Join(sessionDir, "*.json"))
	sort.Strings(files)
	return files
}

// parseSegmentCalls 读取并解析段内 call 文件。
func (tc *TrajectoryCollector) parseSegmentCalls(files []string) ([]gjson.Result, []packCallEntry) {
	calls := make([]gjson.Result, 0, len(files))
	entries := make([]packCallEntry, 0, len(files))
	for _, fp := range files {
		data, err := os.ReadFile(fp)
		if err != nil {
			continue
		}
		if !gjson.ValidBytes(data) {
			continue
		}
		var compactBuf bytes.Buffer
		if err := json.Compact(&compactBuf, data); err != nil {
			continue
		}
		compact := compactBuf.Bytes()
		sum := sha256.Sum256(compact)
		root := gjson.ParseBytes(data)
		calls = append(calls, root)
		fileName := sanitizePathSegment(filepath.Base(fp))
		entries = append(entries, packCallEntry{
			fileName:    fileName,
			sessionID:   root.Get("session_id").String(),
			requestID:   root.Get("request_id").String(),
			timestamp:   root.Get("timestamp").String(),
			model:       root.Get("request.model").String(),
			effort:      root.Get("thinking_effort").String(),
			prettyBytes: data,
			compactJSON: append([]byte{}, compact...),
			sha256Hex:   hex.EncodeToString(sum[:]),
		})
	}
	return calls, entries
}

// ensureSessionStateLocked 取/创建 sid 的 state，并按需做 v1→v2 迁移。持有 packMu。
func (tc *TrajectoryCollector) ensureSessionStateLocked(state *packState, sid string, totalCalls int) packSessionState {
	ss, exists := state.Sessions[sid]
	if !exists {
		ss = packSessionState{PackedSegments: []packedSegment{}, NextStartCall: 0}
		state.Sessions[sid] = ss
		return ss
	}
	migrated := false
	if ss.PackedSegments == nil {
		if ss.Status == "qualified" && ss.CallCount > 0 {
			ss.NextStartCall = ss.CallCount
		}
		ss.PackedSegments = []packedSegment{}
		ss.Status = ""
		ss.Reason = ""
		ss.CheckedAt = ""
		ss.ZipFile = ""
		ss.CallCount = 0
		migrated = true
	}
	if ss.NextStartCall > totalCalls {
		ss.NextStartCall = totalCalls
		migrated = true
	}
	if migrated {
		state.Sessions[sid] = ss
	}
	return ss
}

// nonEmptyField 判断一个 gjson 字段是否存在且非空。
func nonEmptyField(r gjson.Result) bool {
	if !r.Exists() {
		return false
	}
	if r.Type == gjson.Null {
		return false
	}
	if r.Type == gjson.String {
		return strings.TrimSpace(r.String()) != ""
	}
	raw := strings.TrimSpace(r.Raw)
	return raw != "" && raw != "[]" && raw != "{}" && raw != "null"
}

// iterContentBlocks 遍历一条 message 的 content（array 才逐 block 回调）。
func iterContentBlocks(content gjson.Result, fn func(block gjson.Result)) {
	if content.IsArray() {
		for _, b := range content.Array() {
			fn(b)
		}
	}
}

// validateSegment 对一个段跑 normal 档质检。
func (tc *TrajectoryCollector) validateSegment(calls []gjson.Result) (bool, string) {
	if len(calls) == 0 {
		return false, "段为空"
	}

	var longest gjson.Result
	maxLen := -1
	for _, c := range calls {
		n := len(c.Get("request.messages").Array())
		if n > maxLen {
			maxLen = n
			longest = c
		}
	}

	req := longest.Get("request")
	resp := longest.Get("response.response_data")

	effort := normalizeThinkingEffort(longest.Get("thinking_effort").String(), []byte(req.Raw))
	settings := tc.settings(context.Background())
	matchedEffort := false
	for _, allowed := range settings.AllowedEfforts {
		if effort == strings.ToLower(strings.TrimSpace(allowed)) {
			matchedEffort = true
			break
		}
	}
	if !matchedEffort {
		return false, fmt.Sprintf("effort=%s 不在允许集", effort)
	}
	model := req.Get("model").String()
	modelLower := strings.ToLower(model)
	matchedModel := false
	for _, m := range trajectoryCallLevelModelMarkers {
		m = strings.ToLower(strings.TrimSpace(m))
		if m != "" && strings.Contains(modelLower, m) {
			matchedModel = true
			break
		}
	}
	if !matchedModel {
		return false, fmt.Sprintf("model=%s 不是客户1目标模型(opus-4-6)", model)
	}
	if !nonEmptyField(req.Get("system")) {
		return false, "system 为空"
	}
	tools := req.Get("tools")
	if !tools.IsArray() || len(tools.Array()) == 0 {
		return false, "tools 缺失"
	}
	msgs := req.Get("messages").Array()
	if len(msgs) == 0 || msgs[0].Get("role").String() != "user" {
		return false, "messages[0] 不是 user"
	}

	asstContents := make([]gjson.Result, 0, len(msgs))
	for _, m := range msgs {
		if m.Get("role").String() == "assistant" {
			asstContents = append(asstContents, m.Get("content"))
		}
	}
	asstContents = append(asstContents, resp.Get("content"))
	nAsst := len(asstContents)
	if nAsst < packMinAssistantTurns {
		return false, fmt.Sprintf("assistant 轮数 %d < %d", nAsst, packMinAssistantTurns)
	}

	stop := resp.Get("stop_reason").String()
	if stop != "end_turn" {
		return false, fmt.Sprintf("末轮 stop_reason=%s(必须 end_turn)", stop)
	}
	hasText := false
	iterContentBlocks(resp.Get("content"), func(b gjson.Result) {
		if b.Get("type").String() == "text" && strings.TrimSpace(b.Get("text").String()) != "" {
			hasText = true
		}
	})
	if !hasText {
		return false, "末轮无非空 text 总结"
	}

	toolNames := make(map[string]struct{}, len(tools.Array()))
	for _, t := range tools.Array() {
		toolNames[t.Get("name").String()] = struct{}{}
	}
	hasThinking := false
	badTool := ""
	for _, cont := range asstContents {
		iterContentBlocks(cont, func(b gjson.Result) {
			switch b.Get("type").String() {
			case "thinking":
				if strings.TrimSpace(b.Get("thinking").String()) != "" {
					hasThinking = true
				}
			case "tool_use":
				if _, ok := toolNames[b.Get("name").String()]; !ok {
					badTool = b.Get("name").String()
				}
			}
		})
	}
	if !hasThinking {
		return false, "全程无非空 thinking"
	}
	if badTool != "" {
		return false, fmt.Sprintf("tool_use %s 未命中 schema", badTool)
	}

	nRes, nErr := 0, 0
	countToolResults := func(cont gjson.Result) {
		iterContentBlocks(cont, func(b gjson.Result) {
			if b.Get("type").String() == "tool_result" {
				nRes++
				if b.Get("is_error").Bool() {
					nErr++
				}
			}
		})
	}
	for _, m := range msgs {
		countToolResults(m.Get("content"))
	}
	countToolResults(resp.Get("content"))
	if nRes > 0 && float64(nErr)/float64(nRes) >= packMaxToolErrorRate {
		return false, fmt.Sprintf("tool error 率 %d/%d ≥25%%", nErr, nRes)
	}

	return true, ""
}

// packCallEntry 打包时从单个 call 文件提取的索引信息。
type packCallEntry struct {
	fileName    string
	sessionID   string
	requestID   string
	timestamp   string
	model       string
	effort      string
	prettyBytes []byte
	compactJSON []byte
	sha256Hex   string
}

// packBatchManifest 打包 zip 内 manifest.json 的结构。
type packBatchManifest struct {
	BatchID      string               `json:"batch_id"`
	UpdatedAt    string               `json:"updated_at"`
	Format       string               `json:"format"`
	JSONLRule    string               `json:"jsonl_rule"`
	SessionCount int                  `json:"session_count"`
	CallCount    int                  `json:"call_count"`
	Sessions     []string             `json:"sessions"`
	Records      []packManifestRecord `json:"records"`
}

type packManifestRecord struct {
	SourceFile        string `json:"source_file"`
	SessionID         string `json:"session_id"`
	RequestID         string `json:"request_id"`
	Timestamp         string `json:"timestamp"`
	CallFile          string `json:"call_file"`
	SHA256CompactJSON string `json:"sha256_compact_json"`
}

// packSegment 把段内 calls 打成 by-model/claude-opus-4-6/{sid}__{seqNo:03d}.zip（原子写）。
func (tc *TrajectoryCollector) packSegment(sid string, seqNo int, entries []packCallEntry) (string, error) {
	if len(entries) == 0 {
		return "", fmt.Errorf("empty segment for session %s seq=%d", sid, seqNo)
	}
	opus46OutputDir := modelDir(tc.dir, modelDirOpus46)
	if err := os.MkdirAll(opus46OutputDir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir opus-4-6 output: %w", err)
	}

	sanitizedSID := sanitizePathSegment(sid)
	batchID := fmt.Sprintf("%s__%03d", sanitizedSID, seqNo)
	zipPath := filepath.Join(opus46OutputDir, batchID+".zip")
	tmp := zipPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", fmt.Errorf("create zip tmp: %w", err)
	}
	zw := zip.NewWriter(f)

	fail := func(format string, a ...any) (string, error) {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", fmt.Errorf(format, a...)
	}

	writeEntry := func(name string, content []byte) error {
		w, cerr := zw.Create(batchID + "/" + name)
		if cerr != nil {
			return cerr
		}
		_, werr := w.Write(content)
		return werr
	}

	var jsonlBuf bytes.Buffer
	mf := packBatchManifest{
		BatchID:   batchID,
		UpdatedAt: time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"),
		Format:    "Anthropic native API call-level raw request/response",
		JSONLRule: "one line = one LLM call",
		Sessions:  []string{sanitizedSID},
	}
	for _, e := range entries {
		relCallPath := "sessions/" + sanitizedSID + "/" + e.fileName
		if err := writeEntry(relCallPath, e.prettyBytes); err != nil {
			return fail("zip write call file: %w", err)
		}
		jsonlBuf.Write(e.compactJSON)
		jsonlBuf.WriteByte('\n')
		mf.Records = append(mf.Records, packManifestRecord{
			SourceFile:        e.fileName,
			SessionID:         e.sessionID,
			RequestID:         e.requestID,
			Timestamp:         e.timestamp,
			CallFile:          relCallPath,
			SHA256CompactJSON: e.sha256Hex,
		})
	}
	mf.SessionCount = 1
	mf.CallCount = len(entries)

	if err := writeEntry("all_calls.jsonl", jsonlBuf.Bytes()); err != nil {
		return fail("zip write all_calls.jsonl: %w", err)
	}

	mfBytes, merr := marshalNoEscapeIndent(mf)
	if merr != nil {
		return fail("marshal manifest: %w", merr)
	}
	if err := writeEntry("manifest.json", mfBytes); err != nil {
		return fail("zip write manifest.json: %w", err)
	}

	readme := buildPackReadme(batchID, sanitizedSID, seqNo, entries)
	if err := writeEntry("README.md", []byte(readme)); err != nil {
		return fail("zip write README.md: %w", err)
	}

	if err := zw.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", fmt.Errorf("zip close: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("close zip file: %w", err)
	}
	if err := os.Rename(tmp, zipPath); err != nil {
		return "", fmt.Errorf("rename zip: %w", err)
	}
	return zipPath, nil
}

// buildPackReadme 按当前段实际数据动态生成 README.md。
func buildPackReadme(batchID, sid string, seqNo int, entries []packCallEntry) string {
	model, effort := "", ""
	firstTS, lastTS := "", ""
	if len(entries) > 0 {
		model = entries[0].model
		effort = entries[0].effort
		firstTS = entries[0].timestamp
		lastTS = entries[len(entries)-1].timestamp
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s 批次说明\n\n", batchID)
	b.WriteString("本目录为 Anthropic 原生 API call-level 交付批次。\n\n")
	b.WriteString("## 交付粒度\n\n")
	b.WriteString("- 一条 JSONL 记录 = 一次 LLM call 的 raw `request` / `response`。\n")
	b.WriteString("- `request.messages` 是该次 call 发送给模型的完整上下文历史。\n")
	b.WriteString("- 同一真实用户会话下的多次 call 通过相同 `session_id` 关联。\n")
	b.WriteString("- 每次 call 使用独立的 `request_id` 和 `timestamp`。\n")
	b.WriteString("- 同一 session 可分多段交付，本批次为该 session 的第 ")
	fmt.Fprintf(&b, "%d 段。\n\n", seqNo)
	b.WriteString("## 当前批次统计\n\n")
	fmt.Fprintf(&b, "- 批次目录：`%s/`\n", batchID)
	fmt.Fprintf(&b, "- Session ID：`%s`\n", sid)
	fmt.Fprintf(&b, "- 段序号：%03d\n", seqNo)
	b.WriteString("- Session 数：1\n")
	fmt.Fprintf(&b, "- Call 数：%d\n", len(entries))
	if model != "" {
		fmt.Fprintf(&b, "- 模型：`%s`\n", model)
	}
	if effort != "" {
		fmt.Fprintf(&b, "- Thinking effort：`%s`\n", effort)
	}
	fmt.Fprintf(&b, "- 时间范围：`%s` 至 `%s`\n", firstTS, lastTS)
	b.WriteString("- 汇总文件：`all_calls.jsonl`\n")
	b.WriteString("- 清单文件：`manifest.json`\n\n")
	b.WriteString("## 目录结构\n\n")
	b.WriteString("```text\n")
	fmt.Fprintf(&b, "%s/\n", batchID)
	b.WriteString("├── README.md\n")
	b.WriteString("├── manifest.json\n")
	b.WriteString("├── all_calls.jsonl\n")
	b.WriteString("└── sessions/\n")
	fmt.Fprintf(&b, "    └── %s/\n", sid)
	b.WriteString("        └── {timestamp}__{request_id}.json\n")
	b.WriteString("```\n\n")
	b.WriteString("## 本批次记录\n\n")
	b.WriteString("| # | timestamp | request_id |\n")
	b.WriteString("| ---: | --- | --- |\n")
	for i, e := range entries {
		fmt.Fprintf(&b, "| %d | `%s` | `%s` |\n", i+1, e.timestamp, e.requestID)
	}
	b.WriteString("\n## 验收建议\n\n")
	b.WriteString("- 批量脚本验收：优先读取 `all_calls.jsonl`。\n")
	b.WriteString("- 人工抽查：进入 `sessions/{session_id}/` 查看单个 call JSON。\n")
	b.WriteString("- 校验内容一致性时，可按 `manifest.json` 中的 `sha256_compact_json` 复算哈希。\n")
	return b.String()
}

// loadPackStateLocked 读取 pack_state.json。持有 packMu。
func (tc *TrajectoryCollector) loadPackStateLocked() *packState {
	st := &packState{Sessions: map[string]packSessionState{}}
	path := filepath.Join(tc.dir, packStateFile)
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		_ = common.Unmarshal(data, st)
		if st.Sessions == nil {
			st.Sessions = map[string]packSessionState{}
		}
	}
	return st
}

// savePackStateLocked 原子写 pack_state.json。持有 packMu。
func (tc *TrajectoryCollector) savePackStateLocked(st *packState) {
	path := filepath.Join(tc.dir, packStateFile)
	out, err := marshalNoEscapeIndent(st)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// packStatsSnapshot 汇总打包统计。
func (tc *TrajectoryCollector) packStatsSnapshot() (sellable, unqualified, pending int, lastPackAt string) {
	zips, _ := filepath.Glob(filepath.Join(modelDir(tc.dir, modelDirOpus46), "*.zip"))
	sellable = len(zips)

	tc.packMu.Lock()
	state := tc.loadPackStateLocked()
	tc.packMu.Unlock()

	hasPacked := 0
	for _, s := range state.Sessions {
		if len(s.PackedSegments) > 0 {
			hasPacked++
		}
	}

	sessRoot := filepath.Join(tc.dir, "sessions")
	if entries, err := os.ReadDir(sessRoot); err == nil {
		total := 0
		for _, e := range entries {
			if e.IsDir() {
				total++
			}
		}
		pending = total - hasPacked
		if pending < 0 {
			pending = 0
		}
	}

	if v := tc.lastPackAt.Load(); v > 0 {
		lastPackAt = time.Unix(v, 0).UTC().Format("2006-01-02T15:04:05Z")
	}
	return
}
