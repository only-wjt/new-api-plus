package trajectory

// exporter.go
// 客户2 交付：从已落盘的 raw 源（sessions/{sid}/*.json）导出「按 session 聚合」的交付批次。
// 移植自 sub2api trajectory_exporter.go：什么模型都要、管理员手动触发、
// 1 session = JSONL 一行（聚合完整对话）+ manifest.csv。准入 R1–R6。

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

const trajectoryExportsSubDir = "exports"

// TrajectoryExportResult 导出结果摘要。
type TrajectoryExportResult struct {
	Batch         string         `json:"batch"`
	ZipPath       string         `json:"zip_path"`
	SessionTotal  int            `json:"session_total"`
	Exported      int            `json:"exported"`
	Rejected      int            `json:"rejected"`
	CallCount     int            `json:"call_count"`
	RejectReasons map[string]int `json:"reject_reasons"`
}

// sessionAggregate 单个 session 聚合后的交付记录。
type sessionAggregate struct {
	SessionID      string          `json:"session_id"`
	Model          string          `json:"model"`
	ThinkingEffort string          `json:"-"`
	Tools          json.RawMessage `json:"tools,omitempty"`
	Messages       json.RawMessage `json:"messages"`
	Usage          json.RawMessage `json:"usage,omitempty"`

	callCount      int
	lastStopReason string
	totalInTokens  int64
	totalOutTokens int64
}

// ExportSessionJSONL 扫描 sessions/，聚合并按 R1–R6 过滤，导出 zip（delivery.jsonl + manifest.csv）。
func (tc *TrajectoryCollector) ExportSessionJSONL(nowUnix int64) (*TrajectoryExportResult, error) {
	if tc == nil {
		return nil, fmt.Errorf("collector 未初始化")
	}

	sessRoot := filepath.Join(tc.dir, "sessions")
	dirEntries, err := os.ReadDir(sessRoot)
	if err != nil {
		return nil, fmt.Errorf("读取 sessions 目录失败: %w", err)
	}

	result := &TrajectoryExportResult{RejectReasons: map[string]int{}}
	aggregates := make([]sessionAggregate, 0, len(dirEntries))

	for _, e := range dirEntries {
		if !e.IsDir() {
			continue
		}
		result.SessionTotal++
		sid := e.Name()
		agg, reason := tc.aggregateSession(filepath.Join(sessRoot, sid), sid)
		if reason != "" {
			result.Rejected++
			result.RejectReasons[reason]++
			continue
		}
		aggregates = append(aggregates, *agg)
		result.Exported++
		result.CallCount += agg.callCount
	}

	sort.Slice(aggregates, func(i, j int) bool {
		return aggregates[i].SessionID < aggregates[j].SessionID
	})

	batch := fmt.Sprintf("session_jsonl_%d", nowUnix)
	zipPath, werr := tc.writeExportZip(batch, aggregates)
	if werr != nil {
		return nil, werr
	}
	result.Batch = batch
	result.ZipPath = zipPath

	tlog("session-jsonl export done: batch=%s total=%d exported=%d rejected=%d calls=%d zip=%s",
		batch, result.SessionTotal, result.Exported, result.Rejected, result.CallCount, filepath.Base(zipPath))
	return result, nil
}

// exportMaxSessionBytes 单个 session 参与导出的体积上限（最后一个 call 文件大小，含完整历史）。
// 超过则跳过该 session，防止超长会话把整段 messages 数组聚合进内存导致 OOM。
// 可由 TRAJECTORY_EXPORT_MAX_SESSION_MB 调整，默认 64MiB。
func exportMaxSessionBytes() int64 {
	const defMB = 64
	mb := defMB
	if raw := strings.TrimSpace(os.Getenv("TRAJECTORY_EXPORT_MAX_SESSION_MB")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			mb = n
		}
	}
	return int64(mb) * 1024 * 1024
}

