package trajectory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/tidwall/gjson"
)

func commonOptionMapSetForTest(t *testing.T, values map[string]string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = map[string]string{}
	}
	old := map[string]string{}
	for k, v := range values {
		old[k] = common.OptionMap[k]
		common.OptionMap[k] = v
	}
	common.OptionMapRWMutex.Unlock()
	InvalidateSettingsCache()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		for k, v := range old {
			common.OptionMap[k] = v
		}
		common.OptionMapRWMutex.Unlock()
		InvalidateSettingsCache()
	})
}

func TestModelInScope(t *testing.T) {
	all := Settings{CollectAllModels: true}
	if !modelInScope("anything", all) {
		t.Fatal("collect all should match any model")
	}
	s := Settings{AllowedModels: []string{"claude-opus-4-6", "claude-opus-4-7", "claude-opus-4-8"}}
	if !modelInScope("claude-opus-4-6-20250101", s) {
		t.Fatal("should match by Contains")
	}
	if !modelInScope("claude-opus-4-8-20260623", s) {
		t.Fatal("should match opus 4.8 by Contains")
	}
	if modelInScope("gpt-4o", s) {
		t.Fatal("should not match unrelated model")
	}
	if modelInScope("", s) {
		t.Fatal("empty model should not match")
	}
}

func TestSessionHashDeterministicAndPriority(t *testing.T) {
	withUID := []byte(`{"metadata":{"user_id":"session_abc"},"system":"x"}`)
	h1 := sessionHash(withUID)
	h2 := sessionHash([]byte(`{"metadata":{"user_id":"session_abc"},"system":"different"}`))
	if h1 == "" || h1 != h2 {
		t.Fatalf("user_id should dominate and be stable: %q vs %q", h1, h2)
	}
	empty := sessionHash([]byte(`{}`))
	if empty != "" {
		t.Fatalf("no signals should return empty, got %q", empty)
	}
	if got := orUUID(empty); got == "" {
		t.Fatal("orUUID should fill empty")
	}
}

func TestJSONValidOnlyGate(t *testing.T) {
	// 纯采集：唯一前置是 JSON 合法性，不做任何业务结构过滤。
	if !jsonValid([]byte(`{"stop_reason":"end_turn","content":[{"type":"text","text":"hi"}]}`)) {
		t.Fatal("valid json should pass")
	}
	// 结构不完整但 JSON 合法 → 仍保留（无 content 数组、无 stop_reason 都不拒）。
	if !jsonValid([]byte(`{"foo":"bar"}`)) {
		t.Fatal("structurally-incomplete but valid json should pass (no filtering)")
	}
	if !jsonValid([]byte(`{"stop_reason":"","content":[]}`)) {
		t.Fatal("empty content valid json should pass")
	}
	// 非法 JSON → 拒（无法落盘/归并的完整性底线）。
	if jsonValid([]byte(`{not json`)) {
		t.Fatal("invalid json must be rejected")
	}
}

// TestSessionAnchorStableAcrossTurns 验证 Claude session 锚点稳定：同一会话随轮次增长、
// cache_control breakpoint 漂移时 sid 不变；不同首条 user 消息 → 不同 sid。
func TestSessionAnchorStableAcrossTurns(t *testing.T) {
	// 同一会话第 1 轮（带 ephemeral cache_control）。
	turn1 := []byte(`{
		"system":[{"type":"text","text":"You are Claude Code","cache_control":{"type":"ephemeral"}}],
		"messages":[{"role":"user","content":[{"type":"text","text":"Fix the bug in main.go"}]}]
	}`)
	// 同会话第 3 轮：追加了后续轮次，cache_control 移到了别的 block（breakpoint 漂移）。
	turn3 := []byte(`{
		"system":[{"type":"text","text":"You are Claude Code"}],
		"messages":[
			{"role":"user","content":[{"type":"text","text":"Fix the bug in main.go"}]},
			{"role":"assistant","content":[{"type":"text","text":"done"}]},
			{"role":"user","content":[{"type":"text","text":"now add a test","cache_control":{"type":"ephemeral"}}]}
		]
	}`)
	h1 := sessionHash(turn1)
	h3 := sessionHash(turn3)
	if h1 == "" || h1 != h3 {
		t.Fatalf("same session must yield stable sid across turns / cache drift: %q vs %q", h1, h3)
	}
	// 不同首条 user 消息 → 不同 sid。
	other := []byte(`{
		"system":[{"type":"text","text":"You are Claude Code"}],
		"messages":[{"role":"user","content":[{"type":"text","text":"Write a haiku"}]}]
	}`)
	if h4 := sessionHash(other); h4 == h1 {
		t.Fatal("different first user message must yield different sid")
	}
	// metadata.user_id 优先级最高，覆盖文本锚点。
	withUID := []byte(`{"metadata":{"user_id":"session_xyz"},"system":[{"type":"text","text":"You are Claude Code"}],"messages":[{"role":"user","content":[{"type":"text","text":"Fix the bug in main.go"}]}]}`)
	if sessionHash(withUID) == h1 {
		t.Fatal("explicit user_id should dominate over text anchor")
	}
}

