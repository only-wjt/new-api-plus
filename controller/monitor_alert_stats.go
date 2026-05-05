package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// GetMonitorOverview 概览数据
func GetMonitorOverview(c *gin.Context) {
	data := service.GetMonitorOverview()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetChannelStability 渠道稳定性列表
func GetChannelStability(c *gin.Context) {
	period := c.DefaultQuery("period", "today")
	startStr := c.Query("start")
	endStr := c.Query("end")
	start, end := service.ParsePeriod(period, startStr, endStr)

	data := service.GetChannelStability(start, end)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetChannelDetail 渠道详情
func GetChannelDetail(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "渠道ID无效",
		})
		return
	}

	period := c.DefaultQuery("period", "today")
	startStr := c.Query("start")
	endStr := c.Query("end")
	start, end := service.ParsePeriod(period, startStr, endStr)

	data, err := service.GetChannelDetail(id, start, end)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetGroupStability 分组稳定性
func GetGroupStability(c *gin.Context) {
	dimension := c.DefaultQuery("dimension", "group")
	period := c.DefaultQuery("period", "today")
	startStr := c.Query("start")
	endStr := c.Query("end")
	start, end := service.ParsePeriod(period, startStr, endStr)

	data := service.GetGroupStability(dimension, start, end)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetAlertStats 告警统计
func GetAlertStats(c *gin.Context) {
	period := c.DefaultQuery("period", "7d")
	startStr := c.Query("start")
	endStr := c.Query("end")
	start, end := service.ParsePeriod(period, startStr, endStr)

	data := service.GetAlertStats(start, end)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}
