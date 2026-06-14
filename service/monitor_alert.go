package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

var (
	alertCooldownMap   sync.Map
	lastDailyReportDay int32
	cpuHighCount       int32
	memHighCount       int32
	monitorCtx         context.Context
	monitorCancel      context.CancelFunc
)

func getSiteName() string {
	cfg := operation_setting.GetMonitorAlertSetting()
	if cfg.SiteName != "" {
		return cfg.SiteName
	}
	if common.SystemName != "" {
		return common.SystemName
	}
	if system_setting.ServerAddress != "" {
		return system_setting.ServerAddress
	}
	return "未命名站点"
}

func canAlert(alertType string, cooldownMinutes int) bool {
	if cooldownMinutes <= 0 {
		cooldownMinutes = 30
	}
	now := time.Now()
	cooldown := time.Duration(cooldownMinutes) * time.Minute

	// 原子操作：如果 key 不存在则写入当前时间
	actual, loaded := alertCooldownMap.LoadOrStore(alertType, now)
	if !loaded {
		// 首次告警，直接通过
		return true
	}
	lastTime := actual.(time.Time)
	if time.Since(lastTime) < cooldown {
		return false
	}
	// 冷却期已过，CAS 更新时间戳（避免并发重复发送）
	if alertCooldownMap.CompareAndSwap(alertType, actual, now) {
		return true
	}
	// CAS 失败说明其他 goroutine 已经更新，跳过
	return false
}

func sendMonitorAlert(sendKey string, alertType string, title string, desp string) error {
	siteName := getSiteName()
	fullTitle := fmt.Sprintf("[%s] %s", siteName, title)
	siteInfo := fmt.Sprintf("**站点**: %s", siteName)
	if system_setting.ServerAddress != "" {
		siteInfo += fmt.Sprintf(" (%s)", system_setting.ServerAddress)
	}
	fullDesp := fmt.Sprintf("## %s\n\n%s\n**时间**: %s\n\n%s",
		title, siteInfo, time.Now().Format("2006-01-02 15:04:05"), desp)

	var lastErr error
	for i := 0; i < 3; i++ {
		err := sendServerChanNotify(sendKey, dto.Notify{
			Type:    dto.NotifyTypeMonitorAlert,
			Title:   fullTitle,
			Content: fullDesp,
		})
		if err == nil {
			// 发送成功，记录到告警历史
			recordAlertHistory(alertType, fullTitle, fullDesp, "sent", "")
			return nil
		}
		lastErr = err
		if i < 2 {
			time.Sleep(time.Second * time.Duration(i+1))
		}
	}
	common.SysError(fmt.Sprintf("监控告警发送失败(重试3次): %v", lastErr))
	// 发送失败也记录到告警历史，便于排查
	recordAlertHistory(alertType, fullTitle, fullDesp, "failed", lastErr.Error())
	return lastErr
}

// recordAlertHistory 将告警记录写入数据库
func recordAlertHistory(alertType, title, content, status, errMsg string) {
	history := model.AlertHistory{
		Type:     alertType,
		Title:    title,
		Content:  content,
		Status:   status,
		ErrorMsg: errMsg,
	}
	if err := model.DB.Create(&history).Error; err != nil {
		common.SysError(fmt.Sprintf("告警历史落库失败: %v", err))
	}
}

// ForbiddenWordAlertContext 把告警所需的字段从 gin.Context / relayInfo 里拷出来，
// 供 gopool.Go 异步消费——避免在 goroutine 里读 c.Request 等已被回收的对象。
type ForbiddenWordAlertContext struct {
	RequestID         string
	TokenName         string
	UserEmail         string
	UserID            int
	ModelName         string
	RuleName          string
	Severity          string
	MatchedText       string
	OriginalSeverity  string
	ExemptRuleName    string
	ExemptMatchedText string
}

// BuildSevereForbiddenAlertDesp 拼装严重命中告警正文（Markdown）。
func BuildSevereForbiddenAlertDesp(ctx ForbiddenWordAlertContext) string {
	return fmt.Sprintf(
		"**Request ID**: %s\n**Token**: %s\n**User**: %s / ID: %d\n**Time**: %s\n**Rule**: %s\n**Severity**: %s\n**Model**: %s",
		ctx.RequestID, ctx.TokenName, ctx.UserEmail, ctx.UserID,
		time.Now().Format("2006-01-02 15:04:05"),
		ctx.RuleName, ctx.Severity, ctx.ModelName,
	)
}

