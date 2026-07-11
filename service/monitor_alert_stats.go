package service

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

// ============== 通用工具 ==============

// ParsePeriod 解析时间范围
// period: "1h" / "today" / "7d" / "custom"
// 返回起止 Unix 时间戳
func ParsePeriod(period string, startStr, endStr string) (int64, int64) {
	now := time.Now()
	switch period {
	case "1h":
		return now.Add(-time.Hour).Unix(), now.Unix()
	case "7d":
		return now.AddDate(0, 0, -7).Unix(), now.Unix()
	case "custom":
		start, _ := time.Parse(time.RFC3339, startStr)
		end, _ := time.Parse(time.RFC3339, endStr)
		if start.IsZero() || end.IsZero() {
			return startOfToday(now), now.Unix()
		}
		return start.Unix(), end.Unix()
	default:
		// today
		return startOfToday(now), now.Unix()
	}
}

func startOfToday(now time.Time) int64 {
	t := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return t.Unix()
}

// ============== 概览 ==============

// businessCache 仅缓存耗数据库的业务聚合数据，系统资源实时获取
type businessCache struct {
	Business     OverviewBusiness
	RequestTrend []RequestTrendPoint
	TopModels    []TopModel
}

var (
	cachedBusiness     businessCache
	businessCacheTime  time.Time
	businessCacheMutex sync.RWMutex
)

type OverviewSystem struct {
	CPU    float64 `json:"cpu"`
	Memory float64 `json:"memory"`
	Disk   float64 `json:"disk"`
}

type OverviewBusiness struct {
	RequestsToday    int64   `json:"requests_today"`
	SuccessRate      float64 `json:"success_rate"`
	AlertsToday      int64   `json:"alerts_today"`
	AbnormalChannels int64   `json:"abnormal_channels"`
	TotalChannels    int64   `json:"total_channels"`
	TotalQuota       int64   `json:"total_quota"`
	AvgLatency       float64 `json:"avg_latency"`
}

type TopModel struct {
	ModelName string `json:"model_name"`
	Count     int64  `json:"count"`
}

type RequestTrendPoint struct {
	Time      int64   `json:"time"`       // Unix 时间戳（小时整点）
	Hour      string  `json:"hour"`       // "00:00"
	Total     int64   `json:"total"`      // 总请求数
	Errors    int64   `json:"errors"`     // 错误数
	ErrorRate float64 `json:"error_rate"` // 错误率%
}

type OverviewResp struct {
	System       OverviewSystem                `json:"system"`
	Business     OverviewBusiness              `json:"business"`
	RequestTrend []RequestTrendPoint           `json:"request_trend"`
	SystemTrend  []common.SystemStatusSnapshot `json:"system_trend"`
	TopModels    []TopModel                    `json:"top_models"`
}

// GetMonitorOverview 获取概览数据
// 系统资源实时获取（无 DB 压力），业务聚合走 3 分钟防击穿缓存
func GetMonitorOverview() OverviewResp {
	resp := OverviewResp{}

	// 系统资源：实时获取（来自内存采集，无数据库压力）
	st := common.GetSystemStatus()
	resp.System = OverviewSystem{
		CPU:    st.CPUUsage,
		Memory: st.MemoryUsage,
		Disk:   st.DiskUsage,
	}

	// 系统资源趋势：实时获取（来自内存环形缓冲区）
	now := time.Now()
	since := now.Add(-24 * time.Hour).Unix()
	resp.SystemTrend = common.GetSystemStatusHistory(since)

	// 业务聚合数据：走缓存（涉及大表 SUM/AVG/GROUP BY）
	bc := getBusinessCache()
	resp.Business = bc.Business
	resp.RequestTrend = bc.RequestTrend
	resp.TopModels = bc.TopModels

	return resp
}

// getBusinessCache 获取业务聚合缓存（3 分钟 DCL 防击穿）
func getBusinessCache() businessCache {
	businessCacheMutex.RLock()
	if time.Since(businessCacheTime) < 3*time.Minute {
		bc := cachedBusiness
		businessCacheMutex.RUnlock()
		return bc
	}
	businessCacheMutex.RUnlock()

	businessCacheMutex.Lock()
	defer businessCacheMutex.Unlock()

	// 双重检查防并发击穿
	if time.Since(businessCacheTime) < 3*time.Minute {
		return cachedBusiness
	}

	bc := buildBusinessCache()
	cachedBusiness = bc
	businessCacheTime = time.Now()
	return bc
}