// aggregateSession 读取一个 session 的全部 call 文件，聚合成交付记录，并跑 R1–R6。
func (tc *TrajectoryCollector) aggregateSession(sessionDir, sid string) (*sessionAggregate, string) {
	files := tc.listSessionCallFiles(sessionDir)
	if len(files) == 0 {
		return nil, "no_calls"
	}

	lastFile := files[len(files)-1]
	// 体积守卫：最后一个 call 文件含完整历史，是聚合内存占用的代表。超限跳过该 session。
	if fi, statErr := os.Stat(lastFile); statErr == nil && fi.Size() > exportMaxSessionBytes() {
		return nil, "session_too_large"
	}

	lastData, err := os.ReadFile(lastFile)
	if err != nil || !gjson.ValidBytes(lastData) {
		return nil, "bad_last_call"
	}
	lastRoot := gjson.ParseBytes(lastData)
	req := lastRoot.Get("request")
	resp := lastRoot.Get("response.response_data")

	msgsResult := req.Get("messages")
	if !msgsResult.IsArray() {
		return nil, "no_messages"
	}

	fullMessages := make([]json.RawMessage, 0, len(msgsResult.Array())+1)
	for _, m := range msgsResult.Array() {
		fullMessages = append(fullMessages, json.RawMessage(m.Raw))
	}
	respContent := resp.Get("content")
	if respContent.Exists() {
		asstTurn := fmt.Sprintf(`{"role":"assistant","content":%s}`, respContent.Raw)
		fullMessages = append(fullMessages, json.RawMessage(asstTurn))
	}

	var totalIn, totalOut int64
	lastStop := resp.Get("stop_reason").String()
	for _, fp := range files {
		data, rerr := os.ReadFile(fp)
		if rerr != nil || !gjson.ValidBytes(data) {
			continue
		}
		rd := gjson.GetBytes(data, "response.response_data")
		totalIn += rd.Get("usage.input_tokens").Int()
		totalOut += rd.Get("usage.output_tokens").Int()
	}

	agg := &sessionAggregate{
		SessionID:      sid,
		Model:          req.Get("model").String(),
		ThinkingEffort: lastRoot.Get("thinking_effort").String(),
		callCount:      len(files),
		lastStopReason: lastStop,
		totalInTokens:  totalIn,
		totalOutTokens: totalOut,
	}
	if tools := req.Get("tools"); tools.Exists() {
		agg.Tools = json.RawMessage(tools.Raw)
	}
	if usage := resp.Get("usage"); usage.Exists() {
		agg.Usage = json.RawMessage(usage.Raw)
	}
	msgsBytes, merr := marshalRawArray(fullMessages)
	if merr != nil {
		return nil, "marshal_messages"
	}
	agg.Messages = msgsBytes

	if reason := validateSessionR1toR6(req, msgsResult, resp); reason != "" {
		return nil, reason
	}
	return agg, ""
}

// marshalRawArray 把若干 json.RawMessage 拼成一个 JSON 数组字节。
func marshalRawArray(items []json.RawMessage) (json.RawMessage, error) {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i, it := range items {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.Write(it)
	}
	buf.WriteByte(']')
	if !gjson.ValidBytes(buf.Bytes()) {
		return nil, fmt.Errorf("invalid messages array")
	}
	return json.RawMessage(buf.Bytes()), nil
}

