package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

// GetRegionBlockStatus 获取地区访问限制配置。
func GetRegionBlockStatus(c *gin.Context) {
	setting := system_setting.GetRegionBlockSetting()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    setting,
	})
}

// UpdateRegionBlockRequest 更新地区限制配置请求体。
type UpdateRegionBlockRequest struct {
	Enabled        bool   `json:"enabled"`
	Countries      string `json:"countries"`
	Whitelist      string `json:"whitelist"`
	Scope          string `json:"scope"`
	AllowAdminPass bool   `json:"allow_admin_pass"`
}

// UpdateRegionBlockStatus 更新地区限制配置。
func UpdateRegionBlockStatus(c *gin.Context) {
	var req UpdateRegionBlockRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的请求参数: " + err.Error(),
		})
		return
	}

	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope != "all" {
		scope = "page"
	}
	countries := strings.TrimSpace(req.Countries)
	if countries == "" {
		countries = "CN"
	}

	system_setting.UpdateRegionBlockSetting(system_setting.RegionBlockSetting{
		Enabled:        req.Enabled,
		Countries:      countries,
		Whitelist:      strings.TrimSpace(req.Whitelist),
		Scope:          scope,
		AllowAdminPass: req.AllowAdminPass,
	})

	if err := saveRegionBlockToDb(); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "保存配置失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "地区限制配置已更新",
	})
}

// saveRegionBlockToDb 将地区限制配置持久化到数据库。
func saveRegionBlockToDb() error {
	const prefix = "region_block_setting."
	return config.GlobalConfig.SaveToDB(func(key, value string) error {
		if strings.HasPrefix(key, prefix) {
			return model.UpdateOption(key, value)
		}
		return nil
	})
}
