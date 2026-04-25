package service

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// HealthScorer 渠道健康度评分器
type HealthScorer interface {
	// RecordResult 记录请求结果
	RecordResult(channelID int, success bool)
	// RecordSlowRequest 记录慢请求（计为成功，但独立统计慢请求次数）
	RecordSlowRequest(channelID int)
	// GetScore 获取渠道健康度分数 (0.0 ~ 1.0)
	GetScore(channelID int) (score float64, sampleCount int)
	// GetAllScores 获取所有渠道健康度分数
	GetAllScores() map[int]*HealthScore
	// AdjustWeight 根据健康度调整权重（仅在同优先级层内）
	AdjustWeight(channelID int, originalWeight int) int
	// IsEnabled 健康度是否启用
	IsEnabled() bool
}

// HealthScore 健康度分数
type HealthScore struct {
	ChannelID    int     `json:"channel_id"`
	Score        float64 `json:"score"`        // 0.0 ~ 1.0
	SampleCount  int     `json:"sample_count"`
	SuccessCount int     `json:"success_count"`
	FailCount    int     `json:"fail_count"`
	SlowCount    int     `json:"slow_count"` // 慢请求次数（独立统计，不影响 score）
}

// HealthConfig 健康度配置
type HealthConfig struct {
	Enabled            bool `json:"enabled"`
	WindowMinutes      int  `json:"window_minutes"`
	MinConfidenceSample int `json:"min_confidence_sample"`
}

var healthConfig *HealthConfig
var healthConfigLock sync.RWMutex

func defaultHealthConfig() *HealthConfig {
	return &HealthConfig{
		Enabled:            false, // 默认关闭
		WindowMinutes:      30,
		MinConfidenceSample: 20,
	}
}

// GetHealthConfig 获取健康度配置
func GetHealthConfig() *HealthConfig {
	healthConfigLock.RLock()
	defer healthConfigLock.RUnlock()
	if healthConfig == nil {
		return defaultHealthConfig()
	}
	cfg := *healthConfig
	return &cfg
}

// LoadHealthConfig 从 OptionMap 加载健康度配置
// Fix: 先读 OptionMap（短锁），再写 healthConfig，避免与 updateOptionMap 产生 ABBA 死锁
func LoadHealthConfig() {
	config := defaultHealthConfig()

	// 先在 OptionMap 锁下读取原始配置
	common.OptionMapRWMutex.RLock()
	rawConfig, exists := common.OptionMap["HealthConfig"]
	common.OptionMapRWMutex.RUnlock()

	if exists && rawConfig != "" {
		var loaded HealthConfig
		if err := common.UnmarshalJsonStr(rawConfig, &loaded); err == nil {
			config.Enabled = loaded.Enabled
			if loaded.WindowMinutes > 0 {
				config.WindowMinutes = loaded.WindowMinutes
			}
			if loaded.MinConfidenceSample > 0 {
				config.MinConfidenceSample = loaded.MinConfidenceSample
			}
		} else {
			common.SysError("健康度配置解析失败: " + err.Error())
		}
	}

	healthConfigLock.Lock()
	healthConfig = config
	healthConfigLock.Unlock()
}

// GlobalHealthScorer 全局健康度评分器
var GlobalHealthScorer HealthScorer

// InitHealthScorer 初始化健康度评分器
func InitHealthScorer() {
	LoadHealthConfig()
	GlobalHealthScorer = newLocalHealthScorer()
	common.SysLog("健康度评分器已初始化")
}

// --- 本地内存实现（滑动窗口） ---

type healthRecord struct {
	timestamp time.Time
	success   bool
	slow      bool // 是否为慢请求
}

type channelHealthData struct {
	mu      sync.Mutex
	records []healthRecord
}

type localHealthScorer struct {
	data sync.Map // map[int]*channelHealthData
}

func newLocalHealthScorer() *localHealthScorer {
	return &localHealthScorer{}
}

func (s *localHealthScorer) IsEnabled() bool {
	return GetHealthConfig().Enabled
}