// BuildDowngradeForbiddenAlertDesp 拼装降级命中告警正文（Markdown）。
func BuildDowngradeForbiddenAlertDesp(ctx ForbiddenWordAlertContext) string {
	return fmt.Sprintf(
		"**Request ID**: %s\n**Token**: %s\n**User**: %s / ID: %d\n**Time**: %s\n**Severe Rule**: %s（命中：%s）\n**Exempt Rule**: %s（命中：%s）\n**Model**: %s\n\n请求未被拦截，请确认豁免规则是否合理。",
		ctx.RequestID, ctx.TokenName, ctx.UserEmail, ctx.UserID,
		time.Now().Format("2006-01-02 15:04:05"),
		ctx.RuleName, ctx.MatchedText,
		ctx.ExemptRuleName, ctx.ExemptMatchedText,
		ctx.ModelName,
	)
}

func SendForbiddenWordAlert(title string, desp string) error {
	return sendForbiddenWordAlertImpl(dto.NotifyTypeForbiddenWordAlert, title, desp, "严重违禁词")
}

// SendForbiddenWordDowngradeAlert 在请求被 severe 规则命中但因 exempt 规则降级
// 为仅记录时发送的轻量告警。仅在配置开启时调用，由调用方控制。
func SendForbiddenWordDowngradeAlert(title string, desp string) error {
	return sendForbiddenWordAlertImpl(dto.NotifyTypeForbiddenWordDowngradeAlert, title, desp, "违禁词降级")
}

// sendForbiddenWordAlertImpl 应用 AlertCooldownMinutes 冷却，避免高 QPS 下的告警风暴。
// 冷却 key 以告警类型粒度区分（严重命中 / 降级命中各一条），同一类型在冷却窗口内只发一条。
// 想做"按规则名细分冷却"的话，调用方可以在 alertType 后拼上规则名传进 canAlert，本层只兜底。
func sendForbiddenWordAlertImpl(alertType, title, desp, logLabel string) error {
	cfg := operation_setting.GetMonitorAlertSetting()
	if cfg.ServerChanSendKey == "" {
		common.SysLog(fmt.Sprintf("Server酱 SendKey 未配置，跳过%s告警", logLabel))
		return nil
	}
	if !canAlert(alertType, cfg.AlertCooldownMinutes) {
		// 仍在冷却窗口里——丢弃本次告警，避免刷屏。
		return nil
	}
	return sendMonitorAlert(cfg.ServerChanSendKey, alertType, title, desp)
}

func SendTestAlert() error {
	cfg := operation_setting.GetMonitorAlertSetting()
	if cfg.ServerChanSendKey == "" {
		return fmt.Errorf("Server酱 SendKey 未配置")
	}

	status := common.GetSystemStatus()
	desp := fmt.Sprintf("这是一条测试消息，用于验证 Server酱推送是否配置正确。\n\n"+
		"**当前系统状态**:\n- CPU: %.1f%%\n- 内存: %.1f%%\n- 磁盘: %.1f%%\n\n"+
		"如果您收到了这条消息，说明配置已生效 ✅",
		status.CPUUsage, status.MemoryUsage, status.DiskUsage)

	return sendMonitorAlert(cfg.ServerChanSendKey, "test", "测试告警", desp)
}

func StartMonitorAlertTask() {
	monitorCtx, monitorCancel = context.WithCancel(context.Background())
	go func() {
		common.SysLog("监控告警服务已启动")
		for {
			select {
			case <-monitorCtx.Done():
				common.SysLog("监控告警服务已停止")
				return
			default:
			}

			cfg := operation_setting.GetMonitorAlertSetting()
			if !cfg.Enabled || cfg.ServerChanSendKey == "" {
				time.Sleep(30 * time.Second)
				continue
			}

			runAllChecks(monitorCtx, cfg)

			interval := time.Duration(cfg.CheckIntervalMinutes) * time.Minute
			if interval < time.Minute {
				interval = time.Minute
			}

			select {
			case <-monitorCtx.Done():
				return
			case <-time.After(interval):
			}
		}
	}()
}

func StopMonitorAlertTask() {
	if monitorCancel != nil {
		monitorCancel()
	}
}