// TestModelFamilyRouting 验证大类推导：按模型名优先，认不出回退 format。
func TestModelFamilyRouting(t *testing.T) {
	cases := []struct {
		model, format, want string
	}{
		{"claude-opus-4-8-20260623", formatClaude, familyClaude},
		{"gpt-5.1", formatOpenAI, familyGPT},
		{"gemini-3-pro", formatGemini, familyGemini},
		{"", formatClaude, familyClaude},  // 模型名空 → 回退 format
		{"", formatOpenAI, familyGPT},     // 回退 openai → gpt
		{"", formatGemini, familyGemini},  // 回退 gemini
		{"some-unknown", "", familyOther}, // 都认不出 → other
	}
	for _, c := range cases {
		if got := modelFamily(c.model, c.format); got != c.want {
			t.Fatalf("modelFamily(%q,%q)=%q want %q", c.model, c.format, got, c.want)
		}
	}
}

// TestCollectedFamilyBucketing 验证三大类落到各自 family/model 目录。
func TestCollectedFamilyBucketing(t *testing.T) {
	dir := t.TempDir()
	tc := &TrajectoryCollector{dir: dir, enabled: true, redact: true, writeSem: make(chan struct{}, 4)}

	recs := []*trajectoryTopRecord{
		{SessionID: "sc", RequestID: "rc", Timestamp: "2026-06-23T10:00:00.000Z", model: "claude-opus-4-8", format: formatClaude,
			Request: []byte(`{"model":"claude-opus-4-8","messages":[]}`), Response: trajectoryResponseWrap{ResponseData: []byte(`{"content":[]}`)}},
		{SessionID: "sg", RequestID: "rg", Timestamp: "2026-06-23T10:00:00.000Z", model: "gpt-5", format: formatOpenAI,
			Request: []byte(`{"model":"gpt-5"}`), Response: trajectoryResponseWrap{ResponseData: []byte(`{"choices":[]}`)}},
		{SessionID: "se", RequestID: "re", Timestamp: "2026-06-23T10:00:00.000Z", model: "gemini-3-pro", format: formatGemini,
			Request: []byte(`{"model":"gemini-3-pro"}`), Response: trajectoryResponseWrap{ResponseData: []byte(`{"candidates":[]}`)}},
	}
	if err := tc.write(recs[0]); err != nil {
		t.Fatalf("write claude: %v", err)
	}
	if err := tc.writeNative(recs[1], "openai"); err != nil {
		t.Fatalf("write gpt: %v", err)
	}
	if err := tc.writeNative(recs[2], "gemini"); err != nil {
		t.Fatalf("write gemini: %v", err)
	}

	want := []struct{ dir, sid string }{
		{collectModelSessionsDir(dir, "claude-opus-4-8", formatClaude), "sc"},
		{collectModelSessionsDir(dir, "gpt-5", formatOpenAI), "sg"},
		{collectModelSessionsDir(dir, "gemini-3-pro", formatGemini), "se"},
	}
	for _, w := range want {
		if _, err := os.Stat(filepath.Join(w.dir, w.sid)); err != nil {
			t.Fatalf("expected session dir %s/%s: %v", w.dir, w.sid, err)
		}
	}
	// Stats 能从新布局 manifest 汇总出 3 session / 3 call。
	st := tc.Stats()
	if st.DiskSessionCount != 3 || st.DiskCallCount != 3 {
		t.Fatalf("stats disk counts wrong: sessions=%d calls=%d", st.DiskSessionCount, st.DiskCallCount)
	}
}