// buildBusinessCache 实际执行业务聚合查询（无缓存）
func buildBusinessCache() businessCache {
	now := time.Now()
	startOfDay := startOfToday(now)

	var consumeCount, errorCount int64
	model.LOG_DB.Model(&model.Log{}).Where("created_at >= ? AND type = ?", startOfDay, model.LogTypeConsume).Count(&consumeCount)
	model.LOG_DB.Model(&model.Log{}).Where("created_at >= ? AND type = ?", startOfDay, model.LogTypeError).Count(&errorCount)

	total := consumeCount + errorCount
	successRate := 100.0
	if total > 0 {
		successRate = float64(consumeCount) / float64(total) * 100
	}

	var alertsToday int64
	model.DB.Model(&model.AlertHistory{}).Where("created_at >= ?", time.Unix(startOfDay, 0)).Count(&alertsToday)

	var totalChannels, abnormalChannels int64
	model.DB.Model(&model.Channel{}).Count(&totalChannels)
	model.DB.Model(&model.Channel{}).Where("status = ?", common.ChannelStatusAutoDisabled).Count(&abnormalChannels)

	// 获取今日总额度与平均延迟
	var totalQuota int64
	var avgLatency float64
	model.LOG_DB.Model(&model.Log{}).Select("COALESCE(SUM(quota), 0)").Where("created_at >= ? AND type = ?", startOfDay, model.LogTypeConsume).Scan(&totalQuota)
	model.LOG_DB.Model(&model.Log{}).Select("COALESCE(AVG(use_time), 0)").Where("created_at >= ? AND type = ?", startOfDay, model.LogTypeConsume).Scan(&avgLatency)

	// Top 5 模型
	var topModels []TopModel
	model.LOG_DB.Model(&model.Log{}).
		Select("model_name, COUNT(*) as count").
		Where("created_at >= ? AND type = ?", startOfDay, model.LogTypeConsume).
		Group("model_name").
		Order("count DESC").
		Limit(5).
		Scan(&topModels)

	bc := businessCache{}
	bc.Business = OverviewBusiness{
		RequestsToday:    total,
		SuccessRate:      successRate,
		AlertsToday:      alertsToday,
		AbnormalChannels: abnormalChannels,
		TotalChannels:    totalChannels,
		TotalQuota:       totalQuota,
		AvgLatency:       avgLatency,
	}
	bc.TopModels = topModels

	// 请求趋势（按小时聚合，从 00:00 到现在）
	bc.RequestTrend = buildHourlyRequestTrend(startOfDay, now.Unix())

	return bc
}

// hourTruncExpr 返回按小时截断的 SQL 表达式（兼容三种数据库）
// created_at 在三种数据库中均为整数（Unix 时间戳），% 取模运算通用
func hourTruncExpr() string {
	return "(created_at - created_at % 3600) as hour_ts"
}

// groupColExpr 返回 group 列的引用表达式（group 是保留字）
func groupColExpr() string {
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		return `"group"`
	}
	return "`group`"
}

// buildHourlyRequestTrend 按小时聚合请求量
func buildHourlyRequestTrend(start, end int64) []RequestTrendPoint {
	// 生成小时桶
	startTime := time.Unix(start, 0)
	endTime := time.Unix(end, 0)

	buckets := make(map[int64]*RequestTrendPoint)
	cur := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), startTime.Hour(), 0, 0, 0, startTime.Location())
	for cur.Unix() <= endTime.Unix() {
		buckets[cur.Unix()] = &RequestTrendPoint{
			Time: cur.Unix(),
			Hour: cur.Format("15:04"),
		}
		cur = cur.Add(time.Hour)
	}

	hourExpr := hourTruncExpr()

	// 查询消费日志
	type hourStat struct {
		HourTs int64
		Count  int64
	}
	var consumeStats []hourStat
	model.LOG_DB.Model(&model.Log{}).
		Select(hourExpr+", COUNT(*) as count").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeConsume).
		Group("hour_ts").
		Scan(&consumeStats)
	for _, s := range consumeStats {
		if b, ok := buckets[s.HourTs]; ok {
			b.Total += s.Count
		}
	}

	// 查询错误日志
	var errorStats []hourStat
	model.LOG_DB.Model(&model.Log{}).
		Select(hourExpr+", COUNT(*) as count").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeError).
		Group("hour_ts").
		Scan(&errorStats)
	for _, s := range errorStats {
		if b, ok := buckets[s.HourTs]; ok {
			b.Errors += s.Count
			b.Total += s.Count
		}
	}

	// 转数组并排序
	result := make([]RequestTrendPoint, 0, len(buckets))
	for _, p := range buckets {
		if p.Total > 0 {
			p.ErrorRate = float64(p.Errors) / float64(p.Total) * 100
		}
		result = append(result, *p)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Time < result[j].Time
	})
	return result
}