func runAllChecks(ctx context.Context, cfg *operation_setting.MonitorAlertSetting) {
	defer func() {
		if r := recover(); r != nil {
			common.SysError(fmt.Sprintf("监控告警检查异常: %v", r))
		}
	}()

	if cfg.CPUAlertEnabled {
		checkCPU(cfg)
	}
	if cfg.MemoryAlertEnabled {
		checkMemory(cfg)
	}
	if cfg.DiskAlertEnabled {
		checkDisk(cfg)
	}
	if cfg.ChannelMassFailEnabled {
		checkChannelMassFail(cfg)
	}
	if cfg.AllChannelDownEnabled {
		checkAllChannelDown(cfg)
	}
	if cfg.ErrorRateAlertEnabled {
		checkErrorRate(cfg)
	}
	if cfg.SlowRequestAlertEnabled {
		checkSlowRequests(cfg)
	}
	if cfg.DailyReportEnabled {
		checkDailyReport(cfg)
	}
	if cfg.BalanceAlertEnabled {
		checkLowBalance(cfg)
	}
	if cfg.QuotaExhaustedAlertEnabled {
		checkQuotaExhausted(cfg)
	}
}

func checkLowBalance(cfg *operation_setting.MonitorAlertSetting) {
	if cfg.LowBalanceThreshold <= 0 {
		return
	}

	var channels []model.Channel
	// 找到已启用、且确实支持/获取过余额、并且余额低于阈值的渠道
	model.DB.Where("status = ? AND balance_updated_time > 0 AND balance <= ?", common.ChannelStatusEnabled, cfg.LowBalanceThreshold).Find(&channels)

	if len(channels) > 0 {
		if canAlert("low_balance", cfg.AlertCooldownMinutes) {
			var details strings.Builder
			for _, ch := range channels {
				details.WriteString(fmt.Sprintf("- [%d] %s: **$%.2f**\n", ch.Id, ch.Name, ch.Balance))
			}

			sendMonitorAlert(cfg.ServerChanSendKey, "low_balance", "渠道余额预警",
				fmt.Sprintf("检测到 **%d** 个渠道余额不足 (<= $%.2f)。\n\n### 告警渠道列表\n%s\n请及时跟进充值，以免影响线上业务承接。",
					len(channels), cfg.LowBalanceThreshold, details.String()))
		}
	}
}

// checkQuotaExhausted 第二手准备：扫描最近一段时间的错误日志
// 捕获上游返回的 insufficient_quota / quota exceeded / 余额不足 等关键词
// 即使渠道不支持余额查询（404/尚未实现），也能通过报错日志精准兜底告警
func checkQuotaExhausted(cfg *operation_setting.MonitorAlertSetting) {
	since := time.Now().Add(-time.Duration(cfg.CheckIntervalMinutes) * time.Minute).Unix()

	// 查询最近 N 分钟内的所有错误日志
	var errorLogs []model.Log
	model.LOG_DB.Where("created_at >= ? AND type = ?", since, model.LogTypeError).
		Select("id, channel_id, content").
		Limit(500).
		Find(&errorLogs)

	if len(errorLogs) == 0 {
		return
	}

	// 额度耗尽关键词
	quotaKeywords := []string{
		"insufficient_quota",
		"quota exceeded",
		"rate limit exceeded",
		"余额不足",
		"account_deactivated",
		"billing_not_active",
		"exceeded your current quota",
	}

	// 按渠道 ID 聚合命中的日志
	channelHits := make(map[int]int)
	for _, log := range errorLogs {
		lower := strings.ToLower(log.Content)
		for _, kw := range quotaKeywords {
			if strings.Contains(lower, kw) {
				channelHits[log.ChannelId]++
				break
			}
		}
	}

	if len(channelHits) == 0 {
		return
	}

	if !canAlert("quota_exhausted", cfg.AlertCooldownMinutes) {
		return
	}

	// 查询渠道名称
	var channelIds []int
	for id := range channelHits {
		channelIds = append(channelIds, id)
	}
	var channels []model.Channel
	model.DB.Where("id IN ?", channelIds).Select("id, name").Find(&channels)
	channelNameMap := make(map[int]string)
	for _, ch := range channels {
		channelNameMap[ch.Id] = ch.Name
	}

	var details strings.Builder
	totalHits := 0
	for chId, count := range channelHits {
		name := channelNameMap[chId]
		if name == "" {
			name = fmt.Sprintf("渠道#%d", chId)
		}
		details.WriteString(fmt.Sprintf("- [%d] %s: **%d** 次\n", chId, name, count))
		totalHits += count
	}

	sendMonitorAlert(cfg.ServerChanSendKey, "quota_exhausted", "上游额度耗尽告警（日志兜底）",
		fmt.Sprintf("最近 **%d** 分钟内，检测到 **%d** 个渠道共 **%d** 次额度不足/限流错误。\n\n"+
			"### 受影响渠道\n%s\n"+
			"> 💡 此告警基于错误日志异步分析，适用于不支持余额查询的上游渠道。\n"+
			"> 请立即检查对应渠道的上游账户余额并及时充值。",
			cfg.CheckIntervalMinutes, len(channelHits), totalHits, details.String()))
}

