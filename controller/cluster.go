package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// GetClusterNodes 获取集群在线节点列表
// GET /api/cluster/nodes
func GetClusterNodes(c *gin.Context) {
	nodes := service.GetClusterNodes()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    nodes,
	})
}

// GetChannelCooldowns 获取冷却中的渠道列表
// GET /api/channel/cooldown
func GetChannelCooldowns(c *gin.Context) {
	if service.GlobalCooldownManager == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "",
			"data":    []interface{}{},
		})
		return
	}
	entries := service.GlobalCooldownManager.GetAllCoolingDown()
	if entries == nil {
		entries = []*service.CooldownEntry{}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    entries,
	})
}

// ClearChannelCooldown 清除指定渠道的冷却
// DELETE /api/channel/cooldown/:id
func ClearChannelCooldown(c *gin.Context) {
	cooldownKey := c.Param("id")
	if cooldownKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "缺少冷却 Key",
		})
		return
	}
	if service.GlobalCooldownManager == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "冷却系统未初始化",
		})
		return
	}
	service.GlobalCooldownManager.ClearCooldown(cooldownKey)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "已清除冷却: " + cooldownKey,
	})
}

// ClearAllCooldowns 清除所有渠道冷却
// DELETE /api/channel/cooldown
func ClearAllCooldowns(c *gin.Context) {
	if service.GlobalCooldownManager == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "冷却系统未初始化",
		})
		return
	}
	service.GlobalCooldownManager.ClearAllCooldowns()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "已清除所有冷却",
	})
}

// GetChannelHealthStats 获取渠道健康度统计
// GET /api/channel/health
func GetChannelHealthStats(c *gin.Context) {
	if service.GlobalHealthScorer == nil {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "",
			"data":    map[string]interface{}{},
		})
		return
	}
	scores := service.GlobalHealthScorer.GetAllScores()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    scores,
	})
}
