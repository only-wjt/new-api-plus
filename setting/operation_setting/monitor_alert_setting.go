package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// MonitorAlertSetting 监控告警配置
type MonitorAlertSetting struct {
	Enabled              bool   `json:"enabled"`
	ServerChanSendKey    string `json:"serverchan_send_key"`
	SiteName             string `json:"site_name"`
	CheckIntervalMinutes int    `json:"check_interval_minutes"`
	AlertCooldownMinutes int    `json:"alert_cooldown_minutes"`
	Timezone             string `json:"timezone"` // 时区，默认 "Asia/Shanghai"

	CPUAlertEnabled      bool `json:"cpu_alert_enabled"`
	CPUAlertThreshold    int  `json:"cpu_alert_threshold"`
	MemoryAlertEnabled   bool `json:"memory_alert_enabled"`
	MemoryAlertThreshold int  `json:"memory_alert_threshold"`
	DiskAlertEnabled     bool `json:"disk_alert_enabled"`
	DiskAlertThreshold   int  `json:"disk_alert_threshold"`

	ChannelMassFailEnabled bool `json:"channel_mass_fail_enabled"`
	ChannelMassFailCount   int  `json:"channel_mass_fail_count"`
	AllChannelDownEnabled  bool `json:"all_channel_down_enabled"`

	ErrorRateAlertEnabled bool `json:"error_rate_alert_enabled"`
	ErrorRateThreshold    int  `json:"error_rate_threshold"`
	ErrorRateMinSamples   int  `json:"error_rate_min_samples"`

	SlowRequestAlertEnabled  bool `json:"slow_request_alert_enabled"`
	SlowRequestThresholdSec  int  `json:"slow_request_threshold_sec"`
	SlowStreamTtfbThresholdSec int `json:"slow_stream_ttfb_threshold_sec"`
	SlowRequestMinCount      int  `json:"slow_request_min_count"`

	DailyReportEnabled bool `json:"daily_report_enabled"`
	DailyReportHour    int  `json:"daily_report_hour"`

	BalanceAlertEnabled bool    `json:"balance_alert_enabled"`
	LowBalanceThreshold float64 `json:"low_balance_threshold"`

	QuotaExhaustedAlertEnabled bool `json:"quota_exhausted_alert_enabled"`

	// ForbiddenWordDowngradeAlertEnabled 启用后，当请求被 severe 规则命中但又被
	// exempt 规则降级为仅记录时，会发送一条轻量提醒，便于运营复盘豁免规则覆盖范围。
	ForbiddenWordDowngradeAlertEnabled bool `json:"forbidden_word_downgrade_alert_enabled"`
}

func (s *MonitorAlertSetting) Validate() error {
	if s.CheckIntervalMinutes < 1 {
		s.CheckIntervalMinutes = 5
	}
	if s.AlertCooldownMinutes < 1 {
		s.AlertCooldownMinutes = 30
	}
	if s.Timezone == "" {
		s.Timezone = "Asia/Shanghai"
	}
	if s.CPUAlertThreshold < 1 || s.CPUAlertThreshold > 100 {
		s.CPUAlertThreshold = 90
	}
	if s.MemoryAlertThreshold < 1 || s.MemoryAlertThreshold > 100 {
		s.MemoryAlertThreshold = 85
	}
	if s.DiskAlertThreshold < 1 || s.DiskAlertThreshold > 100 {
		s.DiskAlertThreshold = 90
	}
	if s.ErrorRateThreshold < 1 || s.ErrorRateThreshold > 100 {
		s.ErrorRateThreshold = 30
	}
	if s.DailyReportHour < 0 || s.DailyReportHour > 23 {
		s.DailyReportHour = 8
	}
	if s.LowBalanceThreshold < 0 {
		s.LowBalanceThreshold = 5.0
	}
	if s.SlowRequestThresholdSec < 1 {
		s.SlowRequestThresholdSec = 60
	}
	if s.SlowStreamTtfbThresholdSec < 1 {
		s.SlowStreamTtfbThresholdSec = 10
	}
	if s.SlowRequestMinCount < 1 {
		s.SlowRequestMinCount = 10
	}
	return nil
}

// 默认配置
var monitorAlertSetting = MonitorAlertSetting{
	Enabled:              false,
	ServerChanSendKey:    "",
	SiteName:             "",
	CheckIntervalMinutes: 5,
	AlertCooldownMinutes: 30,
	Timezone:             "Asia/Shanghai",

	CPUAlertEnabled:      true,
	CPUAlertThreshold:    90,
	MemoryAlertEnabled:   true,
	MemoryAlertThreshold: 85,
	DiskAlertEnabled:     true,
	DiskAlertThreshold:   90,

	ChannelMassFailEnabled: true,
	ChannelMassFailCount:   3,
	AllChannelDownEnabled:  true,

	ErrorRateAlertEnabled: true,
	ErrorRateThreshold:    30,
	ErrorRateMinSamples:   10,

	SlowRequestAlertEnabled:    true,
	SlowRequestThresholdSec:    60,
	SlowStreamTtfbThresholdSec: 10,
	SlowRequestMinCount:        10,

	DailyReportEnabled: true,
	DailyReportHour:    9,

	BalanceAlertEnabled: true,
	LowBalanceThreshold: 5.0,

	QuotaExhaustedAlertEnabled: true,

	ForbiddenWordDowngradeAlertEnabled: false,
}

func init() {
	config.GlobalConfig.Register("monitor_alert_setting", &monitorAlertSetting)
}

// GetMonitorAlertSetting 获取监控告警配置
func GetMonitorAlertSetting() *MonitorAlertSetting {
	return &monitorAlertSetting
}
