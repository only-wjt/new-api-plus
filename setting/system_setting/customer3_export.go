package system_setting

import (
	"github.com/QuantumNous/new-api/setting/config"
)

// Customer3ExportSetting 客户3 数据导出配置（前端可改，GlobalConfig 自动持久化到 options 表）。
// 采集层不参与；本配置仅控制「按客户3标准筛选并复制到独立目录」的导出器。
type Customer3ExportSetting struct {
	Enabled       bool `json:"enabled"`         // 定时导出总开关，默认 false
	IntervalHours int  `json:"interval_hours"` // 定时间隔（小时），默认 6
	MinStep       int  `json:"min_step"`       // 最小轮数门槛，默认 5
}

// 默认：关闭定时；间隔 6 小时；step>=5。
var customer3ExportSetting = Customer3ExportSetting{
	Enabled:       false,
	IntervalHours: 6,
	MinStep:       5,
}

func init() {
	config.GlobalConfig.Register("customer3_export_setting", &customer3ExportSetting)
}

// GetCustomer3ExportSetting 获取客户3导出配置。
func GetCustomer3ExportSetting() *Customer3ExportSetting {
	return &customer3ExportSetting
}

// UpdateCustomer3ExportSetting 更新配置（从控制器调用）。
func UpdateCustomer3ExportSetting(s Customer3ExportSetting) {
	if s.IntervalHours <= 0 {
		s.IntervalHours = 6
	}
	if s.MinStep <= 0 {
		s.MinStep = 5
	}
	customer3ExportSetting = s
}
