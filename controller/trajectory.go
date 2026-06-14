package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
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