func checkCPU(cfg *operation_setting.MonitorAlertSetting) {
	status := common.GetSystemStatus()
	if status.CPUUsage > float64(cfg.CPUAlertThreshold) {
		count := atomic.AddInt32(&cpuHighCount, 1)
		if count >= 2 && canAlert("cpu_high", cfg.AlertCooldownMinutes) {
			sendMonitorAlert(cfg.ServerChanSendKey, "cpu_high", "CPU 使用率过高",
				fmt.Sprintf("CPU 使用率已达 **%.1f%%**，超过阈值 %d%%。\n\n请检查是否有异常进程占用资源。",
					status.CPUUsage, cfg.CPUAlertThreshold))
		}
	} else {
		atomic.StoreInt32(&cpuHighCount, 0)
	}
}

func checkMemory(cfg *operation_setting.MonitorAlertSetting) {
	status := common.GetSystemStatus()
	if status.MemoryUsage > float64(cfg.MemoryAlertThreshold) {
		count := atomic.AddInt32(&memHighCount, 1)
		if count >= 2 && canAlert("memory_high", cfg.AlertCooldownMinutes) {
			sendMonitorAlert(cfg.ServerChanSendKey, "memory_high", "内存使用率过高",
				fmt.Sprintf("内存使用率已达 **%.1f%%**，超过阈值 %d%%。\n\n请检查是否存在内存泄漏或需要扩容。",
					status.MemoryUsage, cfg.MemoryAlertThreshold))
		}
	} else {
		atomic.StoreInt32(&memHighCount, 0)
	}
}

func checkDisk(cfg *operation_setting.MonitorAlertSetting) {
	status := common.GetSystemStatus()
	if status.DiskUsage > float64(cfg.DiskAlertThreshold) {
		if canAlert("disk_high", cfg.AlertCooldownMinutes) {
			sendMonitorAlert(cfg.ServerChanSendKey, "disk_high", "磁盘空间不足",
				fmt.Sprintf("磁盘使用率已达 **%.1f%%**，超过阈值 %d%%。\n\n请及时清理磁盘空间。",
					status.DiskUsage, cfg.DiskAlertThreshold))
		}
	}
}

func checkChannelMassFail(cfg *operation_setting.MonitorAlertSetting) {
	since := time.Now().Add(-time.Duration(cfg.CheckIntervalMinutes) * time.Minute).Unix()
	var disabledCount int64
	model.DB.Model(&model.Channel{}).
		Where("status = ? AND test_time >= ?", common.ChannelStatusAutoDisabled, since).
		Count(&disabledCount)

	if int(disabledCount) >= cfg.ChannelMassFailCount {
		if canAlert("channel_mass_fail", cfg.AlertCooldownMinutes) {
			var channels []model.Channel
			model.DB.Select("id, name").
				Where("status = ? AND test_time >= ?", common.ChannelStatusAutoDisabled, since).
				Limit(10).Find(&channels)

			var details strings.Builder
			details.WriteString(fmt.Sprintf("最近 %d 分钟内 **%d** 个渠道被自动禁用：\n\n",
				cfg.CheckIntervalMinutes, disabledCount))
			details.WriteString("| 渠道 | ID |\n|------|----|\n")
			for _, ch := range channels {
				details.WriteString(fmt.Sprintf("| %s | #%d |\n", ch.Name, ch.Id))
			}
			details.WriteString("\n请及时检查上游服务状态。")

			sendMonitorAlert(cfg.ServerChanSendKey, "channel_mass_fail", "渠道大面积故障", details.String())
		}
	}
}

