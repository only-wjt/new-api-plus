package service

import (
	"fmt"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const AlertHistoryRetentionDays = 15

// StartAlertHistoryCleanupTask 启动告警历史清理任务
// 每 24 小时执行一次，清理 15 天前的告警历史
func StartAlertHistoryCleanupTask() {
	go func() {
		common.SysLog("告警历史清理任务已启动（保留 15 天）")
		// 启动后立即执行一次
		cleanupAlertHistory()

		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				cleanupAlertHistory()
			}
		}
	}()
}

func cleanupAlertHistory() {
	defer func() {
		if r := recover(); r != nil {
			common.SysError("告警历史清理任务异常: " + fmt.Sprintf("%v", r))
		}
	}()

	cutoff := time.Now().AddDate(0, 0, -AlertHistoryRetentionDays)
	result := model.DB.Where("created_at < ?", cutoff).Delete(&model.AlertHistory{})
	if result.Error != nil {
		common.SysError("清理告警历史失败: " + result.Error.Error())
		return
	}
	if result.RowsAffected > 0 {
		common.SysLog("已清理过期告警历史: " + strconv.FormatInt(result.RowsAffected, 10) + " 条")
	}
}
