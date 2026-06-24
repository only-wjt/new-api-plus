package trajectory

// customer3.go
// 客户3 交付导出器：按客户3 标准从已落盘 sessions/ 筛选并「原样复制」到独立目录。
//   - CLI/claude-code 场景、session 聚合、step(=call 数)>=N（默认5）、
//     session 内无 API error、无 tool_result.is_error、末轮 stop_reason==end_turn、
//     【每个】assistant response 都含 thinking 或 text、模型 opus-4-8 以上。
//   - 判定口径与客户漏斗严格对齐（详见 evalCustomer3 注释）。
//   - 增量：已导出的 session 记录在 customer3_state.json，下次跳过。
//   - 完全旁路、异步定时执行，绝不阻塞线上接口。

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/tidwall/gjson"
)

const (
	customer3StateFile = "customer3_state.json"
	customer3ModelMark = "opus-4-8" // 蒸馏模型门槛：opus4.8 以上
)

// customer3CLITools claude-code/CLI coding-agent 的标志性工具名（命中阈值数即判定为 CLI 场景）。
var customer3CLITools = map[string]struct{}{
	"Read": {}, "Edit": {}, "Write": {}, "Bash": {}, "Glob": {}, "Grep": {}, "TodoWrite": {},
}

const customer3CLIToolHits = 3 // 命中以上数量的 CLI 工具即视为 CLI 场景

var customer3Mu sync.Mutex // 串行化导出，避免定时与手动触发并发

// Customer3ExportResult 一次导出结果摘要。
type Customer3ExportResult struct {
	Scanned     int    `json:"scanned"`      // 扫描 session 数
	NewExported int    `json:"new_exported"` // 本次新导出数
	Skipped     int    `json:"skipped"`      // 已导出跳过数
	Rejected    int    `json:"rejected"`     // 不合格数
	Step5Total  int    `json:"step5_total"`  // 累计 step>=5 已导出
	Step20Total int    `json:"step20_total"` // 累计 step>=20 已导出
	OutputDir   string `json:"output_dir"`
	MinStep     int    `json:"min_step"`
}

// customer3State customer3_state.json：记录已导出 session 及其 step，用于增量与分档统计。
type customer3State struct {
	UpdatedAt string         `json:"updated_at"`
	Exported  map[string]int `json:"exported"` // session_id -> step（assistant 轮数）
}

// ExportCustomer3 执行一次客户3 增量导出（手动触发或定时调用）。
func (tc *TrajectoryCollector) ExportCustomer3() (*Customer3ExportResult, error) {
	if tc == nil {
		return nil, fmt.Errorf("collector 未初始化")
	}
	customer3Mu.Lock()
	defer customer3Mu.Unlock()

	cfg := system_setting.GetCustomer3ExportSetting()
	minStep := cfg.MinStep
	if minStep <= 0 {
		minStep = 5
	}

	sessRoot := filepath.Join(tc.dir, "sessions")
	entries, err := os.ReadDir(sessRoot)
	if err != nil {
		return nil, fmt.Errorf("读取 sessions 目录失败: %w", err)
	}

	state := tc.loadCustomer3State()
	outRoot := filepath.Join(tc.dir, byModelSubDir)
	if err := os.MkdirAll(outRoot, 0o755); err != nil {
		return nil, fmt.Errorf("创建交付目录失败: %w", err)
	}

	res := &Customer3ExportResult{OutputDir: outRoot, MinStep: minStep}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sid := e.Name()
		res.Scanned++
		step, model, ok := tc.evalCustomer3(filepath.Join(sessRoot, sid), minStep)
		if !ok {
			res.Rejected++
			continue
		}
		stateKey := customer3StateKey(sid, model)
		if _, done := state.Exported[stateKey]; done {
			res.Skipped++
			continue
		}
		if _, done := state.Exported[sid]; done {
			res.Skipped++
			continue
		}
		outDir := modelSessionsDir(tc.dir, model)
		// 原样复制整个 session 目录到 by-model/{model}/sessions/{sid}/。
		if err := copyDir(filepath.Join(sessRoot, sid), filepath.Join(outDir, sanitizePathSegment(sid))); err != nil {
			tlog("customer3 copy failed: session=%s model=%s err=%v", sid, model, err)
			continue
		}
		state.Exported[stateKey] = step
		res.NewExported++
	}

	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	tc.saveCustomer3State(state)

	for _, step := range state.Exported {
		if step >= 5 {
			res.Step5Total++
		}
		if step >= 20 {
			res.Step20Total++
		}
	}

	tlog("customer3 export done: scanned=%d new=%d skipped=%d rejected=%d step5=%d step20=%d",
		res.Scanned, res.NewExported, res.Skipped, res.Rejected, res.Step5Total, res.Step20Total)
	return res, nil
}