// validateSessionR1toR6 按交付指南 R1–R6 对整 session 做准入判定。
func validateSessionR1toR6(req, msgs, resp gjson.Result) string {
	msgArr := msgs.Array()

	// R2：首条消息 role 必须是 user 或 system。
	if len(msgArr) == 0 {
		return "R2_empty_messages"
	}
	firstRole := msgArr[0].Get("role").String()
	if firstRole != "user" && firstRole != "system" {
		return "R2_first_role"
	}

	asstContents := make([]gjson.Result, 0, len(msgArr)+1)
	realUserCount := 0
	machineUserCount := 0
	nonToolUserCount := 0
	for _, m := range msgArr {
		role := m.Get("role").String()
		content := m.Get("content")
		switch role {
		case "assistant":
			asstContents = append(asstContents, content)
		case "user":
			kind := classifyUserTurn(content)
			switch kind {
			case userTurnToolResult:
			case userTurnMachine:
				machineUserCount++
				nonToolUserCount++
			case userTurnReal:
				realUserCount++
				nonToolUserCount++
			}
		}
	}
	asstContents = append(asstContents, resp.Get("content"))

	// R1：真实 user ≥ 2 且 assistant ≥ 2。
	if realUserCount < 2 {
		return "R1_user_lt_2"
	}
	if len(asstContents) < 2 {
		return "R1_assistant_lt_2"
	}

	// R3：至少一次 tool_use。
	hasToolUse := false
	for _, cont := range asstContents {
		iterContentBlocks(cont, func(b gjson.Result) {
			if b.Get("type").String() == "tool_use" {
				hasToolUse = true
			}
		})
	}
	if !hasToolUse {
		return "R3_no_tool_use"
	}

	// R4：所有被调用工具名都能在 request.tools 找到。
	tools := req.Get("tools")
	if !tools.IsArray() || len(tools.Array()) == 0 {
		return "R4_no_tools_def"
	}
	toolNames := make(map[string]struct{}, len(tools.Array()))
	for _, t := range tools.Array() {
		toolNames[t.Get("name").String()] = struct{}{}
	}
	for _, cont := range asstContents {
		bad := ""
		iterContentBlocks(cont, func(b gjson.Result) {
			if b.Get("type").String() == "tool_use" {
				if _, ok := toolNames[b.Get("name").String()]; !ok {
					bad = b.Get("name").String()
				}
			}
		})
		if bad != "" {
			return "R4_unknown_tool"
		}
	}

	// R5：除末轮外，tool_use 与 tool_result 100% 配对。
	if reason := validateToolPairingR5(asstContents, msgArr); reason != "" {
		return reason
	}

	// R6：机器轮占比 < 25%。
	if nonToolUserCount > 0 {
		ratio := float64(machineUserCount) / float64(nonToolUserCount)
		if ratio >= 0.25 {
			return "R6_machine_ratio"
		}
	}

	return ""
}

// userTurnKind 区分 user 轮类型（R6 口径）。
type userTurnKind int

const (
	userTurnReal userTurnKind = iota
	userTurnMachine
	userTurnToolResult
)

var trajectoryMachineUserMarkers = []string{"heartbeat", "cron", "no_reply", "[heartbeat]", "[cron]"}

// classifyUserTurn 判定一个 user message 的类型。
func classifyUserTurn(content gjson.Result) userTurnKind {
	hasToolResult := false
	if content.IsArray() {
		for _, b := range content.Array() {
			if b.Get("type").String() == "tool_result" {
				hasToolResult = true
				break
			}
		}
	}
	if hasToolResult {
		return userTurnToolResult
	}

	text := strings.TrimSpace(extractUserText(content))
	if text == "" {
		return userTurnMachine
	}
	lower := strings.ToLower(text)
	for _, marker := range trajectoryMachineUserMarkers {
		if lower == marker || strings.HasPrefix(lower, marker) {
			return userTurnMachine
		}
	}
	if strings.HasPrefix(text, "<system-reminder>") ||
		strings.HasPrefix(text, "<environment_context>") ||
		strings.HasPrefix(text, "<local-command-caveat>") ||
		strings.HasPrefix(text, "# Context from") ||
		strings.HasPrefix(text, "# In app browser") {
		return userTurnMachine
	}
	return userTurnReal
}

// extractUserText 从 user message 的 content 提取纯文本。
func extractUserText(content gjson.Result) string {
	if content.Type == gjson.String {
		return content.String()
	}
	var b strings.Builder
	if content.IsArray() {
		for _, item := range content.Array() {
			if item.Get("type").String() == "text" {
				b.WriteString(item.Get("text").String())
			}
		}
	}
	return b.String()
}