func TestReassembleAnthropicMessage(t *testing.T) {
	events := []string{
		`{"type":"message_start","message":{"id":"msg_1","model":"claude-opus-4-6","content":[],"usage":{"input_tokens":10}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" world"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"tu_1","name":"search","input":{}}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"q\":"}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"hi\"}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}`,
		`{"type":"message_stop"}`,
	}
	out, err := reassembleAnthropicMessage(events)
	if err != nil {
		t.Fatalf("reassemble error: %v", err)
	}
	root := gjson.ParseBytes(out)
	if root.Get("content.0.text").String() != "Hello world" {
		t.Fatalf("text delta not merged: %s", root.Get("content.0.text").String())
	}
	if root.Get("content.1.input.q").String() != "hi" {
		t.Fatalf("tool_use input_json not assembled: %s", root.Get("content.1").Raw)
	}
	if root.Get("stop_reason").String() != "tool_use" {
		t.Fatalf("stop_reason missing: %s", root.Get("stop_reason").String())
	}
	if root.Get("usage.output_tokens").Int() != 5 || root.Get("usage.input_tokens").Int() != 10 {
		t.Fatalf("usage merge wrong: %s", root.Get("usage").Raw)
	}
}

func TestInjectForCollection(t *testing.T) { // adaptive on non-4.7 opus -> enabled + budget; summary appended.
	body := []byte(`{"model":"claude-opus-4-6","thinking":{"type":"adaptive"}}`)
	out := injectForCollection(body)
	if gjson.GetBytes(out, "thinking.type").String() != "enabled" {
		t.Fatalf("adaptive should become enabled: %s", out)
	}
	if !gjson.GetBytes(out, "thinking.budget_tokens").Exists() {
		t.Fatal("budget_tokens should be added")
	}
	if !strings.Contains(string(out), "After every tool call result") {
		t.Fatal("summary instruction should be injected")
	}
	// opus 4.7 keeps adaptive
	body47 := []byte(`{"model":"claude-opus-4-7","thinking":{"type":"adaptive"}}`)
	out47 := injectForCollection(body47)
	if gjson.GetBytes(out47, "thinking.type").String() != "adaptive" {
		t.Fatalf("opus 4.7 must keep adaptive: %s", out47)
	}
}

func TestNormalizeThinkingEffort(t *testing.T) {
	if got := normalizeThinkingEffort("xhigh", []byte(`{"thinking":{"type":"enabled"}}`)); got != "xhigh" {
		t.Fatalf("explicit effort should win, got %q", got)
	}
	if got := normalizeThinkingEffort("", []byte(`{"output_config":{"effort":"max"},"thinking":{"type":"enabled"}}`)); got != "max" {
		t.Fatalf("output_config effort should be used, got %q", got)
	}
	if got := normalizeThinkingEffort("", []byte(`{"thinking":{"type":"enabled","budget_tokens":10000}}`)); got != "high" {
		t.Fatalf("thinking.enabled should fallback to high, got %q", got)
	}
	if got := normalizeThinkingEffort("", []byte(`{"thinking":{"type":"adaptive"}}`)); got != "high" {
		t.Fatalf("thinking.adaptive should fallback to high, got %q", got)
	}
	if got := normalizeThinkingEffort("", []byte(`{"messages":[]}`)); got != "" {
		t.Fatalf("no thinking should stay empty, got %q", got)
	}
}

func TestQuickPackEligibilityFallsBackToThinkingType(t *testing.T) {
	tc := &TrajectoryCollector{}
	commonOptionMapSetForTest(t, map[string]string{
		"trajectory_allowed_efforts": "high,xhigh,max",
	})
	lastCallData := []byte(`{"request":{"model":"claude-opus-4-6","thinking":{"type":"enabled","budget_tokens":10000}}}`)
	if reason := tc.quickPackEligibility(lastCallData); reason != "" {
		t.Fatalf("thinking.enabled should pass effort fallback, got %q", reason)
	}
}

func customer2TestCall(model, task string, userSteps int) []byte {
	msgs := []string{fmt.Sprintf(`{"role":"user","content":[{"type":"text","text":"<task>%s</task>"}]}`, task)}
	for i := 1; i < userSteps; i++ {
		msgs = append(msgs,
			fmt.Sprintf(`{"role":"assistant","content":[{"type":"text","text":"step %d"}]}`, i),
			fmt.Sprintf(`{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool_%d","content":"ok"}]}`, i),
		)
	}
	return []byte(fmt.Sprintf(`{
		"session_id":"sess_a",
		"request_id":"req_%d",
		"request":{"model":%q,"messages":[%s]},
		"response":{"response_data":{"stop_reason":"end_turn","content":[{"type":"text","text":"done"}]}}
	}`, userSteps, model, strings.Join(msgs, ",")))
}

func writeCustomer2TestCall(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatalf("write call: %v", err)
	}
}