// ============== 渠道稳定性 ==============

type ChannelStabilityItem struct {
	ID              int     `json:"id"`
	Name            string  `json:"name"`
	Type            int     `json:"type"`
	Status          int     `json:"status"`
	Group           string  `json:"group"`
	TotalRequests   int64   `json:"total_requests"`
	SuccessCount    int64   `json:"success_count"`
	ErrorCount      int64   `json:"error_count"`
	SuccessRate     float64 `json:"success_rate"`
	AvgResponseTime float64 `json:"avg_response_time"` // 秒
	P99ResponseTime float64 `json:"p99_response_time"` // 秒
	HealthScore     int     `json:"health_score"`      // 0-100
}

// GetChannelStability 获取所有渠道的稳定性数据
func GetChannelStability(start, end int64) []ChannelStabilityItem {
	var channels []model.Channel
	model.DB.Select("id, name, type, status, " + groupColExpr()).Find(&channels)

	// 用一次查询拿到所有渠道的统计
	type chanStat struct {
		ChannelID  int
		TotalReq   int64
		ErrorCount int64
		AvgUseTime float64
	}

	var consumeStats []chanStat
	model.LOG_DB.Model(&model.Log{}).
		Select("channel_id, COUNT(*) as total_req, AVG(use_time) as avg_use_time").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeConsume).
		Group("channel_id").
		Scan(&consumeStats)

	consumeMap := make(map[int]chanStat)
	for _, s := range consumeStats {
		consumeMap[s.ChannelID] = s
	}

	var errorStats []chanStat
	model.LOG_DB.Model(&model.Log{}).
		Select("channel_id, COUNT(*) as error_count").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeError).
		Group("channel_id").
		Scan(&errorStats)

	errorMap := make(map[int]int64)
	for _, s := range errorStats {
		errorMap[s.ChannelID] = s.ErrorCount
	}

	// 健康度评分
	var allScores map[int]*HealthScore
	if GlobalHealthScorer != nil {
		allScores = GlobalHealthScorer.GetAllScores()
	}

	result := make([]ChannelStabilityItem, 0, len(channels))
	for _, ch := range channels {
		consumeCnt := consumeMap[ch.Id].TotalReq
		errorCnt := errorMap[ch.Id]
		total := consumeCnt + errorCnt

		successRate := 100.0
		if total > 0 {
			successRate = float64(consumeCnt) / float64(total) * 100
		}

		avgRT := consumeMap[ch.Id].AvgUseTime
		p99RT := computeP99ResponseTime(ch.Id, start, end)

		// 健康度评分：优先使用 HealthScorer，否则使用成功率
		healthScore := int(successRate)
		if allScores != nil {
			if hs, ok := allScores[ch.Id]; ok && hs.SampleCount > 0 {
				healthScore = int(hs.Score * 100)
			}
		}

		group := ""
		if ch.Group != "" {
			group = ch.Group
		}

		result = append(result, ChannelStabilityItem{
			ID:              ch.Id,
			Name:            ch.Name,
			Type:            ch.Type,
			Status:          ch.Status,
			Group:           group,
			TotalRequests:   total,
			SuccessCount:    consumeCnt,
			ErrorCount:      errorCnt,
			SuccessRate:     successRate,
			AvgResponseTime: avgRT,
			P99ResponseTime: p99RT,
			HealthScore:     healthScore,
		})
	}

	// 按健康度升序排（最不稳定的排前面）
	sort.Slice(result, func(i, j int) bool {
		return result[i].HealthScore < result[j].HealthScore
	})
	return result
}

