package model

import (
	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// addMonitorAlertIndexes 为监控/告警查询补充索引。
//
// 跨库兼容说明（Rule 2）：
// MySQL(<8.0) 不支持 `CREATE INDEX IF NOT EXISTS`（该语法仅 PostgreSQL/SQLite 支持），
// 直接执行会报语法错误导致索引创建失败。这里统一改为先用 GORM Migrator 的 HasIndex
// 判断索引是否已存在，不存在时再执行不带 IF NOT EXISTS 的 CREATE INDEX。
// 该方式对 SQLite / MySQL(>=5.7.8) / PostgreSQL(>=9.6) 均兼容，且幂等可重复执行。
func addMonitorAlertIndexes() error {
	if LOG_DB == nil {
		return nil
	}

	// logs 表位于 LOG_DB 连接（可能与主库分离）。
	ensureIndex(LOG_DB, &Log{}, "idx_logs_created_type",
		"CREATE INDEX idx_logs_created_type ON logs(created_at, type)")
	ensureIndex(LOG_DB, &Log{}, "idx_logs_created_type_time",
		"CREATE INDEX idx_logs_created_type_time ON logs(created_at, type, use_time)")

	// channels 表位于主库连接。
	ensureIndex(DB, &Channel{}, "idx_channels_status_test",
		"CREATE INDEX idx_channels_status_test ON channels(status, test_time)")

	return nil
}

// ensureIndex 在索引不存在时创建它，跨三种数据库兼容且幂等。
func ensureIndex(db *gorm.DB, model interface{}, indexName, createSQL string) {
	if db == nil {
		return
	}
	if db.Migrator().HasIndex(model, indexName) {
		return
	}
	if err := db.Exec(createSQL).Error; err != nil {
		common.SysError("创建索引 " + indexName + " 失败: " + err.Error())
	}
}