func TestCustomer2DoesNotSplitOnMessageCountRollback(t *testing.T) {
	dir := t.TempDir()
	sessDir := filepath.Join(dir, "sessions", "sess_same_task")
	writeCustomer2TestCall(t, sessDir, "001.json", customer2TestCall("claude-opus-4-8", "Fix chat-ai.js bug", 6))
	writeCustomer2TestCall(t, sessDir, "002.json", customer2TestCall("claude-opus-4-8", "Fix chat-ai.js bug", 5))

	tc := &TrajectoryCollector{dir: dir}
	res, err := tc.ExportCustomer2(123)
	if err != nil {
		t.Fatalf("ExportCustomer2 error: %v", err)
	}
	if res.ExportedSubSessions != 1 {
		t.Fatalf("same task with message rollback should export 1 sub-session, got %d", res.ExportedSubSessions)
	}
	outDir := filepath.Join(dir, "by-model", "claude-opus-4-8", "sessions", "sess_same_task")
	files, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatalf("customer2 output dir missing: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 call files in one session dir, got %d", len(files))
	}
	data, _ := os.ReadFile(filepath.Join(outDir, "002.json"))
	if got := gjson.GetBytes(data, "model").String(); got != "claude-opus-4-8" {
		t.Fatalf("top-level model should be injected for validator, got %q", got)
	}
}

func TestCustomer2SplitsOnlyWhenTaskChanges(t *testing.T) {
	dir := t.TempDir()
	sessDir := filepath.Join(dir, "sessions", "sess_two_tasks")
	writeCustomer2TestCall(t, sessDir, "001.json", customer2TestCall("claude-opus-4-8", "Fix bug A", 5))
	writeCustomer2TestCall(t, sessDir, "002.json", customer2TestCall("claude-opus-4-8", "Fix bug B", 5))

	tc := &TrajectoryCollector{dir: dir}
	res, err := tc.ExportCustomer2(123)
	if err != nil {
		t.Fatalf("ExportCustomer2 error: %v", err)
	}
	if res.ExportedSubSessions != 2 {
		t.Fatalf("different tasks should export 2 sub-sessions, got %d", res.ExportedSubSessions)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "claude-opus-4-8", "sessions", "sess_two_tasks")); err != nil {
		t.Fatalf("first task dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "claude-opus-4-8", "sessions", "sess_two_tasks__sub02")); err != nil {
		t.Fatalf("second task dir missing: %v", err)
	}
}

func TestCustomer2ExportsByActualModel(t *testing.T) {
	dir := t.TempDir()
	writeCustomer2TestCall(t, filepath.Join(dir, "sessions", "sess_opus"), "001.json", customer2TestCall("claude-opus-4-8", "Fix opus bug", 5))
	writeCustomer2TestCall(t, filepath.Join(dir, "sessions", "sess_gpt"), "001.json", customer2TestCall("gpt-5.1", "Fix gpt bug", 5))

	tc := &TrajectoryCollector{dir: dir}
	res, err := tc.ExportCustomer2(123)
	if err != nil {
		t.Fatalf("ExportCustomer2 error: %v", err)
	}
	if res.ExportedSubSessions != 2 {
		t.Fatalf("expected 2 exported sessions, got %d", res.ExportedSubSessions)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "claude-opus-4-8", "sessions", "sess_opus")); err != nil {
		t.Fatalf("opus model dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "gpt-5", "sessions", "sess_gpt")); err != nil {
		t.Fatalf("gpt model dir missing: %v", err)
	}
}