func checkAllChannelDown(cfg *operation_setting.MonitorAlertSetting) {
	var enabledCount int64
	model.DB.Model(&model.Channel{}).
		Where("status = ?", common.ChannelStatusEnabled).
		Count(&enabledCount)

	if enabledCount == 0 {
		var totalCount int64
		model.DB.Model(&model.Channel{}).Count(&totalCount)
		if totalCount > 0 {
			if canAlert("all_channel_down", cfg.AlertCooldownMinutes) {
				sendMonitorAlert(cfg.ServerChanSendKey, "all_channel_down", "严重: 所有渠道不可用",
					fmt.Sprintf("当前所有 **%d** 个渠道均处于禁用状态，服务已完全中断！\n\n请立即检查并恢复渠道。",
						totalCount))
			}
		}
	}
}

func checkErrorRate(cfg *operation_setting.MonitorAlertSetting) {
	since := time.Now().Add(-time.Duration(cfg.CheckIntervalMinutes) * time.Minute).Unix()

	var consumeCount, errorCount int64
	model.LOG_DB.Model(&model.Log{}).Where("created_at >= ? AND type = ?", since, model.LogTypeConsume).Count(&consumeCount)
	model.LOG_DB.Model(&model.Log{}).Where("created_at >= ? AND type = ?", since, model.LogTypeError).Count(&errorCount)

	total := consumeCount + errorCount
	if total < int64(cfg.ErrorRateMinSamples) {
		return
	}

	errorRate := float64(errorCount) / float64(total) * 100
	if errorRate > float64(cfg.ErrorRateThreshold) {
		if canAlert("error_rate", cfg.AlertCooldownMinutes) {
			sendMonitorAlert(cfg.ServerChanSendKey, "error_rate", "错误率异常",
				fmt.Sprintf("最近 %d 分钟错误率 **%.1f%%** (%d/%d)，超过阈值 %d%%。\n\n请检查渠道和上游服务状态。",
					cfg.CheckIntervalMinutes, errorRate, errorCount, total, cfg.ErrorRateThreshold))
		}
	}
}

func checkSlowRequests(cfg *operation_setting.MonitorAlertSetting) {
	since := time.Now().Add(-time.Duration(cfg.CheckIntervalMinutes) * time.Minute).Unix()

	// 排除图片/音频等天然耗时长的非文本模型
	excludeModels := []string{"dall-e%", "midjourney%", "mj-%", "stable-diffusion%", "tts-%", "whisper%", "suno%"}

	// SQL 粗查：获取最近 N 分钟内的消费日志（排除非文本模型）
	tx := model.LOG_DB.Model(&model.Log{}).
		Where("created_at >= ? AND type = ?", since, model.LogTypeConsume)
	for _, pattern := range excludeModels {
		tx = tx.Where("model_name NOT LIKE ?", pattern)
	}

	var logs []model.Log
	tx.Select("id, is_stream, use_time, other").
		Limit(500).
		Find(&logs)

	if len(logs) == 0 {
		return
	}

	// Go 精筛：按流式/非流式分别判定
	var slowCount int
	for _, log := range logs {
		if log.IsStream {
			// 流式请求：从 other JSON 解析 frt（毫秒）
			frt := extractFrt(log.Other)
			ttfbSec := cfg.SlowStreamTtfbThresholdSec
			if ttfbSec <= 0 {
				ttfbSec = 10
			}
			if frt > 0 && frt/1000 > float64(ttfbSec) {
				slowCount++
			}
		} else {
			// 非流式请求：use_time（秒）
			if log.UseTime > cfg.SlowRequestThresholdSec {
				slowCount++
			}
		}
	}

	if slowCount >= cfg.SlowRequestMinCount {
		if canAlert("slow_request", cfg.AlertCooldownMinutes) {
			sendMonitorAlert(cfg.ServerChanSendKey, "slow_request", "慢请求告警",
				fmt.Sprintf("最近 %d 分钟内检测到 **%d** 个慢请求（阈值 %d 个）。\n\n"+
					"**判定规则**：\n"+
					"- 非流式请求：总耗时 > %d 秒\n"+
					"- 流式请求：首字延迟 > %d 秒\n"+
					"- 已排除图片/音频等非文本模型\n\n"+
					"请检查上游服务响应速度。",
					cfg.CheckIntervalMinutes, slowCount, cfg.SlowRequestMinCount,
					cfg.SlowRequestThresholdSec, cfg.SlowStreamTtfbThresholdSec))
		}
	}
}

// extractFrt 从 other JSON 字符串中解析出 frt（首字延迟，毫秒）
func extractFrt(otherStr string) float64 {
	if otherStr == "" {
		return 0
	}
	var m map[string]interface{}
	if err := common.Unmarshal([]byte(otherStr), &m); err != nil {
		return 0
	}
	if frt, ok := m["frt"]; ok {
		switch v := frt.(type) {
		case float64:
			return v
		case int:
			return float64(v)
		}
	}
	return 0
}

