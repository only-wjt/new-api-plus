package trajectory

// exporter.go
// 客户2 交付：从统一 raw 源 sessions/{sid}/*.json 导出完整任务 session 目录。
// 目录形态：by-model/{model}/sessions/{session_id}/*.json（不再按客户分目录，只按 model 分）。
// 同一原始 session 目录内，只有首个真实 task 文本变化才切新 session；messages 数量回落视为 Cline 压缩，不切分。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// TrajectoryExportResult 导出结果摘要。
type TrajectoryExportResult struct {
	Batch               string         `json:"batch"`
	ZipPath             string         `json:"zip_path,omitempty"`
	OutputDir           string         `json:"output_dir"`
	SessionTotal        int            `json:"session_total"`
	Exported            int            `json:"exported"`
	ExportedSubSessions int            `json:"exported_sub_sessions"`
	Rejected            int            `json:"rejected"`
	CallCount           int            `json:"call_count"`
	RejectReasons       map[string]int `json:"reject_reasons"`
}

type customer2Call struct {
	fileName string
	data     []byte
	root     gjson.Result
	format   string
	taskKey  string
}

type customer2SubSession struct {
	sessionID string
	calls     []customer2Call
}

// ExportSessionJSONL 保留原接口名供 controller 调用；实际导出客户2 目录结构。
func (tc *TrajectoryCollector) ExportSessionJSONL(nowUnix int64) (*TrajectoryExportResult, error) {
	return tc.ExportCustomer2(nowUnix)
}

// ExportCustomer2 按客户2 当前验收脚本口径导出，并按实际模型分目录。
func (tc *TrajectoryCollector) ExportCustomer2(nowUnix int64) (*TrajectoryExportResult, error) {
	if tc == nil {
		return nil, fmt.Errorf("collector 未初始化")
	}
	sources := []struct {
		dir    string
		format string
	}{
		{dir: filepath.Join(tc.dir, "sessions"), format: formatClaude},
		{dir: filepath.Join(tc.dir, openaiSessionsSubDir), format: formatOpenAI},
		{dir: filepath.Join(tc.dir, geminiSessionsSubDir), format: formatGemini},
	}
	outRoot := filepath.Join(tc.dir, byModelSubDir)
	if err := os.MkdirAll(outRoot, 0o755); err != nil {
		return nil, fmt.Errorf("创建交付目录失败: %w", err)
	}

	result := &TrajectoryExportResult{
		Batch:         fmt.Sprintf("customer2_%d", nowUnix),
		OutputDir:     outRoot,
		RejectReasons: map[string]int{},
	}
	for _, source := range sources {
		dirEntries, err := os.ReadDir(source.dir)
		if err != nil {
			continue
		}
		for _, entry := range dirEntries {
			if !entry.IsDir() {
				continue
			}
			result.SessionTotal++
			sid := entry.Name()
			calls, reason := tc.loadCustomer2Calls(filepath.Join(source.dir, sid), source.format)
			if reason != "" {
				result.Rejected++
				result.RejectReasons[reason]++
				continue
			}
			for _, sub := range splitCustomer2ByTask(sid, calls) {
				_, reason := validateCustomer2SubSession(sub.calls)
				if reason != "" {
					result.Rejected++
					result.RejectReasons[reason]++
					continue
				}
				if err := exportCustomer2SubSession(outRoot, sub); err != nil {
					result.Rejected++
					result.RejectReasons["write_failed"]++
					tlog("customer2 export write failed: session=%s err=%v", sub.sessionID, err)
					continue
				}
				result.Exported++
				result.ExportedSubSessions++
				result.CallCount += len(sub.calls)
			}
		}
	}
	tlog("customer2 export done: batch=%s total=%d exported=%d rejected=%d calls=%d dir=%s",
		result.Batch, result.SessionTotal, result.Exported, result.Rejected, result.CallCount, outRoot)
	return result, nil
}

func (tc *TrajectoryCollector) loadCustomer2Calls(sessionDir, format string) ([]customer2Call, string) {
	files := tc.listSessionCallFiles(sessionDir)
	if len(files) == 0 {
		return nil, "no_calls"
	}
	calls := make([]customer2Call, 0, len(files))
	for _, fp := range files {
		data, err := os.ReadFile(fp)
		if err != nil || !gjson.ValidBytes(data) {
			return nil, "bad_call_json"
		}
		root := gjson.ParseBytes(data)
		calls = append(calls, customer2Call{
			fileName: filepath.Base(fp),
			data:     data,
			root:     root,
			format:   format,
			taskKey:  normalizeCustomer2Task(extractCustomer2TaskForFormat(root, format)),
		})
	}
	return calls, ""
}

