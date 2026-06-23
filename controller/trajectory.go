package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/QuantumNous/new-api/service/trajectory"

	"github.com/gin-gonic/gin"
)

// TrajectoryStats 返回轨迹采集统计快照（admin）。
func TrajectoryStats(c *gin.Context) {
	tc := trajectory.Get()
	if tc == nil {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": trajectory.TrajectoryStats{Enabled: false}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": tc.Stats()})
}

// TrajectoryExport 触发客户2 的 session 聚合导出（admin）。
func TrajectoryExport(c *gin.Context) {
	tc := trajectory.Get()
	if tc == nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "轨迹采集器未启用"})
		return
	}
	res, err := tc.ExportSessionJSONL(common.GetTimestamp())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res})
}

// GetCustomer3Status 获取客户3 导出配置 + 累计统计（admin）。
func GetCustomer3Status(c *gin.Context) {
	cfg := system_setting.GetCustomer3ExportSetting()
	var stats interface{}
	if tc := trajectory.Get(); tc != nil {
		stats = tc.Customer3Stats()
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    gin.H{"setting": cfg, "stats": stats},
	})
}

// UpdateCustomer3Request 客户3 配置更新请求体。
type UpdateCustomer3Request struct {
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"interval_hours"`
	MinStep       int  `json:"min_step"`
}

// UpdateCustomer3Status 更新客户3 导出配置（admin）。
func UpdateCustomer3Status(c *gin.Context) {
	var req UpdateCustomer3Request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "无效的请求参数: " + err.Error()})
		return
	}
	system_setting.UpdateCustomer3ExportSetting(system_setting.Customer3ExportSetting{
		Enabled:       req.Enabled,
		IntervalHours: req.IntervalHours,
		MinStep:       req.MinStep,
	})
	if err := config.GlobalConfig.SaveToDB(func(key, value string) error {
		if strings.HasPrefix(key, "customer3_export_setting.") {
			return model.UpdateOption(key, value)
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "保存配置失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "客户3 配置已更新"})
}

// TriggerCustomer3Export 手动触发一次客户3 增量导出（admin，异步执行不阻塞响应）。
func TriggerCustomer3Export(c *gin.Context) {
	tc := trajectory.Get()
	if tc == nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "轨迹采集器未启用"})
		return
	}
	go func() {
		defer func() { _ = recover() }()
		_, _ = tc.ExportCustomer3()
	}()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "客户3 导出已在后台触发，稍后刷新统计查看结果"})
}