func checkDailyReport(cfg *operation_setting.MonitorAlertSetting) {
	// 使用配置的时区（而非服务器系统时区）
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		loc = time.Local
	}
	now := time.Now().In(loc)
	currentDay := int32(now.YearDay())
	lastDay := atomic.LoadInt32(&lastDailyReportDay)

	if now.Hour() != cfg.DailyReportHour || currentDay == lastDay {
		return
	}

	if !atomic.CompareAndSwapInt32(&lastDailyReportDay, lastDay, currentDay) {
		return
	}

	yesterday := now.Add(-24 * time.Hour)
	startOfDay := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 0, 0, 0, 0, loc).Unix()
	endOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).Unix()

	var consumeCount, errorCount int64

	model.LOG_DB.Model(&model.Log{}).Where("created_at >= ? AND created_at < ? AND type = ?",
		startOfDay, endOfDay, model.LogTypeConsume).Count(&consumeCount)
	model.LOG_DB.Model(&model.Log{}).Where("created_at >= ? AND created_at < ? AND type = ?",
		startOfDay, endOfDay, model.LogTypeError).Count(&errorCount)

	type QuotaStat struct {
		TotalQuota      int64
		TotalPrompt     int64
		TotalCompletion int64
		AvgLatency      float64
	}
	var qs QuotaStat
	model.LOG_DB.Model(&model.Log{}).
		Select("COALESCE(SUM(quota),0) as total_quota, COALESCE(SUM(prompt_tokens),0) as total_prompt, COALESCE(SUM(completion_tokens),0) as total_completion, COALESCE(AVG(use_time),0) as avg_latency").
		Where("created_at >= ? AND created_at < ? AND type = ?", startOfDay, endOfDay, model.LogTypeConsume).
		Scan(&qs)

	totalReq := consumeCount + errorCount
	successRate := float64(0)
	if totalReq > 0 {
		successRate = float64(consumeCount) / float64(totalReq) * 100
	}

	var enabledChannels, disabledChannels int64
	model.DB.Model(&model.Channel{}).Where("status = ?", common.ChannelStatusEnabled).Count(&enabledChannels)
	model.DB.Model(&model.Channel{}).Where("status = ?", common.ChannelStatusAutoDisabled).Count(&disabledChannels)

	status := common.GetSystemStatus()

	type ModelStat struct {
		ModelName string
		Cnt       int64
	}
	var topModels []ModelStat
	model.LOG_DB.Model(&model.Log{}).
		Select("model_name, COUNT(*) as cnt").
		Where("created_at >= ? AND created_at < ? AND type = ?", startOfDay, endOfDay, model.LogTypeConsume).
		Group("model_name").Order("cnt DESC").Limit(5).Scan(&topModels)

	var desp strings.Builder
	desp.WriteString(fmt.Sprintf("### 请求统计\n- 总请求数: **%d**\n- 成功请求: **%d** (%.1f%%)\n- 失败请求: **%d**\n- 平均延迟: **%.2f ms**\n\n",
		totalReq, consumeCount, successRate, errorCount, qs.AvgLatency))
	desp.WriteString(fmt.Sprintf("### Token 消耗\n- Prompt Tokens: **%d**\n- Completion Tokens: **%d**\n- 总消耗额度: **%d**\n\n",
		qs.TotalPrompt, qs.TotalCompletion, qs.TotalQuota))
	desp.WriteString(fmt.Sprintf("### 渠道状态\n- 正常渠道: **%d**\n- 异常渠道: **%d**\n\n",
		enabledChannels, disabledChannels))

	if len(topModels) > 0 {
		desp.WriteString("### Top 5 活跃模型\n")
		for i, m := range topModels {
			desp.WriteString(fmt.Sprintf("%d. %s — %d 次\n", i+1, m.ModelName, m.Cnt))
		}
		desp.WriteString("\n")
	}

	desp.WriteString(fmt.Sprintf("### 系统资源\n- CPU: %.1f%%\n- 内存: %.1f%%\n- 磁盘: %.1f%%\n",
		status.CPUUsage, status.MemoryUsage, status.DiskUsage))

	sendMonitorAlert(cfg.ServerChanSendKey, "daily_report",
		fmt.Sprintf("每日运营日报 - %s", yesterday.Format("2006-01-02")),
		desp.String())
}