func splitCustomer2ByTask(sid string, calls []customer2Call) []customer2SubSession {
	out := make([]customer2SubSession, 0, 1)
	cur := make([]customer2Call, 0, len(calls))
	curTask := ""
	seq := 1
	flush := func() {
		if len(cur) == 0 {
			return
		}
		subID := sid
		if len(out) > 0 {
			subID = fmt.Sprintf("%s__sub%02d", sid, seq)
		}
		out = append(out, customer2SubSession{sessionID: subID, calls: cur})
		seq++
	}
	for _, call := range calls {
		task := call.taskKey
		if task != "" && curTask != "" && task != curTask {
			flush()
			cur = nil
			curTask = task
		}
		if curTask == "" && task != "" {
			curTask = task
		}
		cur = append(cur, call)
	}
	flush()
	return out
}

func extractCustomer2TaskForFormat(root gjson.Result, format string) string {
	switch format {
	case formatOpenAI:
		return extractCustomer2Task(root.Get("request.messages"))
	case formatGemini:
		return extractCustomer2TaskFromGemini(root.Get("request.contents"))
	default:
		return extractCustomer2Task(root.Get("request.messages"))
	}
}

func extractCustomer2TaskFromGemini(contents gjson.Result) string {
	if !contents.IsArray() {
		return ""
	}
	for _, item := range contents.Array() {
		role := item.Get("role").String()
		if role != "user" && role != "" {
			continue
		}
		text := geminiPartsText(item.Get("parts"))
		if task := extractXMLLikeBlock(text, "task"); task != "" {
			return task
		}
		if strings.TrimSpace(text) != "" && !customer2LooksMachineUser(text) {
			return text
		}
	}
	return ""
}

func extractCustomer2Task(messages gjson.Result) string {
	if !messages.IsArray() {
		return ""
	}
	for _, msg := range messages.Array() {
		if msg.Get("role").String() != "user" {
			continue
		}
		text := extractUserText(msg.Get("content"))
		if task := extractXMLLikeBlock(text, "task"); task != "" {
			return task
		}
		if strings.TrimSpace(text) != "" && !customer2LooksMachineUser(text) {
			return text
		}
	}
	return ""
}

func extractXMLLikeBlock(text, tag string) string {
	lower := strings.ToLower(text)
	startTag := "<" + tag + ">"
	endTag := "</" + tag + ">"
	start := strings.Index(lower, startTag)
	if start < 0 {
		return ""
	}
	start += len(startTag)
	end := strings.Index(lower[start:], endTag)
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(text[start : start+end])
}

func normalizeCustomer2Task(task string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(task))), " ")
}

func customer2LooksMachineUser(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return true
	}
	if strings.Contains(lower, "[note]") || strings.Contains(lower, "duplicate read") {
		return true
	}
	for _, marker := range trajectoryMachineUserMarkers {
		if lower == marker || strings.HasPrefix(lower, marker) {
			return true
		}
	}
	return false
}

func validateCustomer2SubSession(calls []customer2Call) (int, string) {
	if len(calls) == 0 {
		return 0, "empty_sub_session"
	}
	for _, call := range calls {
		resp := call.root.Get("response")
		rd := resp.Get("response_data")
		if resp.Get("error").Exists() && !rd.Exists() {
			return 0, "api_error"
		}
		if rd.Get("type").String() == "error" {
			return 0, "model_error"
		}
	}
	last := calls[len(calls)-1].root
	model := customer2Model(last)
	if strings.TrimSpace(model) == "" {
		return 0, "model_empty"
	}
	steps := customer2Steps(last)
	if steps < 5 {
		return steps, "steps_lt_5"
	}
	rd := last.Get("response.response_data")
	stop := rd.Get("stop_reason").String()
	if stop == "max_tokens" {
		return steps, "last_max_tokens"
	}
	if stop != "" && stop != "end_turn" && stop != "tool_use" && stop != "stop_sequence" {
		return steps, "bad_stop_reason"
	}
	if !customer2HasThinkOrContent(last) {
		return steps, "assistant_no_think_or_content"
	}
	return steps, ""
}

func customer2Model(root gjson.Result) string {
	if model := root.Get("request.model").String(); model != "" {
		return model
	}
	if model := root.Get("model").String(); model != "" {
		return model
	}
	return ""
}