func TestCustomer2ExportsOpenAIAndGeminiSources(t *testing.T) {
	dir := t.TempDir()
	openaiDir := filepath.Join(dir, openaiSessionsSubDir, "sess_gpt")
	geminiDir := filepath.Join(dir, geminiSessionsSubDir, "sess_gemini")
	writeCustomer2TestCall(t, openaiDir, "001.json", []byte(`{
		"session_id":"sess_gpt",
		"request_id":"req_gpt",
		"request":{"model":"gpt-5.1","messages":[
			{"role":"user","content":"<task>Fix GPT bug</task>"},
			{"role":"user","content":"u2"},
			{"role":"user","content":"u3"},
			{"role":"user","content":"u4"},
			{"role":"user","content":"u5"}
		]},
		"response":{"response_data":{"choices":[{"message":{"content":"done"},"finish_reason":"stop"}]}}
	}`))
	writeCustomer2TestCall(t, geminiDir, "001.json", []byte(`{
		"session_id":"sess_gemini",
		"request_id":"req_gemini",
		"request":{"model":"gemini-3-pro","contents":[
			{"role":"user","parts":[{"text":"<task>Fix Gemini bug</task>"}]},
			{"role":"user","parts":[{"text":"u2"}]},
			{"role":"user","parts":[{"text":"u3"}]},
			{"role":"user","parts":[{"text":"u4"}]},
			{"role":"user","parts":[{"text":"u5"}]}
		]},
		"response":{"response_data":{"candidates":[{"content":{"parts":[{"text":"done"}]}}]}}
	}`))

	tc := &TrajectoryCollector{dir: dir}
	res, err := tc.ExportCustomer2(123)
	if err != nil {
		t.Fatalf("ExportCustomer2 error: %v", err)
	}
	if res.ExportedSubSessions != 2 {
		t.Fatalf("expected 2 exported sessions, got %d, rejects=%v", res.ExportedSubSessions, res.RejectReasons)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "gpt-5", "sessions", "sess_gpt")); err != nil {
		t.Fatalf("gpt source dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "gemini-3", "sessions", "sess_gemini")); err != nil {
		t.Fatalf("gemini source dir missing: %v", err)
	}
}

func TestCustomer2ExportsOpenAIAndGeminiStreamEvents(t *testing.T) {
	dir := t.TempDir()
	openaiDir := filepath.Join(dir, openaiSessionsSubDir, "sess_gpt_stream")
	geminiDir := filepath.Join(dir, geminiSessionsSubDir, "sess_gemini_stream")
	writeCustomer2TestCall(t, openaiDir, "001.json", []byte(`{
		"session_id":"sess_gpt_stream",
		"request_id":"req_gpt_stream",
		"request":{"model":"gpt-5.1","messages":[
			{"role":"user","content":"<task>Fix GPT stream bug</task>"},
			{"role":"user","content":"u2"},
			{"role":"user","content":"u3"},
			{"role":"user","content":"u4"},
			{"role":"user","content":"u5"}
		]},
		"response":{"response_data":{"stream":true,"events":[{"choices":[{"delta":{"content":"done"}}]}]}}
	}`))
	writeCustomer2TestCall(t, geminiDir, "001.json", []byte(`{
		"session_id":"sess_gemini_stream",
		"request_id":"req_gemini_stream",
		"request":{"model":"gemini-3-pro","contents":[
			{"role":"user","parts":[{"text":"<task>Fix Gemini stream bug</task>"}]},
			{"role":"user","parts":[{"text":"u2"}]},
			{"role":"user","parts":[{"text":"u3"}]},
			{"role":"user","parts":[{"text":"u4"}]},
			{"role":"user","parts":[{"text":"u5"}]}
		]},
		"response":{"response_data":{"stream":true,"events":[{"candidates":[{"content":{"parts":[{"text":"done"}]}}]}]}}
	}`))

	tc := &TrajectoryCollector{dir: dir}
	res, err := tc.ExportCustomer2(123)
	if err != nil {
		t.Fatalf("ExportCustomer2 error: %v", err)
	}
	if res.ExportedSubSessions != 2 {
		t.Fatalf("expected 2 stream exported sessions, got %d, rejects=%v", res.ExportedSubSessions, res.RejectReasons)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "gpt-5", "sessions", "sess_gpt_stream")); err != nil {
		t.Fatalf("gpt stream source dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "gemini-3", "sessions", "sess_gemini_stream")); err != nil {
		t.Fatalf("gemini stream source dir missing: %v", err)
	}
}