// computeP99ResponseTime 计算指定渠道的 P99 响应时间
// 使用 SQL OFFSET 避免全量加载到内存
func computeP99ResponseTime(channelID int, start, end int64) float64 {
	var total int64
	model.LOG_DB.Model(&model.Log{}).
		Where("channel_id = ? AND created_at >= ? AND created_at <= ? AND type = ? AND use_time > 0",
			channelID, start, end, model.LogTypeConsume).
		Count(&total)

	if total == 0 {
		return 0
	}

	offset := int(float64(total) * 0.99)
	if offset >= int(total) {
		offset = int(total) - 1
	}

	var useTime int
	model.LOG_DB.Model(&model.Log{}).
		Select("use_time").
		Where("channel_id = ? AND created_at >= ? AND created_at <= ? AND type = ? AND use_time > 0",
			channelID, start, end, model.LogTypeConsume).
		Order("use_time ASC").
		Offset(offset).Limit(1).
		Pluck("use_time", &useTime)

	return float64(useTime)
}

// ============== 渠道详情 ==============

type ChannelTrendPoint struct {
	Time   int64   `json:"time"`
	Hour   string  `json:"hour"`
	Total  int64   `json:"total"`
	Errors int64   `json:"errors"`
	AvgRT  float64 `json:"avg_rt"`
	P95RT  float64 `json:"p95_rt"`
	P99RT  float64 `json:"p99_rt"`
}

type ErrorTypeDistribution struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

type ChannelDetailResp struct {
	Channel           ChannelStabilityItem    `json:"channel"`
	RequestTrend      []ChannelTrendPoint     `json:"request_trend"`
	ErrorDistribution []ErrorTypeDistribution `json:"error_distribution"`
	RecentErrors      []model.Log             `json:"recent_errors"`
}

func GetChannelDetail(channelID int, start, end int64) (*ChannelDetailResp, error) {
	var ch model.Channel
	if err := model.DB.Select("id, name, type, status, "+groupColExpr()).First(&ch, channelID).Error; err != nil {
		return nil, fmt.Errorf("渠道不存在: %v", err)
	}

	// 直接计算目标渠道的稳定性数据（不调用 GetChannelStability 避免 N+1）
	item := computeSingleChannelStability(ch, start, end)

	// 请求趋势（按小时）
	trend := buildChannelHourlyTrend(channelID, start, end)

	// 错误类型分布
	var errorDist []ErrorTypeDistribution
	type errStat struct {
		Other string
		Count int64
	}
	var errStats []errStat
	model.LOG_DB.Model(&model.Log{}).
		Select("content as other, COUNT(*) as count").
		Where("channel_id = ? AND created_at >= ? AND created_at <= ? AND type = ?",
			channelID, start, end, model.LogTypeError).
		Group("content").
		Order("count DESC").
		Limit(10).
		Scan(&errStats)
	for _, s := range errStats {
		errorDist = append(errorDist, ErrorTypeDistribution{Type: s.Other, Count: s.Count})
	}

	// 最近 20 条错误
	var recentErrors []model.Log
	model.LOG_DB.Where("channel_id = ? AND type = ?", channelID, model.LogTypeError).
		Order("id DESC").
		Limit(20).
		Find(&recentErrors)

	return &ChannelDetailResp{
		Channel:           item,
		RequestTrend:      trend,
		ErrorDistribution: errorDist,
		RecentErrors:      recentErrors,
	}, nil
}

