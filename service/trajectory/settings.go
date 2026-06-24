package trajectory

// settings.go
// 轨迹采集配置：接 new-api 的 common.OptionMap（内存 map，启动从 DB options 表加载，
// 前端改后同步回内存）。7 个开关默认值在 model.InitOptionMap 注册。
// 为避免每个请求都解析 OptionMap，加 5s 缓存。

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// Settings 采集运行时配置快照。
type Settings struct {
	Enabled          bool
	AdminOnly        bool
	CollectAllModels bool
	AllowedModels    []string
	AllowedEfforts   []string
	AutoPackEnabled  bool
	InjectEnabled    bool
}

// option key 常量。
const (
	optKeyEnabled          = "trajectory_collection_enabled"
	optKeyAdminOnly        = "trajectory_admin_only"
	optKeyCollectAllModels = "trajectory_collect_all_models"
	optKeyAllowedModels    = "trajectory_allowed_models"
	optKeyAllowedEfforts   = "trajectory_allowed_efforts"
	optKeyAutoPackEnabled  = "trajectory_auto_pack_enabled"
	optKeyInjectEnabled    = "trajectory_inject_enabled"
)

var defaultTrajectoryAllowedModels = []string{"claude-opus-4-6", "claude-opus-4-7", "claude-opus-4-8"}
var defaultTrajectoryAllowedEfforts = []string{"high", "xhigh", "max"}

// 5s 缓存，避免每个请求都解析 OptionMap。
type cachedSettings struct {
	s         Settings
	expiresAt int64
}

var settingsCache atomic.Value // *cachedSettings
var settingsMu sync.Mutex

const settingsTTL = 5 * time.Second

// GetSettings 返回当前采集配置（带 5s 缓存）。
func GetSettings() Settings {
	if c, ok := settingsCache.Load().(*cachedSettings); ok && time.Now().UnixNano() < c.expiresAt {
		return cloneSettings(c.s)
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if c, ok := settingsCache.Load().(*cachedSettings); ok && time.Now().UnixNano() < c.expiresAt {
		return cloneSettings(c.s)
	}
	s := Settings{
		Enabled:          optBool(optKeyEnabled, true),
		AdminOnly:        optBool(optKeyAdminOnly, false),
		CollectAllModels: optBool(optKeyCollectAllModels, true),
		AllowedModels:    optCSV(optKeyAllowedModels, defaultTrajectoryAllowedModels),
		AllowedEfforts:   optCSV(optKeyAllowedEfforts, defaultTrajectoryAllowedEfforts),
		AutoPackEnabled:  optBool(optKeyAutoPackEnabled, false),
		InjectEnabled:    optBool(optKeyInjectEnabled, false),
	}
	settingsCache.Store(&cachedSettings{s: cloneSettings(s), expiresAt: time.Now().Add(settingsTTL).UnixNano()})
	return cloneSettings(s)
}

// InvalidateSettingsCache 前端保存设置后调用，让缓存立刻失效（不调最多 5s 自然过期）。
func InvalidateSettingsCache() { settingsCache.Store(&cachedSettings{expiresAt: 0}) }

func cloneSettings(s Settings) Settings {
	s.AllowedModels = append([]string{}, s.AllowedModels...)
	s.AllowedEfforts = append([]string{}, s.AllowedEfforts...)
	return s
}

func optBool(key string, def bool) bool {
	common.OptionMapRWMutex.RLock()
	v, ok := common.OptionMap[key]
	common.OptionMapRWMutex.RUnlock()
	if !ok || v == "" {
		return def
	}
	return v == "true"
}

func optCSV(key string, def []string) []string {
	common.OptionMapRWMutex.RLock()
	v, ok := common.OptionMap[key]
	common.OptionMapRWMutex.RUnlock()
	if !ok || strings.TrimSpace(v) == "" {
		return append([]string{}, def...)
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return append([]string{}, def...)
	}
	return out
}

// modelInScope 判断模型是否在采集范围内（双客户共用闸门）。
//   - CollectAllModels 为真 → 任意模型。
//   - 否则 → 命中 AllowedModels（Contains 匹配）。
func modelInScope(model string, s Settings) bool {
	if s.CollectAllModels {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(model))
	if lower == "" {
		return false
	}
	for _, marker := range s.AllowedModels {
		marker = strings.ToLower(strings.TrimSpace(marker))
		if marker != "" && strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