func (s *localHealthScorer) RecordResult(channelID int, success bool) {
	config := GetHealthConfig()
	if !config.Enabled {
		return
	}

	dataI, _ := s.data.LoadOrStore(channelID, &channelHealthData{})
	chData := dataI.(*channelHealthData)

	chData.mu.Lock()
	defer chData.mu.Unlock()

	chData.records = append(chData.records, healthRecord{
		timestamp: time.Now(),
		success:   success,
		slow:      false,
	})

	// 清理窗口外的记录
	windowStart := time.Now().Add(-time.Duration(config.WindowMinutes) * time.Minute)
	firstValid := len(chData.records) // 默认全部过期
	for i, r := range chData.records {
		if r.timestamp.After(windowStart) {
			firstValid = i
			break
		}
	}
	if firstValid > 0 {
		// Fix #11: copy 到新切片，释放旧底层数组内存，防止突发流量后内存不收缩
		newRecords := make([]healthRecord, len(chData.records)-firstValid)
		copy(newRecords, chData.records[firstValid:])
		chData.records = newRecords
	}
}

// RecordSlowRequest 记录慢请求（计为成功，但独立统计慢请求次数）
func (s *localHealthScorer) RecordSlowRequest(channelID int) {
	config := GetHealthConfig()
	if !config.Enabled {
		return
	}

	dataI, _ := s.data.LoadOrStore(channelID, &channelHealthData{})
	chData := dataI.(*channelHealthData)

	chData.mu.Lock()
	defer chData.mu.Unlock()

	// 慢请求计为成功（success=true），但标记 slow=true
	chData.records = append(chData.records, healthRecord{
		timestamp: time.Now(),
		success:   true,
		slow:      true,
	})

	// 清理窗口外的记录
	windowStart := time.Now().Add(-time.Duration(config.WindowMinutes) * time.Minute)
	firstValid := len(chData.records)
	for i, r := range chData.records {
		if r.timestamp.After(windowStart) {
			firstValid = i
			break
		}
	}
	if firstValid > 0 {
		newRecords := make([]healthRecord, len(chData.records)-firstValid)
		copy(newRecords, chData.records[firstValid:])
		chData.records = newRecords
	}
}

func (s *localHealthScorer) GetScore(channelID int) (score float64, sampleCount int) {
	config := GetHealthConfig()
	dataI, exists := s.data.Load(channelID)
	if !exists {
		return 1.0, 0 // 无数据时默认满分
	}
	chData := dataI.(*channelHealthData)
	chData.mu.Lock()
	defer chData.mu.Unlock()

	windowStart := time.Now().Add(-time.Duration(config.WindowMinutes) * time.Minute)
	successCount := 0
	totalCount := 0
	for _, r := range chData.records {
		if r.timestamp.After(windowStart) {
			totalCount++
			if r.success {
				successCount++
			}
		}
	}

	if totalCount == 0 {
		return 1.0, 0
	}
	return float64(successCount) / float64(totalCount), totalCount
}

func (s *localHealthScorer) GetAllScores() map[int]*HealthScore {
	result := make(map[int]*HealthScore)
	config := GetHealthConfig()
	windowStart := time.Now().Add(-time.Duration(config.WindowMinutes) * time.Minute)

	s.data.Range(func(key, value interface{}) bool {
		channelID := key.(int)
		chData := value.(*channelHealthData)
		chData.mu.Lock()
		successCount := 0
		failCount := 0
		slowCount := 0
		for _, r := range chData.records {
			if r.timestamp.After(windowStart) {
				if r.success {
					successCount++
					if r.slow {
						slowCount++
					}
				} else {
					failCount++
				}
			}
		}
		chData.mu.Unlock()

		total := successCount + failCount
		score := 1.0
		if total > 0 {
			score = float64(successCount) / float64(total)
		}
		result[channelID] = &HealthScore{
			ChannelID:    channelID,
			Score:        score,
			SampleCount:  total,
			SuccessCount: successCount,
			FailCount:    failCount,
			SlowCount:    slowCount,
		}
		return true
	})
	return result
}

func (s *localHealthScorer) AdjustWeight(channelID int, originalWeight int) int {
	config := GetHealthConfig()
	if !config.Enabled {
		return originalWeight
	}

	score, sampleCount := s.GetScore(channelID)
	// 样本不足时不调整
	if sampleCount < config.MinConfidenceSample {
		return originalWeight
	}

	// 权重调整公式：weight * score^2（使低成功率渠道被更显著降低权重）
	adjusted := float64(originalWeight) * math.Pow(score, 2)
	result := int(math.Max(1, math.Round(adjusted))) // 最低保留权重 1
	if result != originalWeight && common.DebugEnabled {
		common.SysLog(fmt.Sprintf("健康度权重调整: channel=%d, 原始=%d, 调整后=%d (score=%.2f, samples=%d)",
			channelID, originalWeight, result, score, sampleCount))
	}
	return result
}