// evalCustomer3 判断单个 session 是否满足客户3 标准；返回 (step, 是否合格)。
// step = session 内 call 数（即客户口径的 request_count，claude-code 一问一答各算一次请求）。
//
// 判定顺序与客户漏斗严格对齐（任一不过即淘汰）：
//  1. step(call 数) >= minStep
//  2. 末轮模型含 opus-4-8
//  3. 末轮 stop_reason == end_turn（只认正常收尾，tool_use/stop_sequence 一律不算）
//  4. 无 tool_result.is_error（看末 call 的完整历史 messages）
//  5. CLI/coding-agent 场景（任一 call 的 system 头含 claude code 标记，或工具集命中 CLI 工具）
//  6. 无 API error（任一 call 缺 response_data 或带 error 即判错）
//  7. 【每个】assistant response 都含 thinking 或 text 块
//
// 性能：先用末 call 的廉价条件(1~4)快速淘汰，通过后才遍历全部 call 做(5~7)。
func (tc *TrajectoryCollector) evalCustomer3(sessionDir string, minStep int) (int, string, bool) {
	files := tc.listSessionCallFiles(sessionDir)
	step := len(files) // call 数 = request_count
	if step < minStep {
		return step, "", false
	}

	// ---- 廉价条件：只读末 call ----
	lastData, err := os.ReadFile(files[len(files)-1])
	if err != nil || !gjson.ValidBytes(lastData) {
		return step, "", false
	}
	root := gjson.ParseBytes(lastData)
	req := root.Get("request")
	rd := root.Get("response.response_data")
	model := strings.TrimSpace(req.Get("model").String())

	// 2) 模型门槛：opus-4-8 以上
	if !strings.Contains(strings.ToLower(model), customer3ModelMark) {
		return step, model, false
	}
	// 3) 末轮 stop_reason 只认 end_turn
	if rd.Get("stop_reason").String() != "end_turn" {
		return step, model, false
	}
	// 4) 无 tool_result.is_error（末 call 的 messages 含完整历史）
	hasToolErr := false
	req.Get("messages").ForEach(func(_, m gjson.Result) bool {
		if m.Get("role").String() != "user" {
			return true
		}
		m.Get("content").ForEach(func(_, b gjson.Result) bool {
			if b.Get("type").String() == "tool_result" && b.Get("is_error").Bool() {
				hasToolErr = true
				return false
			}
			return true
		})
		return !hasToolErr
	})
	if hasToolErr {
		return step, model, false
	}

	// ---- 昂贵条件：遍历全部 call（5~7） ----
	isCLI := false
	for _, fp := range files {
		data, err := os.ReadFile(fp)
		if err != nil || !gjson.ValidBytes(data) {
			return step, model, false // 读不出/坏 JSON 视为不合格
		}
		c := gjson.ParseBytes(data)
		creq := c.Get("request")
		cresp := c.Get("response")
		crd := cresp.Get("response_data")

		// 6) 无 API error：缺 response_data 或带 error
		if !crd.Exists() || cresp.Get("error").Exists() {
			return step, model, false
		}
		// 7) 每个 response 都含 thinking 或 text
		hasTC := false
		crd.Get("content").ForEach(func(_, b gjson.Result) bool {
			if t := b.Get("type").String(); t == "thinking" || t == "text" {
				hasTC = true
				return false
			}
			return true
		})
		if !hasTC {
			return step, model, false
		}
		// 5) CLI 场景：任一 call 命中即可
		if !isCLI && customer3IsCLICall(creq) {
			isCLI = true
		}
	}
	if !isCLI {
		return step, model, false
	}
	return step, model, true
}

