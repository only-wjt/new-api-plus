package model

import (
	"github.com/QuantumNous/new-api/common"
)

func addMonitorAlertIndexes() error {
	if LOG_DB == nil {
		return nil
	}
	
	if common.UsingPostgreSQL || common.LogSqlType == common.DatabaseTypePostgreSQL {
		LOG_DB.Exec(`CREATE INDEX IF NOT EXISTS idx_logs_created_type ON logs(created_at, type)`)
		LOG_DB.Exec(`CREATE INDEX IF NOT EXISTS idx_logs_created_type_time ON logs(created_at, type, use_time)`)
	} else {
		LOG_DB.Exec(`CREATE INDEX IF NOT EXISTS idx_logs_created_type ON logs(created_at, type)`)
		LOG_DB.Exec(`CREATE INDEX IF NOT EXISTS idx_logs_created_type_time ON logs(created_at, type, use_time)`)
	}
	
	if common.UsingPostgreSQL {
		DB.Exec(`CREATE INDEX IF NOT EXISTS idx_channels_status_test ON channels(status, test_time)`)
	} else {
		DB.Exec(`CREATE INDEX IF NOT EXISTS idx_channels_status_test ON channels(status, test_time)`)
	}
	
	return nil
}