// computeSingleChannelStability 计算单个渠道的稳定性数据（避免全渠道查询）
func computeSingleChannelStability(ch model.Channel, start, end int64) ChannelStabilityItem {
	var consumeCount int64
	var avgUseTime float64
	type consumeStat struct {
		Count      int64
		AvgUseTime float64
	}
	var cs consumeStat
	model.LOG_DB.Model(&model.Log{}).
		Select("COUNT(*) as count, AVG(use_time) as avg_use_time").
		Where("channel_id = ? AND created_at >= ? AND created_at <= ? AND type = ?",
			ch.Id, start, end, model.LogTypeConsume).
		Scan(&cs)
	consumeCount = cs.Count
	avgUseTime = cs.AvgUseTime

	var errorCount int64
	model.LOG_DB.Model(&model.Log{}).
		Where("channel_id = ? AND created_at >= ? AND created_at <= ? AND type = ?",
			ch.Id, start, end, model.LogTypeError).
		Count(&errorCount)

	total := consumeCount + errorCount
	successRate := 100.0
	if total > 0 {
		successRate = float64(consumeCount) / float64(total) * 100
	}

	p99RT := computeP99ResponseTime(ch.Id, start, end)

	healthScore := int(successRate)
	if GlobalHealthScorer != nil {
		allScores := GlobalHealthScorer.GetAllScores()
		if hs, ok := allScores[ch.Id]; ok && hs.SampleCount > 0 {
			healthScore = int(hs.Score * 100)
		}
	}

	return ChannelStabilityItem{
		ID:              ch.Id,
		Name:            ch.Name,
		Type:            ch.Type,
		Status:          ch.Status,
		Group:           ch.Group,
		TotalRequests:   total,
		SuccessCount:    consumeCount,
		ErrorCount:      errorCount,
		SuccessRate:     successRate,
		AvgResponseTime: avgUseTime,
		P99ResponseTime: p99RT,
		HealthScore:     healthScore,
	}
}

func buildChannelHourlyTrend(channelID int, start, end int64) []ChannelTrendPoint {
	startTime := time.Unix(start, 0)
	endTime := time.Unix(end, 0)

	buckets := make(map[int64]*ChannelTrendPoint)
	cur := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), startTime.Hour(), 0, 0, 0, startTime.Location())
	for cur.Unix() <= endTime.Unix() {
		buckets[cur.Unix()] = &ChannelTrendPoint{
			Time: cur.Unix(),
			Hour: cur.Format("15:04"),
		}
		cur = cur.Add(time.Hour)
	}

	hourExpr := hourTruncExpr()
	type hourAgg struct {
		HourTs int64
		Count  int64
		AvgRT  float64
	}
	var consumeStats []hourAgg
	model.LOG_DB.Model(&model.Log{}).
		Select(hourExpr+", COUNT(*) as count, AVG(use_time) as avg_rt").
		Where("channel_id = ? AND created_at >= ? AND created_at <= ? AND type = ?",
			channelID, start, end, model.LogTypeConsume).
		Group("hour_ts").
		Scan(&consumeStats)
	for _, s := range consumeStats {
		if b, ok := buckets[s.HourTs]; ok {
			b.Total = s.Count
			b.AvgRT = s.AvgRT
		}
	}

	var errorStats []hourAgg
	model.LOG_DB.Model(&model.Log{}).
		Select(hourExpr+", COUNT(*) as count").
		Where("channel_id = ? AND created_at >= ? AND created_at <= ? AND type = ?",
			channelID, start, end, model.LogTypeError).
		Group("hour_ts").
		Scan(&errorStats)
	for _, s := range errorStats {
		if b, ok := buckets[s.HourTs]; ok {
			b.Errors = s.Count
			b.Total += s.Count
		}
	}

	result := make([]ChannelTrendPoint, 0, len(buckets))
	for _, p := range buckets {
		result = append(result, *p)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Time < result[j].Time
	})
	return result
}

// ============== 分组稳定性 ==============

type GroupStabilityItem struct {
	GroupName       string  `json:"group_name"`
	ChannelCount    int     `json:"channel_count"`
	TotalRequests   int64   `json:"total_requests"`
	SuccessCount    int64   `json:"success_count"`
	ErrorCount      int64   `json:"error_count"`
	SuccessRate     float64 `json:"success_rate"`
	AvgResponseTime float64 `json:"avg_response_time"`
	HealthScore     int     `json:"health_score"`
}

// GetGroupStability 按维度统计分组稳定性
// dimension: "group" / "model" / "channel_type"
func GetGroupStability(dimension string, start, end int64) []GroupStabilityItem {
	switch dimension {
	case "model":
		return groupByModel(start, end)
	case "channel_type":
		return groupByChannelType(start, end)
	default:
		return groupByBusinessGroup(start, end)
	}
}