// customer3IsCLICall 判断单个 call 是否来自 CLI/coding-agent：
// system 提示词含 claude-code 标记（cc_version / "you are claude code" / "claude code"），
// 或工具集命中 customer3CLIToolHits 个以上 CLI 工具。
func customer3IsCLICall(req gjson.Result) bool {
	// system 头（字符串或 block 数组）
	var sb strings.Builder
	sys := req.Get("system")
	if sys.Type == gjson.String {
		sb.WriteString(sys.String())
	} else {
		sys.ForEach(func(_, b gjson.Result) bool {
			sb.WriteString(b.Get("text").String())
			sb.WriteString("\n")
			return true
		})
	}
	blob := strings.ToLower(sb.String())
	if strings.Contains(blob, "cc_version") ||
		strings.Contains(blob, "you are claude code") ||
		strings.Contains(blob, "claude code") {
		return true
	}
	// 工具集命中数
	hits := 0
	req.Get("tools").ForEach(func(_, t gjson.Result) bool {
		if _, ok := customer3CLITools[t.Get("name").String()]; ok {
			hits++
			if hits >= customer3CLIToolHits {
				return false
			}
		}
		return true
	})
	return hits >= customer3CLIToolHits
}

func customer3StateKey(sid, model string) string {
	return sanitizePathSegment(sid) + "\x00" + canonicalTrajectoryModel(model)
}

// loadCustomer3State 读取增量状态。
func (tc *TrajectoryCollector) loadCustomer3State() *customer3State {
	st := &customer3State{Exported: map[string]int{}}
	path := filepath.Join(tc.dir, customer3StateFile)
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		_ = common.Unmarshal(data, st)
		if st.Exported == nil {
			st.Exported = map[string]int{}
		}
	}
	return st
}

// saveCustomer3State 原子写增量状态。
func (tc *TrajectoryCollector) saveCustomer3State(st *customer3State) {
	path := filepath.Join(tc.dir, customer3StateFile)
	out, err := common.MarshalNoEscapeIndent(st)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// Customer3Stats 返回累计统计（供前端展示，不触发导出）。
func (tc *TrajectoryCollector) Customer3Stats() *Customer3ExportResult {
	if tc == nil {
		return &Customer3ExportResult{}
	}
	customer3Mu.Lock()
	state := tc.loadCustomer3State()
	customer3Mu.Unlock()
	res := &Customer3ExportResult{
		OutputDir: filepath.Join(tc.dir, byModelSubDir),
		MinStep:   system_setting.GetCustomer3ExportSetting().MinStep,
	}
	for _, step := range state.Exported {
		if step >= 5 {
			res.Step5Total++
		}
		if step >= 20 {
			res.Step20Total++
		}
	}
	return res
}

// StartCustomer3ExportTask 启动客户3 定时导出后台任务（异步，不阻塞主链路）。
// 频率/开关由前端配置（customer3_export_setting）控制：每分钟检查一次配置，
// 到达间隔且开关开启时执行一次增量导出。配置改动即时生效。
func StartCustomer3ExportTask() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				tlog("customer3 task panic: %v", r)
			}
		}()
		var lastRun time.Time
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			tc := Get()
			if tc == nil {
				continue
			}
			cfg := system_setting.GetCustomer3ExportSetting()
			if !cfg.Enabled {
				continue
			}
			interval := time.Duration(cfg.IntervalHours) * time.Hour
			if interval <= 0 {
				interval = 6 * time.Hour
			}
			if !lastRun.IsZero() && time.Since(lastRun) < interval {
				continue
			}
			lastRun = time.Now()
			func() {
				defer func() {
					if r := recover(); r != nil {
						tlog("customer3 scheduled export panic: %v", r)
					}
				}()
				if _, err := tc.ExportCustomer3(); err != nil {
					tlog("customer3 scheduled export error: %v", err)
				}
			}()
		}
	}()
	tlog("customer3 export task started")
}

// copyDir 递归复制目录（仅普通文件，用于原样复制 session 目录）。
// 用流式 io.Copy，单文件再大也只占固定缓冲，避免超长会话（单 call 文件可达数十 MB）
// 全量读入内存。
func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyDir(sp, dp); err != nil {
				return err
			}
			continue
		}
		if err := copyFileStream(sp, dp); err != nil {
			return err
		}
	}
	return nil
}

// copyFileStream 流式复制单个文件。
func copyFileStream(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}
