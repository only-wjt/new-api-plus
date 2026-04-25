package service

import (
	"sync"

	"github.com/QuantumNous/new-api/common"
)

// CooldownConfig 冷却系统配置
type CooldownConfig struct {
	Enabled                 bool `json:"enabled"`
	FailThreshold           int  `json:"fail_threshold"`
	SlowRequestThresholdSec int  `json:"slow_request_threshold_sec"` // 慢请求阈值（秒），基于 TTFB，0=禁用
	AuthCooldownSec         int  `json:"auth_cooldown_sec"`
	ServerCooldownSec       int  `json:"server_cooldown_sec"`
	TimeoutCooldownSec      int  `json:"timeout_cooldown_sec"`
	RateLimitCooldownSec    int  `json:"rate_limit_cooldown_sec"`
	SoftErrorCooldownSec    int  `json:"soft_error_cooldown_sec"`
	SlowCooldownSec         int  `json:"slow_cooldown_sec"` // 慢请求冷却时长
	MaxCooldownSec          int  `json:"max_cooldown_sec"`
	MinCooldownSec          int  `json:"min_cooldown_sec"`
	AutoBanAfterCooldowns   int  `json:"auto_ban_after_cooldowns"`
}

var cooldownConfig *CooldownConfig
var cooldownConfigLock sync.RWMutex

// 默认冷却配置
func defaultCooldownConfig() *CooldownConfig {
	return &CooldownConfig{
		Enabled:                 true,
		FailThreshold:           3,
		SlowRequestThresholdSec: 0, // 默认禁用（0=不判定慢请求）
		AuthCooldownSec:         120,
		ServerCooldownSec:       60,
		TimeoutCooldownSec:      30,
		RateLimitCooldownSec:    60,
		SoftErrorCooldownSec:    60,
		SlowCooldownSec:         30,
		MaxCooldownSec:          1800,
		MinCooldownSec:          10,
		AutoBanAfterCooldowns:   0,
	}
}

// GetCooldownConfig 获取当前冷却配置
func GetCooldownConfig() *CooldownConfig {
	cooldownConfigLock.RLock()
	defer cooldownConfigLock.RUnlock()
	if cooldownConfig == nil {
		return defaultCooldownConfig()
	}
	// 返回副本
	cfg := *cooldownConfig
	return &cfg
}

// LoadCooldownConfig 从 OptionMap 加载冷却配置
func LoadCooldownConfig() {
	cooldownConfigLock.Lock()
	defer cooldownConfigLock.Unlock()

	config := defaultCooldownConfig()

	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()

	rawConfig, exists := common.OptionMap["CooldownConfig"]
	if exists && rawConfig != "" {
		var loaded CooldownConfig
		if err := common.UnmarshalJsonStr(rawConfig, &loaded); err == nil {
			// 逐字段覆盖，保留默认值作为兜底
			if loaded.FailThreshold > 0 {
				config.FailThreshold = loaded.FailThreshold
			}
			if loaded.AuthCooldownSec > 0 {
				config.AuthCooldownSec = loaded.AuthCooldownSec
			}
			if loaded.ServerCooldownSec > 0 {
				config.ServerCooldownSec = loaded.ServerCooldownSec
			}
			if loaded.TimeoutCooldownSec > 0 {
				config.TimeoutCooldownSec = loaded.TimeoutCooldownSec
			}
			if loaded.RateLimitCooldownSec > 0 {
				config.RateLimitCooldownSec = loaded.RateLimitCooldownSec
			}
			if loaded.SoftErrorCooldownSec > 0 {
				config.SoftErrorCooldownSec = loaded.SoftErrorCooldownSec
			}
			if loaded.SlowCooldownSec > 0 {
				config.SlowCooldownSec = loaded.SlowCooldownSec
			}
			if loaded.MaxCooldownSec > 0 {
				config.MaxCooldownSec = loaded.MaxCooldownSec
			}
			if loaded.MinCooldownSec > 0 {
				config.MinCooldownSec = loaded.MinCooldownSec
			}
			config.Enabled = loaded.Enabled
			config.SlowRequestThresholdSec = loaded.SlowRequestThresholdSec
			config.AutoBanAfterCooldowns = loaded.AutoBanAfterCooldowns
		} else {
			common.SysError("冷却配置解析失败: " + err.Error())
		}
	}

	cooldownConfig = config
}

// GetBaseCooldownSeconds 根据错误类别返回冷却基准秒数
func (c *CooldownConfig) GetBaseCooldownSeconds(errCategory string) int {
	switch errCategory {
	case ErrCategoryAuth:
		return c.AuthCooldownSec
	case ErrCategoryServer:
		return c.ServerCooldownSec
	case ErrCategoryTimeout:
		return c.TimeoutCooldownSec
	case ErrCategoryRateLimit:
		return c.RateLimitCooldownSec
	case ErrCategorySoftError:
		return c.SoftErrorCooldownSec
	case ErrCategorySlow:
		return c.SlowCooldownSec
	default:
		return c.ServerCooldownSec
	}
}

// 错误类别常量
const (
	ErrCategoryAuth      = "auth"
	ErrCategoryServer    = "server"
	ErrCategoryTimeout   = "timeout"
	ErrCategoryRateLimit = "rate_limit"
	ErrCategorySoftError = "soft_error"
	ErrCategorySlow      = "slow_request"
	ErrCategoryUnknown   = "unknown"
)

// ClassifyRelayError 根据 HTTP 状态码分类错误
func ClassifyRelayError(statusCode int) string {
	switch {
	case statusCode == 401 || statusCode == 403:
		return ErrCategoryAuth
	case statusCode == 429:
		return ErrCategoryRateLimit
	case statusCode == 408 || statusCode == 504:
		return ErrCategoryTimeout
	case statusCode >= 500:
		return ErrCategoryServer
	default:
		return ErrCategoryUnknown
	}
}