func groupByBusinessGroup(start, end int64) []GroupStabilityItem {
	type groupAgg struct {
		Group string
		Count int64
		AvgRT float64
	}

	groupCol := groupColExpr()

	var consumeStats []groupAgg
	model.LOG_DB.Model(&model.Log{}).
		Select(groupCol+" as "+groupCol+", COUNT(*) as count, AVG(use_time) as avg_rt").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeConsume).
		Group(groupCol).
		Scan(&consumeStats)

	consumeMap := make(map[string]groupAgg)
	for _, s := range consumeStats {
		consumeMap[s.Group] = s
	}

	var errorStats []groupAgg
	model.LOG_DB.Model(&model.Log{}).
		Select(groupCol+" as "+groupCol+", COUNT(*) as count").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeError).
		Group(groupCol).
		Scan(&errorStats)

	errorMap := make(map[string]int64)
	for _, s := range errorStats {
		errorMap[s.Group] = s.Count
	}

	// 渠道数统计
	type chCount struct {
		Group string
		Count int
	}
	var chCounts []chCount
	model.DB.Model(&model.Channel{}).
		Select(groupCol + " as " + groupCol + ", COUNT(*) as count").
		Group(groupCol).
		Scan(&chCounts)
	chCountMap := make(map[string]int)
	for _, c := range chCounts {
		chCountMap[c.Group] = c.Count
	}

	// 合并
	allGroups := make(map[string]bool)
	for k := range consumeMap {
		allGroups[k] = true
	}
	for k := range errorMap {
		allGroups[k] = true
	}
	for k := range chCountMap {
		allGroups[k] = true
	}

	result := make([]GroupStabilityItem, 0, len(allGroups))
	for g := range allGroups {
		consumeCnt := consumeMap[g].Count
		errorCnt := errorMap[g]
		total := consumeCnt + errorCnt

		successRate := 100.0
		if total > 0 {
			successRate = float64(consumeCnt) / float64(total) * 100
		}

		name := g
		if name == "" {
			name = "(空)"
		}
		result = append(result, GroupStabilityItem{
			GroupName:       name,
			ChannelCount:    chCountMap[g],
			TotalRequests:   total,
			SuccessCount:    consumeCnt,
			ErrorCount:      errorCnt,
			SuccessRate:     successRate,
			AvgResponseTime: consumeMap[g].AvgRT,
			HealthScore:     int(successRate),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].TotalRequests > result[j].TotalRequests
	})
	return result
}

func groupByModel(start, end int64) []GroupStabilityItem {
	type modelAgg struct {
		ModelName string
		Count     int64
		AvgRT     float64
	}

	var consumeStats []modelAgg
	model.LOG_DB.Model(&model.Log{}).
		Select("model_name, COUNT(*) as count, AVG(use_time) as avg_rt").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeConsume).
		Group("model_name").
		Scan(&consumeStats)

	consumeMap := make(map[string]modelAgg)
	for _, s := range consumeStats {
		consumeMap[s.ModelName] = s
	}

	var errorStats []modelAgg
	model.LOG_DB.Model(&model.Log{}).
		Select("model_name, COUNT(*) as count").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeError).
		Group("model_name").
		Scan(&errorStats)

	errorMap := make(map[string]int64)
	for _, s := range errorStats {
		errorMap[s.ModelName] = s.Count
	}

	allModels := make(map[string]bool)
	for k := range consumeMap {
		allModels[k] = true
	}
	for k := range errorMap {
		allModels[k] = true
	}

	result := make([]GroupStabilityItem, 0, len(allModels))
	for m := range allModels {
		if m == "" {
			continue
		}
		consumeCnt := consumeMap[m].Count
		errorCnt := errorMap[m]
		total := consumeCnt + errorCnt

		successRate := 100.0
		if total > 0 {
			successRate = float64(consumeCnt) / float64(total) * 100
		}

		result = append(result, GroupStabilityItem{
			GroupName:       m,
			TotalRequests:   total,
			SuccessCount:    consumeCnt,
			ErrorCount:      errorCnt,
			SuccessRate:     successRate,
			AvgResponseTime: consumeMap[m].AvgRT,
			HealthScore:     int(successRate),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].TotalRequests > result[j].TotalRequests
	})
	return result
}