func TestCustomer3ExportsByModelDirectory(t *testing.T) {
	dir := t.TempDir()
	sessDir := filepath.Join(dir, "sessions", "sess_customer3")
	for i := 1; i <= 5; i++ {
		writeCustomer2TestCall(t, sessDir, fmt.Sprintf("%03d.json", i), []byte(fmt.Sprintf(`{
			"session_id":"sess_customer3",
			"request_id":"req_%d",
			"request":{
				"model":"claude-opus-4-8-20260623",
				"tools":[{"name":"Read"},{"name":"Edit"},{"name":"Bash"}],
				"messages":[{"role":"user","content":[{"type":"text","text":"<task>Fix customer3 export</task>"}]}]
			},
			"response":{"response_data":{"stop_reason":"end_turn","content":[{"type":"text","text":"done"}]}}
		}`, i)))
	}

	tc := &TrajectoryCollector{dir: dir}
	res, err := tc.ExportCustomer3()
	if err != nil {
		t.Fatalf("ExportCustomer3 error: %v", err)
	}
	if res.NewExported != 1 {
		t.Fatalf("expected 1 customer3 export, got %d", res.NewExported)
	}
	if _, err := os.Stat(filepath.Join(dir, "by-model", "claude-opus-4-8", "sessions", "sess_customer3")); err != nil {
		t.Fatalf("customer3 model output dir missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "exports_customer3")); !os.IsNotExist(err) {
		t.Fatalf("legacy exports_customer3 dir should not be created, err=%v", err)
	}
}

func TestValidateSessionR1toR6Reject(t *testing.T) {
	// single user turn, no tool use -> should reject (R1/R3).
	req := gjson.Parse(`{"tools":[{"name":"x"}]}`)
	msgs := gjson.Parse(`[{"role":"user","content":"hi"}]`)
	resp := gjson.Parse(`{"content":[{"type":"text","text":"hello"}]}`)
	if reason := validateSessionR1toR6(req, msgs, resp); reason == "" {
		t.Fatal("expected rejection for trivial session")
	}
}

func TestSessionHashOpenAI(t *testing.T) {
	// 顶层 user 字段优先且稳定。
	withUser := []byte(`{"user":"u-123","messages":[{"role":"user","content":"a"}]}`)
	h1 := sessionHashOpenAI(withUser)
	h2 := sessionHashOpenAI([]byte(`{"user":"u-123","messages":[{"role":"user","content":"different"}]}`))
	if h1 == "" || h1 != h2 {
		t.Fatalf("top-level user should dominate and be stable: %q vs %q", h1, h2)
	}
	// 无 user 时用 system+首条 user 摘要；字符串与数组两种 content 都能取文本。
	strContent := []byte(`{"messages":[{"role":"system","content":"sys"},{"role":"user","content":"hi"}]}`)
	arrContent := []byte(`{"messages":[{"role":"system","content":[{"type":"text","text":"sys"}]},{"role":"user","content":[{"type":"text","text":"hi"}]}]}`)
	if sessionHashOpenAI(strContent) != sessionHashOpenAI(arrContent) {
		t.Fatal("string and array content with same text should hash equal")
	}
	// 空请求返回空串，交给 orUUID 兜底。
	if sessionHashOpenAI([]byte(`{}`)) != "" {
		t.Fatal("no signals should return empty")
	}
}

func TestPackOpenAIStreamEvents(t *testing.T) {
	events := []string{
		`{"choices":[{"delta":{"content":"Hel"}}]}`,
		`{"choices":[{"delta":{"content":"lo"}}]}`,
		`[DONE]`, // 应被跳过
		``,       // 应被跳过
	}
	out := packOpenAIStreamEvents(events)
	root := gjson.ParseBytes(out)
	if !root.Get("stream").Bool() {
		t.Fatalf("stream flag missing: %s", out)
	}
	arr := root.Get("events").Array()
	if len(arr) != 2 {
		t.Fatalf("expected 2 events ([DONE]/empty skipped), got %d: %s", len(arr), out)
	}
	if arr[0].Get("choices.0.delta.content").String() != "Hel" {
		t.Fatalf("first event content wrong: %s", arr[0].Raw)
	}
}

// TestWriteOpenAIEndToEnd 验证 OpenAI 原样落盘整链：writeOpenAI 写到
// collected/{family}/{model}/ + 该目录 manifest，且不再生成根 manifest / jsonl / 旧 sessions_openai。
func TestWriteOpenAIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	tc := &TrajectoryCollector{
		dir:      dir,
		enabled:  true,
		redact:   true,
		writeSem: make(chan struct{}, 4),
	}

	rec := &trajectoryTopRecord{
		SessionID: "sess_openai_test",
		RequestID: "req_1",
		Timestamp: "2026-06-23T10:00:00.000Z",
		model:     "gpt-4o",
		format:    formatOpenAI,
		Request:   []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`),
		Response:  trajectoryResponseWrap{ResponseData: []byte(`{"choices":[{"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1}}`)},
	}
	if err := tc.writeOpenAI(rec); err != nil {
		t.Fatalf("writeOpenAI error: %v", err)
	}

	// 1) 落在 collected/gpt/gpt-4o/sessions/ 下，不在旧 sessions_openai/、不在 Claude sessions/ 下。
	openaiSessDir := filepath.Join(collectModelSessionsDir(dir, "gpt-4o", formatOpenAI), "sess_openai_test")
	files, _ := os.ReadDir(openaiSessDir)
	if len(files) != 1 {
		t.Fatalf("expected 1 call file under %s, got %d", openaiSessDir, len(files))
	}
	if _, err := os.Stat(filepath.Join(dir, openaiSessionsSubDir)); !os.IsNotExist(err) {
		t.Fatal("legacy sessions_openai/ must NOT be created")
	}
	if _, err := os.Stat(filepath.Join(dir, "sessions")); !os.IsNotExist(err) {
		t.Fatal("legacy Claude sessions/ dir must NOT be created")
	}

	// 2) 文件内容是 OpenAI 原生结构，原样保存。
	data, _ := os.ReadFile(filepath.Join(openaiSessDir, files[0].Name()))
	root := gjson.ParseBytes(data)
	if root.Get("response.response_data.choices.0.finish_reason").String() != "stop" {
		t.Fatalf("OpenAI finish_reason not preserved: %s", data)
	}
	if root.Get("request.model").String() != "gpt-4o" {
		t.Fatalf("request model not preserved: %s", data)
	}

	// 3) manifest 落在该 family/model 目录下；不再有根 manifest / jsonl。
	mfPath := collectModelManifestPath(dir, "gpt-4o", formatOpenAI)
	mf, err := os.ReadFile(mfPath)
	if err != nil {
		t.Fatalf("per-model manifest missing: %v", err)
	}
	if gjson.GetBytes(mf, "call_count").Int() != 1 || gjson.GetBytes(mf, "session_count").Int() != 1 {
		t.Fatalf("manifest counts wrong: %s", mf)
	}
	if _, err := os.Stat(filepath.Join(dir, "all_calls_openai.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("all_calls_openai.jsonl should NOT be created, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatal("root manifest.json must NOT be created")
	}

	// 4) 同 request_id 再写一次：manifest 幂等，不重复计数。
	if err := tc.writeOpenAI(rec); err != nil {
		t.Fatalf("second writeOpenAI error: %v", err)
	}
	mf2, _ := os.ReadFile(mfPath)
	if gjson.GetBytes(mf2, "call_count").Int() != 1 {
		t.Fatalf("manifest should be idempotent on same request_id, got count %d", gjson.GetBytes(mf2, "call_count").Int())
	}
}

// TestSubmitOpenAIAsyncWritesAndCounts 验证 SubmitOpenAI 异步路径：能落盘且 statOpenAISaved 递增。
func TestSubmitOpenAIAsyncWritesAndCounts(t *testing.T) {
	dir := t.TempDir()
	tc := &TrajectoryCollector{dir: dir, enabled: true, redact: true, writeSem: make(chan struct{}, 4)}
	cap := &trajectoryCapture{
		sessionID:   "sess_async",
		requestID:   "req_async_1",
		model:       "gpt-4o",
		format:      formatOpenAI,
		timestamp:   time.Now().UTC(),
		requestBody: []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`),
	}
	tc.SubmitOpenAI(cap, []byte(`{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`))

	// 等异步 goroutine 落盘（写令牌释放后即完成）。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if tc.statOpenAISaved.Load() == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if tc.statOpenAISaved.Load() != 1 {
		t.Fatalf("expected statOpenAISaved=1, got %d", tc.statOpenAISaved.Load())
	}
	st := tc.Stats()
	if st.OpenAISaved != 1 || st.OpenAIDiskCallCount != 1 {
		t.Fatalf("stats wrong: OpenAISaved=%d OpenAIDiskCallCount=%d", st.OpenAISaved, st.OpenAIDiskCallCount)
	}
}

// TestSubmitNativeNoFiltering 验证纯采集去过滤：合法 JSON（哪怕结构极简）也会被原样留存，
// 仅非法 JSON 才不落盘。
func TestSubmitNativeNoFiltering(t *testing.T) {
	dir := t.TempDir()
	tc := &TrajectoryCollector{dir: dir, enabled: true, writeSem: make(chan struct{}, 4)}
	cap := &trajectoryCapture{
		sessionID:   "s1",
		requestID:   "r1",
		model:       "gpt-4o",
		format:      formatOpenAI,
		timestamp:   time.Now().UTC(),
		requestBody: []byte(`{"model":"gpt-4o"}`),
	}
	// 结构极简但合法 JSON（无 choices/events）→ 不再过滤，应落盘。
	tc.SubmitOpenAI(cap, []byte(`{"foo":"bar"}`))
	wantDir := filepath.Join(collectModelSessionsDir(dir, "gpt-4o", formatOpenAI), "s1")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if files, _ := os.ReadDir(wantDir); len(files) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if files, _ := os.ReadDir(wantDir); len(files) != 1 {
		t.Fatalf("minimal valid-JSON response should be kept (no filtering), got %d files in %s", len(files), wantDir)
	}

	// 非法 JSON → 完整性底线拒收，不落盘。
	cap2 := &trajectoryCapture{
		sessionID:   "s2",
		requestID:   "r2",
		model:       "gpt-4o",
		format:      formatOpenAI,
		timestamp:   time.Now().UTC(),
		requestBody: []byte(`{"model":"gpt-4o"}`),
	}
	tc.SubmitGemini(cap2, []byte(`{not json`))
	time.Sleep(50 * time.Millisecond)
	bad := filepath.Join(collectModelSessionsDir(dir, "gpt-4o", formatGemini), "s2")
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatal("invalid JSON must not be persisted")
	}
}

// TestManifestConcurrentSubmitCountConsistency 并发提交压测：Claude 与 OpenAI 同时落到
// 同一 family（gpt：用 gpt 模型名走 Claude 端点 + 真 OpenAI 请求）下不同 model 目录，
// 验证 manifest 读改写串行化、call_count 与落盘文件数一致、无丢计数/损坏。
func TestManifestConcurrentSubmitCountConsistency(t *testing.T) {
	dir := t.TempDir()
	const n = 40
	// 设置足够大的 writeSem，避免并发超限丢弃（测试 manifest 串行化一致性，非压力测试）。
	tc := &TrajectoryCollector{dir: dir, enabled: true, redact: true, writeSem: make(chan struct{}, 2*n)}

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(2)
		idx := i
		// 真 OpenAI 请求 → collected/gpt/gpt-5/
		go func() {
			defer wg.Done()
			cap := &trajectoryCapture{
				sessionID: "oai", requestID: fmt.Sprintf("oai_%d", idx),
				model: "gpt-5", format: formatOpenAI, timestamp: time.Now().UTC(),
				requestBody: []byte(`{"model":"gpt-5","messages":[{"role":"user","content":"hi"}]}`),
			}
			tc.SubmitOpenAI(cap, []byte(`{"choices":[{"message":{"content":"ok"}}]}`))
		}()
		// gpt 模型名走 Claude 端点 → 也归 family=gpt（但 model=gpt-4o，不同 manifest）
		go func() {
			defer wg.Done()
			cap := &trajectoryCapture{
				sessionID: "cc", requestID: fmt.Sprintf("cc_%d", idx),
				model: "gpt-4o", format: formatClaude, timestamp: time.Now().UTC(),
				requestBody: []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`),
			}
			tc.Submit(cap, []byte(`{"content":[{"type":"text","text":"ok"}]}`))
		}()
	}
	wg.Wait()

	// 等异步落盘收敛：saved 是 Claude+native 总和，oaiSaved 只计 native，所以总数 = saved。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		saved := tc.statSaved.Load()
		failed := tc.statSaveFailed.Load()
		if tc.statSubmitted.Load() >= 2*n && saved+failed >= 2*n {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if dropped := tc.statDropped.Load(); dropped > 0 {
		t.Fatalf("dropped %d submissions (writeSem too small for test)", dropped)
	}

	// 再给 goroutine 一点时间彻底释放文件句柄（Windows 文件锁）。
	time.Sleep(100 * time.Millisecond)

	check := func(model, format string, wantCalls int) {
		mfPath := collectModelManifestPath(dir, model, format)
		data, err := os.ReadFile(mfPath)
		if err != nil {
			t.Fatalf("manifest missing for %s: %v", model, err)
		}
		gotCalls := int(gjson.GetBytes(data, "call_count").Int())
		files, _ := os.ReadDir(filepath.Join(collectModelSessionsDir(dir, model, format), recSessionFor(model)))
		if gotCalls != wantCalls {
			t.Errorf("%s manifest call_count=%d want %d (saved=%d oaisaved=%d failed=%d)",
				model, gotCalls, wantCalls, tc.statSaved.Load(), tc.statOpenAISaved.Load(), tc.statSaveFailed.Load())
		}
		if len(files) != wantCalls {
			t.Errorf("%s on-disk call files=%d want %d", model, len(files), wantCalls)
		}
	}
	check("gpt-5", formatOpenAI, n)
	check("gpt-4o", formatClaude, n)
}

func recSessionFor(model string) string {
	if model == "gpt-5" {
		return "oai"
	}
	return "cc"
}