func customer2Steps(root gjson.Result) int {
	if root.Get("request.contents").IsArray() {
		steps := 0
		for _, item := range root.Get("request.contents").Array() {
			role := item.Get("role").String()
			if role == "user" || role == "" {
				steps++
			}
		}
		return steps
	}
	steps := 0
	for _, msg := range root.Get("request.messages").Array() {
		if msg.Get("role").String() == "user" {
			steps++
		}
	}
	return steps
}

func customer2HasThinkOrContent(root gjson.Result) bool {
	if root.Get("response.response_data.events").IsArray() {
		ok := false
		root.Get("response.response_data.events").ForEach(func(_, event gjson.Result) bool {
			if customer2EventHasThinkOrContent(event) {
				ok = true
				return false
			}
			return true
		})
		return ok
	}
	if root.Get("request.contents").IsArray() {
		ok := false
		root.Get("response.response_data.candidates.0.content.parts").ForEach(func(_, part gjson.Result) bool {
			if strings.TrimSpace(part.Get("text").String()) != "" || strings.TrimSpace(part.Get("thought").String()) != "" {
				ok = true
				return false
			}
			return true
		})
		return ok
	}
	if root.Get("response.response_data.choices").IsArray() {
		ok := false
		root.Get("response.response_data.choices").ForEach(func(_, choice gjson.Result) bool {
			msg := choice.Get("message")
			if strings.TrimSpace(msg.Get("content").String()) != "" || strings.TrimSpace(msg.Get("reasoning_content").String()) != "" {
				ok = true
				return false
			}
			return true
		})
		return ok
	}
	ok := false
	root.Get("response.response_data.content").ForEach(func(_, blk gjson.Result) bool {
		switch blk.Get("type").String() {
		case "text", "thinking":
			ok = true
			return false
		default:
			return true
		}
	})
	return ok
}

func customer2EventHasThinkOrContent(event gjson.Result) bool {
	ok := false
	event.Get("choices").ForEach(func(_, choice gjson.Result) bool {
		delta := choice.Get("delta")
		msg := choice.Get("message")
		if strings.TrimSpace(delta.Get("content").String()) != "" ||
			strings.TrimSpace(delta.Get("reasoning_content").String()) != "" ||
			strings.TrimSpace(msg.Get("content").String()) != "" ||
			strings.TrimSpace(msg.Get("reasoning_content").String()) != "" {
			ok = true
			return false
		}
		return true
	})
	if ok {
		return true
	}
	event.Get("candidates").ForEach(func(_, candidate gjson.Result) bool {
		candidate.Get("content.parts").ForEach(func(_, part gjson.Result) bool {
			if strings.TrimSpace(part.Get("text").String()) != "" || strings.TrimSpace(part.Get("thought").String()) != "" {
				ok = true
				return false
			}
			return true
		})
		return !ok
	})
	return ok
}

func exportCustomer2SubSession(outRoot string, sub customer2SubSession) error {
	if len(sub.calls) == 0 {
		return nil
	}
	model := customer2Model(sub.calls[len(sub.calls)-1].root)
	dir := filepath.Join(outRoot, canonicalTrajectoryModel(model), "sessions", sanitizePathSegment(sub.sessionID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, call := range sub.calls {
		data := call.data
		if model := customer2Model(call.root); model != "" {
			if withModel, err := sjson.SetBytes(data, "model", model); err == nil {
				data = withModel
			}
		}
		if err := os.WriteFile(filepath.Join(dir, sanitizePathSegment(call.fileName)), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// 旧标准化 JSONL 相关校验函数保留，供后续客户二正式 schema 复用。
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

func validateSessionR1toR6(req, msgs, resp gjson.Result) string {
	msgArr := msgs.Array()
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
	if realUserCount < 2 {
		return "R1_user_lt_2"
	}
	if len(asstContents) < 2 {
		return "R1_assistant_lt_2"
	}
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
	if reason := validateToolPairingR5(asstContents, msgArr); reason != "" {
		return reason
	}
	if nonToolUserCount > 0 {
		ratio := float64(machineUserCount) / float64(nonToolUserCount)
		if ratio >= 0.25 {
			return "R6_machine_ratio"
		}
	}
	return ""
}

type userTurnKind int

const (
	userTurnReal userTurnKind = iota
	userTurnMachine
	userTurnToolResult
)

var trajectoryMachineUserMarkers = []string{"heartbeat", "cron", "no_reply", "[heartbeat]", "[cron]"}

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