func groupByChannelType(start, end int64) []GroupStabilityItem {
	// 先拿到所有 channel 的 id -> type 映射
	type chType struct {
		ID   int
		Type int
	}
	var chs []chType
	model.DB.Model(&model.Channel{}).Select("id, type").Find(&chs)
	idToType := make(map[int]int)
	typeChannelCount := make(map[int]int)
	for _, c := range chs {
		idToType[c.ID] = c.Type
		typeChannelCount[c.Type]++
	}

	type chanStat struct {
		ChannelID  int
		Count      int64
		AvgUseTime float64
	}

	var consumeStats []chanStat
	model.LOG_DB.Model(&model.Log{}).
		Select("channel_id, COUNT(*) as count, AVG(use_time) as avg_use_time").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeConsume).
		Group("channel_id").
		Scan(&consumeStats)

	var errorStats []chanStat
	model.LOG_DB.Model(&model.Log{}).
		Select("channel_id, COUNT(*) as count").
		Where("created_at >= ? AND created_at <= ? AND type = ?", start, end, model.LogTypeError).
		Group("channel_id").
		Scan(&errorStats)

	type typeAgg struct {
		Total    int64
		Errors   int64
		Success  int64
		AvgRTSum float64
		AvgRTCnt int
	}
	typeAggs := make(map[int]*typeAgg)

	for _, s := range consumeStats {
		t := idToType[s.ChannelID]
		if _, ok := typeAggs[t]; !ok {
			typeAggs[t] = &typeAgg{}
		}
		typeAggs[t].Success += s.Count
		typeAggs[t].Total += s.Count
		if s.AvgUseTime > 0 {
			typeAggs[t].AvgRTSum += s.AvgUseTime
			typeAggs[t].AvgRTCnt++
		}
	}
	for _, s := range errorStats {
		t := idToType[s.ChannelID]
		if _, ok := typeAggs[t]; !ok {
			typeAggs[t] = &typeAgg{}
		}
		typeAggs[t].Errors += s.Count
		typeAggs[t].Total += s.Count
	}

	result := make([]GroupStabilityItem, 0, len(typeAggs))
	for t, a := range typeAggs {
		successRate := 100.0
		if a.Total > 0 {
			successRate = float64(a.Success) / float64(a.Total) * 100
		}
		avgRT := 0.0
		if a.AvgRTCnt > 0 {
			avgRT = a.AvgRTSum / float64(a.AvgRTCnt)
		}
		result = append(result, GroupStabilityItem{
			GroupName:       constant.GetChannelTypeName(t),
			ChannelCount:    typeChannelCount[t],
			TotalRequests:   a.Total,
			SuccessCount:    a.Success,
			ErrorCount:      a.Errors,
			SuccessRate:     successRate,
			AvgResponseTime: avgRT,
			HealthScore:     int(successRate),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].TotalRequests > result[j].TotalRequests
	})
	return result
}

// ============== 告警统计 ==============

type AlertStatsTrendPoint struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type AlertTypeDist struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

type AlertStatsResp struct {
	Trend            []AlertStatsTrendPoint `json:"trend"`
	TypeDistribution []AlertTypeDist        `json:"type_distribution"`
}

func GetAlertStats(start, end int64) AlertStatsResp {
	resp := AlertStatsResp{}

	// 按日期聚合趋势
	type dateStat struct {
		Date  string
		Count int64
	}
	// 按日期聚合 — 兼容 SQLite / MySQL / PostgreSQL
	dateExpr := "DATE(created_at)"
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		dateExpr = "date(created_at)"
	} else if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		dateExpr = "TO_CHAR(created_at, 'YYYY-MM-DD')"
	}
	var trendStats []dateStat
	model.DB.Model(&model.AlertHistory{}).
		Select(dateExpr+" as date, COUNT(*) as count").
		Where("created_at >= ? AND created_at <= ?", time.Unix(start, 0), time.Unix(end, 0)).
		Group(dateExpr).
		Order("date ASC").
		Scan(&trendStats)
	for _, s := range trendStats {
		resp.Trend = append(resp.Trend, AlertStatsTrendPoint{Date: s.Date, Count: s.Count})
	}

	// 类型分布
	var typeStats []AlertTypeDist
	model.DB.Model(&model.AlertHistory{}).
		Select("type, COUNT(*) as count").
		Where("created_at >= ? AND created_at <= ?", time.Unix(start, 0), time.Unix(end, 0)).
		Group("type").
		Order("count DESC").
		Scan(&typeStats)
	resp.TypeDistribution = typeStats

	return resp
}
