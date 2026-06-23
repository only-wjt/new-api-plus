package trajectory

// customer3.go
// 客户3 交付导出器：按客户3 标准从已落盘 sessions/ 筛选并「原样复制」到独立目录。
//   - CLI/claude-code、session 聚合、step>=N（默认5）、session 内无报错、
//     末轮不中断、assistant 有 think 或 content、模型 opus-4-8 以上。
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
	customer3SubDir    = "exports_customer3" // 独立产物目录
	customer3StateFile = "customer3_state.json"
	customer3ModelMark = "opus-4-8" // 蒸馏模型门槛：opus4.8 以上
)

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
	outDir := filepath.Join(tc.dir, customer3SubDir)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建客户3 目录失败: %w", err)
	}

	res := &Customer3ExportResult{OutputDir: outDir, MinStep: minStep}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sid := e.Name()
		res.Scanned++
		if _, done := state.Exported[sid]; done {
			res.Skipped++
			continue
		}
		step, ok := tc.evalCustomer3(filepath.Join(sessRoot, sid), minStep)
		if !ok {
			res.Rejected++
			continue
		}
		// 原样复制整个 session 目录到 exports_customer3/{sid}/
		if err := copyDir(filepath.Join(sessRoot, sid), filepath.Join(outDir, sanitizePathSegment(sid))); err != nil {
			tlog("customer3 copy failed: session=%s err=%v", sid, err)
			continue
		}
		state.Exported[sid] = step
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
// 标准：模型 opus-4-8+；step(assistant 轮数)>=minStep；无报错；末轮不中断；末轮有 think 或 content。
func (tc *TrajectoryCollector) evalCustomer3(sessionDir string, minStep int) (int, bool) {
	files := tc.listSessionCallFiles(sessionDir)
	if len(files) == 0 {
		return 0, false
	}
	lastData, err := os.ReadFile(files[len(files)-1])
	if err != nil || !gjson.ValidBytes(lastData) {
		return 0, false
	}
	root := gjson.ParseBytes(lastData)
	req := root.Get("request")
	rd := root.Get("response.response_data")

	// 模型门槛：opus-4-8 以上
	model := strings.ToLower(req.Get("model").String())
	if !strings.Contains(model, customer3ModelMark) {
		return 0, false
	}

	// step = 历史 assistant 轮数 + 末轮回复
	msgs := req.Get("messages")
	if !msgs.IsArray() {
		return 0, false
	}
	step := 1 // 末轮 response 算 1 轮
	hasErr := false
	for _, m := range msgs.Array() {
		role := m.Get("role").String()
		if role == "assistant" {
			step++
		}
		if role == "user" {
			m.Get("content").ForEach(func(_, b gjson.Result) bool {
				if b.Get("type").String() == "tool_result" && b.Get("is_error").Bool() {
					hasErr = true
					return false
				}
				return true
			})
		}
	}
	if step < minStep {
		return step, false
	}
	if hasErr {
		return step, false
	}

	// 末轮不中断：stop_reason 必须正常结束
	switch rd.Get("stop_reason").String() {
	case "end_turn", "tool_use", "stop_sequence":
	default:
		return step, false
	}

	// 末轮 assistant 有 think 或 content（thinking 或 text 块）
	hasTC := false
	rd.Get("content").ForEach(func(_, b gjson.Result) bool {
		t := b.Get("type").String()
		if t == "thinking" || t == "text" {
			hasTC = true
			return false
		}
		return true
	})
	if !hasTC {
		return step, false
	}
	return step, true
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
		OutputDir: filepath.Join(tc.dir, customer3SubDir),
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