// validateToolPairingR5 校验 tool_use ↔ tool_result 配对（除末轮外 100%）。
func validateToolPairingR5(asstContents []gjson.Result, msgArr []gjson.Result) string {
	resultIDs := make(map[string]struct{})
	for _, m := range msgArr {
		if m.Get("role").String() != "user" {
			continue
		}
		iterContentBlocks(m.Get("content"), func(b gjson.Result) {
			if b.Get("type").String() == "tool_result" {
				resultIDs[b.Get("tool_use_id").String()] = struct{}{}
			}
		})
	}

	lastIdx := len(asstContents) - 1
	for i, cont := range asstContents {
		if i == lastIdx {
			continue
		}
		unpaired := ""
		iterContentBlocks(cont, func(b gjson.Result) {
			if b.Get("type").String() == "tool_use" {
				if _, ok := resultIDs[b.Get("id").String()]; !ok {
					unpaired = b.Get("id").String()
				}
			}
		})
		if unpaired != "" {
			return "R5_unpaired_tool_use"
		}
	}
	return ""
}

// writeExportZip 把聚合记录写成 exports/{batch}.zip（delivery.jsonl + manifest.csv，原子写）。
func (tc *TrajectoryCollector) writeExportZip(batch string, aggregates []sessionAggregate) (string, error) {
	exportDir := filepath.Join(tc.dir, trajectoryExportsSubDir)
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir exports: %w", err)
	}
	zipPath := filepath.Join(exportDir, batch+".zip")
	tmp := zipPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", fmt.Errorf("create export zip tmp: %w", err)
	}
	zw := zip.NewWriter(f)
	fail := func(format string, a ...any) (string, error) {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", fmt.Errorf(format, a...)
	}

	var jsonlBuf bytes.Buffer
	for _, agg := range aggregates {
		line, merr := marshalNoEscape(struct {
			SessionID string          `json:"session_id"`
			Model     string          `json:"model"`
			Tools     json.RawMessage `json:"tools,omitempty"`
			Messages  json.RawMessage `json:"messages"`
			Usage     json.RawMessage `json:"usage,omitempty"`
		}{
			SessionID: agg.SessionID,
			Model:     agg.Model,
			Tools:     agg.Tools,
			Messages:  agg.Messages,
			Usage:     agg.Usage,
		})
		if merr != nil {
			return fail("marshal session line: %w", merr)
		}
		jsonlBuf.Write(line)
		jsonlBuf.WriteByte('\n')
	}
	if w, cerr := zw.Create("delivery.jsonl"); cerr != nil {
		return fail("zip create delivery.jsonl: %w", cerr)
	} else if _, werr := w.Write(jsonlBuf.Bytes()); werr != nil {
		return fail("zip write delivery.jsonl: %w", werr)
	}

	var csvBuf bytes.Buffer
	cw := csv.NewWriter(&csvBuf)
	if err := cw.Write([]string{
		"session_id", "call_count", "last_stop_reason", "model",
		"thinking_effort", "total_input_tokens", "total_output_tokens",
	}); err != nil {
		return fail("csv header: %w", err)
	}
	for _, agg := range aggregates {
		if err := cw.Write([]string{
			agg.SessionID,
			strconv.Itoa(agg.callCount),
			agg.lastStopReason,
			agg.Model,
			agg.ThinkingEffort,
			strconv.FormatInt(agg.totalInTokens, 10),
			strconv.FormatInt(agg.totalOutTokens, 10),
		}); err != nil {
			return fail("csv row: %w", err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fail("csv flush: %w", err)
	}
	if w, cerr := zw.Create("manifest.csv"); cerr != nil {
		return fail("zip create manifest.csv: %w", cerr)
	} else if _, werr := w.Write(csvBuf.Bytes()); werr != nil {
		return fail("zip write manifest.csv: %w", werr)
	}

	if err := zw.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", fmt.Errorf("export zip close: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("close export zip: %w", err)
	}
	if err := os.Rename(tmp, zipPath); err != nil {
		return "", fmt.Errorf("rename export zip: %w", err)
	}
	return zipPath, nil
}
