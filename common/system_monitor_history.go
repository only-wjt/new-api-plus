package common

import (
	"sync"
	"time"
)

// SystemStatusSnapshot 系统资源快照（带时间戳）
type SystemStatusSnapshot struct {
	Time   int64   `json:"time"`   // Unix 秒级时间戳
	CPU    float64 `json:"cpu"`    // CPU 使用率 %
	Memory float64 `json:"memory"` // 内存使用率 %
	Disk   float64 `json:"disk"`   // 磁盘使用率 %
}

const (
	// 历史保留时长：24 小时
	systemHistoryDuration = 24 * time.Hour
	// 采样间隔：15 分钟
	systemSampleInterval = 15 * time.Minute
	// 最大保留数：24h / 15min = 96
	maxSystemHistoryEntries = 96
)

var (
	systemHistoryRing []SystemStatusSnapshot
	systemHistoryMu   sync.RWMutex
	lastSampleTime    int64
)

// RecordSystemStatusSnapshot 记录一次系统资源快照
// 由 system_monitor 周期性调用，但内部会限制采样频率为 15 分钟
func RecordSystemStatusSnapshot(status SystemStatus) {
	now := time.Now().Unix()

	systemHistoryMu.Lock()
	defer systemHistoryMu.Unlock()

	// 限制采样频率：距离上次采样不足 15 分钟则跳过
	if lastSampleTime > 0 && now-lastSampleTime < int64(systemSampleInterval.Seconds()) {
		return
	}
	lastSampleTime = now

	snapshot := SystemStatusSnapshot{
		Time:   now,
		CPU:    status.CPUUsage,
		Memory: status.MemoryUsage,
		Disk:   status.DiskUsage,
	}

	systemHistoryRing = append(systemHistoryRing, snapshot)

	// 清理超过保留时长的记录
	cutoff := now - int64(systemHistoryDuration.Seconds())
	firstValid := 0
	for i, s := range systemHistoryRing {
		if s.Time >= cutoff {
			firstValid = i
			break
		}
	}
	if firstValid > 0 {
		newRing := make([]SystemStatusSnapshot, len(systemHistoryRing)-firstValid)
		copy(newRing, systemHistoryRing[firstValid:])
		systemHistoryRing = newRing
	}

	// 兜底：超过最大条数也要清理
	if len(systemHistoryRing) > maxSystemHistoryEntries {
		systemHistoryRing = systemHistoryRing[len(systemHistoryRing)-maxSystemHistoryEntries:]
	}
}

// GetSystemStatusHistory 获取系统资源历史
// since: Unix 时间戳，0 表示返回全部
func GetSystemStatusHistory(since int64) []SystemStatusSnapshot {
	systemHistoryMu.RLock()
	defer systemHistoryMu.RUnlock()

	if since <= 0 {
		result := make([]SystemStatusSnapshot, len(systemHistoryRing))
		copy(result, systemHistoryRing)
		return result
	}

	result := make([]SystemStatusSnapshot, 0, len(systemHistoryRing))
	for _, s := range systemHistoryRing {
		if s.Time >= since {
			result = append(result, s)
		}
	}
	return result
}
