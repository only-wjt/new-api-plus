package trajectory

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tidwall/gjson"
)

func TestModelInScope(t *testing.T) {
	all := Settings{CollectAllModels: true}
	if !modelInScope("anything", all) {
		t.Fatal("collect all should match any model")
	}
	s := Settings{AllowedModels: []string{"claude-opus-4-6", "claude-opus-4-7"}}
	if !modelInScope("claude-opus-4-6-20250101", s) {
		t.Fatal("should match by Contains")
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

func TestQualityCheckResponse(t *testing.T) {
	good := []byte(`{"stop_reason":"end_turn","content":[{"type":"text","text":"hi"}]}`)
	if r := qualityCheckResponse(good); r != "" {
		t.Fatalf("expected pass, got %q", r)
	}
	// thinking without signature -> reject
	badThink := []byte(`{"stop_reason":"end_turn","content":[{"type":"thinking","thinking":"abc","signature":""}]}`)
	if r := qualityCheckResponse(badThink); r != "no_signature" {
		t.Fatalf("expected no_signature, got %q", r)
	}
	// bad stop_reason
	badStop := []byte(`{"stop_reason":"","content":[]}`)
	if r := qualityCheckResponse(badStop); r != "bad_stop_reason" {
		t.Fatalf("expected bad_stop_reason, got %q", r)
	}
	// tool_use mid-turn is valid for persistence
	toolUse := []byte(`{"stop_reason":"tool_use","content":[{"type":"text","text":"ok"}]}`)
	if r := qualityCheckResponse(toolUse); r != "" {
		t.Fatalf("tool_use should pass quality, got %q", r)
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

func TestInjectForCollection(t *testing.T) {	// adaptive on non-4.7 opus -> enabled + budget; summary appended.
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

// TestWriteOpenAIEndToEnd 验证 OpenAI 原样落盘整链：writeOpenAI 写出独立目录 +
// 独立 manifest/jsonl，且不污染 Claude 的 sessions/manifest.json。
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
		Request:   []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`),
		Response:  trajectoryResponseWrap{ResponseData: []byte(`{"choices":[{"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1}}`)},
	}
	if err := tc.writeOpenAI(rec); err != nil {
		t.Fatalf("writeOpenAI error: %v", err)
	}

	// 1) 落在 sessions_openai/ 下，不在 Claude 的 sessions/ 下。
	openaiSessDir := filepath.Join(dir, openaiSessionsSubDir, "sess_openai_test")
	files, _ := os.ReadDir(openaiSessDir)
	if len(files) != 1 {
		t.Fatalf("expected 1 call file under sessions_openai, got %d", len(files))
	}
	if _, err := os.Stat(filepath.Join(dir, "sessions")); !os.IsNotExist(err) {
		t.Fatal("Claude sessions/ dir must NOT be created by OpenAI write")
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

	// 3) 独立 manifest_openai.json / all_calls_openai.jsonl 存在，Claude 的 manifest.json 不存在。
	mf, err := os.ReadFile(filepath.Join(dir, openaiManifestFile))
	if err != nil {
		t.Fatalf("manifest_openai.json missing: %v", err)
	}
	if gjson.GetBytes(mf, "call_count").Int() != 1 || gjson.GetBytes(mf, "session_count").Int() != 1 {
		t.Fatalf("manifest counts wrong: %s", mf)
	}
	if _, err := os.Stat(filepath.Join(dir, "all_calls_openai.jsonl")); err != nil {
		t.Fatalf("all_calls_openai.jsonl missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatal("Claude manifest.json must NOT be created by OpenAI write")
	}

	// 4) 同 request_id 再写一次：manifest 幂等，不重复计数。
	if err := tc.writeOpenAI(rec); err != nil {
		t.Fatalf("second writeOpenAI error: %v", err)
	}
	mf2, _ := os.ReadFile(filepath.Join(dir, openaiManifestFile))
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

// TestSubmitOpenAIRejectsNonOpenAI 验证极轻校验：无 choices/events 的响应不落盘。
func TestSubmitOpenAIRejectsNonOpenAI(t *testing.T) {
	dir := t.TempDir()
	tc := &TrajectoryCollector{dir: dir, enabled: true, writeSem: make(chan struct{}, 4)}
	cap := &trajectoryCapture{
		sessionID:   "s1",
		requestID:   "r1",
		format:      formatOpenAI,
		timestamp:   time.Now().UTC(),
		requestBody: []byte(`{"model":"gpt-4o"}`),
	}
	// 不含 choices 也不含 events -> 直接返回，不写盘。
	tc.SubmitOpenAI(cap, []byte(`{"foo":"bar"}`))
	// 给异步 goroutine 一点时间（实际此处同步返回，不会起 goroutine）。
	var wg sync.WaitGroup
	wg.Wait()
	if _, err := os.Stat(filepath.Join(dir, openaiSessionsSubDir)); !os.IsNotExist(err) {
		t.Fatal("non-OpenAI response should not create any output")
	}
}
