package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// GetAlertHistory 告警历史分页查询
func GetAlertHistory(c *gin.Context) {
	p, _ := strconv.Atoi(c.DefaultQuery("p", "0"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	// 参数校验，防止恶意请求
	if p < 0 {
		p = 0
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var histories []model.AlertHistory
	var total int64

	db := model.DB.Model(&model.AlertHistory{})

	alertType := c.Query("type")
	if alertType != "" {
		db = db.Where("type = ?", alertType)
	}

	db.Count(&total)
	db.Order("created_at DESC").Limit(pageSize).Offset(p * pageSize).Find(&histories)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    histories,
		"total":   total,
	})
}
