package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
)

// CooldownManager 冷却管理器接口
type CooldownManager interface {
	// RecordFailure 记录失败，返回是否触发了冷却
	RecordFailure(cooldownKey string, errCategory string) bool
	// RecordSuccess 记录成功，重置冷却计数
	RecordSuccess(cooldownKey string)
	// IsCoolingDown 检查是否在冷却中
	IsCoolingDown(cooldownKey string) bool
	// GetCooldownInfo 获取冷却详情（管理面板用）
	GetCooldownInfo(cooldownKey string) *CooldownEntry
	// GetAllCoolingDown 获取所有冷却中的条目
	GetAllCoolingDown() []*CooldownEntry
	// ClearCooldown 手动清除指定冷却
	ClearCooldown(cooldownKey string)
	// ClearAllCooldowns 清除所有冷却
	ClearAllCooldowns()
	// GetLeastCooldown 全冷却降级：返回冷却剩余时间最短的 key
	GetLeastCooldown(cooldownKeys []string) string
	// Cleanup 定期清理已删除渠道的冷却数据
	Cleanup(activeChannelIDs []int)
	// SetDirectCooldown 直接设置冷却（不经过失败计数器），用于慢请求等非错误场景
	SetDirectCooldown(cooldownKey string, duration time.Duration)
}

// CooldownEntry 冷却条目
type CooldownEntry struct {
	CooldownKey      string `json:"cooldown_key"`
	ChannelID        int    `json:"channel_id"`
	KeyIndex         int    `json:"key_index,omitempty"`
	FailCount        int    `json:"fail_count"`
	CooldownCount    int    `json:"cooldown_count"`
	CooldownUntil    int64  `json:"cooldown_until"`
	ErrorCategory    string `json:"error_category"`
	LastFailTime     int64  `json:"last_fail_time"`
	RemainingSeconds int    `json:"remaining_seconds,omitempty"`
}

// GlobalCooldownManager 全局冷却管理器实例
var GlobalCooldownManager CooldownManager

// InitCooldownManager 初始化冷却管理器
func InitCooldownManager() {
	LoadCooldownConfig()
	if common.RedisEnabled && common.RDB != nil {
		GlobalCooldownManager = newRedisCooldownManager()
		common.SysLog("冷却系统已初始化（Redis 模式）")
	} else {
		GlobalCooldownManager = newLocalCooldownManager()
		common.SysLog("冷却系统已初始化（本地内存模式）")
	}
}

// BuildCooldownKey 构建冷却 key
// 普通渠道: "ch:123"
// 多 Key 渠道: "ch:123:2"（keyIndex=2）
func BuildCooldownKey(channelID int, usingKey string, isMultiKey bool, keys []string) string {
	if !isMultiKey || usingKey == "" {
		return fmt.Sprintf("ch:%d", channelID)
	}
	// 查找 keyIndex
	for i, k := range keys {
		if k == usingKey {
			return fmt.Sprintf("ch:%d:%d", channelID, i)
		}
	}
	return fmt.Sprintf("ch:%d", channelID)
}

// BuildCooldownKeySimple 简单构建冷却 key（无多 Key 场景）
func BuildCooldownKeySimple(channelID int) string {
	return fmt.Sprintf("ch:%d", channelID)
}

// ExtractChannelID 从冷却 key 中提取渠道 ID
func ExtractChannelID(cooldownKey string) int {
	parts := strings.Split(cooldownKey, ":")
	if len(parts) >= 2 {
		id, _ := strconv.Atoi(parts[1])
		return id
	}
	return 0
}

// calculateCooldownDuration 计算冷却时长（指数退避）
func calculateCooldownDuration(cooldownCount int, errCategory string) time.Duration {
	config := GetCooldownConfig()
	baseSec := config.GetBaseCooldownSeconds(errCategory)

	// 指数退避: base * 2^(cooldownCount-1)
	multiplier := 1
	for i := 1; i < cooldownCount; i++ {
		multiplier *= 2
	}
	totalSec := baseSec * multiplier

	// 限制在 [min, max] 范围
	if totalSec < config.MinCooldownSec {
		totalSec = config.MinCooldownSec
	}
	if totalSec > config.MaxCooldownSec {
		totalSec = config.MaxCooldownSec
	}

	return time.Duration(totalSec) * time.Second
}

// =====================================================
// 本地内存实现（单机模式 / 无 Redis 时使用）
// =====================================================

type localCooldownManager struct {
	entries sync.Map // map[string]*CooldownEntry
	locks   sync.Map // map[string]*sync.Mutex — 每个 cooldownKey 独立锁
}

func newLocalCooldownManager() *localCooldownManager {
	return &localCooldownManager{}
}

func (m *localCooldownManager) getLock(key string) *sync.Mutex {
	if lock, exists := m.locks.Load(key); exists {
		return lock.(*sync.Mutex)
	}
	newLock := &sync.Mutex{}
	actual, _ := m.locks.LoadOrStore(key, newLock)
	return actual.(*sync.Mutex)
}

func (m *localCooldownManager) getOrCreate(key string) *CooldownEntry {
	if entry, exists := m.entries.Load(key); exists {
		return entry.(*CooldownEntry)
	}
	newEntry := &CooldownEntry{
		CooldownKey: key,
		ChannelID:   ExtractChannelID(key),
	}
	actual, _ := m.entries.LoadOrStore(key, newEntry)
	return actual.(*CooldownEntry)
}

func (m *localCooldownManager) RecordFailure(cooldownKey string, errCategory string) bool {
	config := GetCooldownConfig()
	if !config.Enabled {
		return false
	}

	lock := m.getLock(cooldownKey)
	lock.Lock()
	defer lock.Unlock()

	entry := m.getOrCreate(cooldownKey)
	now := time.Now().Unix()

	// 如果已经在冷却中，不重复计数
	if entry.CooldownUntil > now {
		return false
	}

	entry.FailCount++
	entry.LastFailTime = now
	entry.ErrorCategory = errCategory

	if entry.FailCount >= config.FailThreshold {
		// 触发冷却
		entry.CooldownCount++
		duration := calculateCooldownDuration(entry.CooldownCount, errCategory)
		entry.CooldownUntil = now + int64(duration.Seconds())
		entry.FailCount = 0 // 重置失败计数，冷却结束后重新开始
		common.SysLog(fmt.Sprintf("渠道冷却触发: key=%s, 类型=%s, 冷却 %v, 第 %d 次冷却",
			cooldownKey, errCategory, duration, entry.CooldownCount))

		// 冷却次数达到阈值，自动禁用渠道（使用 status=3 自动禁用，后续可自动启用）
		if config.AutoBanAfterCooldowns > 0 && entry.CooldownCount >= config.AutoBanAfterCooldowns {
			channelID := ExtractChannelID(cooldownKey)
			go autoDisableChannel(channelID, entry.CooldownCount, errCategory)
		}

		return true
	}
	return false
}

// SetDirectCooldown 直接设置冷却（不经过失败计数器），用于慢请求等非错误场景
func (m *localCooldownManager) SetDirectCooldown(cooldownKey string, duration time.Duration) {
	config := GetCooldownConfig()
	if !config.Enabled {
		return
	}

	lock := m.getLock(cooldownKey)
	lock.Lock()
	defer lock.Unlock()

	entry := m.getOrCreate(cooldownKey)
	now := time.Now().Unix()

	// 如果已经在冷却中（比如之前真正的错误触发的），不覆盖
	if entry.CooldownUntil > now {
		return
	}

	entry.CooldownUntil = now + int64(duration.Seconds())
	entry.ErrorCategory = ErrCategorySlow
	common.SysLog(fmt.Sprintf("慢请求直接冷却: key=%s, 冷却 %v", cooldownKey, duration))
}

func (m *localCooldownManager) RecordSuccess(cooldownKey string) {
	lock := m.getLock(cooldownKey)
	lock.Lock()
	defer lock.Unlock()

	if entry, exists := m.entries.Load(cooldownKey); exists {
		e := entry.(*CooldownEntry)
		e.FailCount = 0
		e.CooldownCount = 0
		e.CooldownUntil = 0
		e.ErrorCategory = ""
	}
}

func (m *localCooldownManager) IsCoolingDown(cooldownKey string) bool {
	config := GetCooldownConfig()
	if !config.Enabled {
		return false
	}

	entry, exists := m.entries.Load(cooldownKey)
	if !exists {
		return false
	}
	return entry.(*CooldownEntry).CooldownUntil > time.Now().Unix()
}

func (m *localCooldownManager) GetCooldownInfo(cooldownKey string) *CooldownEntry {
	entry, exists := m.entries.Load(cooldownKey)
	if !exists {
		return nil
	}
	e := entry.(*CooldownEntry)
	now := time.Now().Unix()
	remaining := int(e.CooldownUntil - now)
	if remaining < 0 {
		remaining = 0
	}
	// 返回副本
	return &CooldownEntry{
		CooldownKey:      e.CooldownKey,
		ChannelID:        e.ChannelID,
		FailCount:        e.FailCount,
		CooldownCount:    e.CooldownCount,
		CooldownUntil:    e.CooldownUntil,
		ErrorCategory:    e.ErrorCategory,
		LastFailTime:     e.LastFailTime,
		RemainingSeconds: remaining,
	}
}

func (m *localCooldownManager) GetAllCoolingDown() []*CooldownEntry {
	var result []*CooldownEntry
	now := time.Now().Unix()
	m.entries.Range(func(key, value interface{}) bool {
		entry := value.(*CooldownEntry)
		if entry.CooldownUntil > now {
			remaining := int(entry.CooldownUntil - now)
			result = append(result, &CooldownEntry{
				CooldownKey:      entry.CooldownKey,
				ChannelID:        entry.ChannelID,
				FailCount:        entry.FailCount,
				CooldownCount:    entry.CooldownCount,
				CooldownUntil:    entry.CooldownUntil,
				ErrorCategory:    entry.ErrorCategory,
				LastFailTime:     entry.LastFailTime,
				RemainingSeconds: remaining,
			})
		}
		return true
	})
	return result
}

func (m *localCooldownManager) ClearCooldown(cooldownKey string) {
	m.entries.Delete(cooldownKey)
	m.locks.Delete(cooldownKey)
}

func (m *localCooldownManager) ClearAllCooldowns() {
	m.entries.Range(func(key, _ interface{}) bool {
		m.entries.Delete(key)
		return true
	})
	m.locks.Range(func(key, _ interface{}) bool {
		m.locks.Delete(key)
		return true
	})
}

func (m *localCooldownManager) GetLeastCooldown(cooldownKeys []string) string {
	var minKey string
	var minUntil int64 = 1<<63 - 1
	for _, key := range cooldownKeys {
		entry, exists := m.entries.Load(key)
		if !exists {
			return key // 没有冷却记录的直接返回
		}
		e := entry.(*CooldownEntry)
		if e.CooldownUntil < minUntil {
			minUntil = e.CooldownUntil
			minKey = key
		}
	}
	return minKey
}

func (m *localCooldownManager) Cleanup(activeChannelIDs []int) {
	activeSet := make(map[int]bool, len(activeChannelIDs))
	for _, id := range activeChannelIDs {
		activeSet[id] = true
	}
	m.entries.Range(func(key, _ interface{}) bool {
		channelID := ExtractChannelID(key.(string))
		if !activeSet[channelID] {
			m.entries.Delete(key)
			m.locks.Delete(key)
		}
		return true
	})
}

// =====================================================
// Redis 实现（集群模式，以 Redis 为 Source of Truth）
// =====================================================

type redisCooldownManager struct {
	localCache     sync.Map  // 本地读缓存（热路径加速）
	localCacheTime sync.Map  // 缓存写入时间
	cacheTTL       time.Duration
}

const redisCooldownPrefix = "newapi:cooldown:"

func newRedisCooldownManager() *redisCooldownManager {
	return &redisCooldownManager{
		cacheTTL: 5 * time.Second, // 本地缓存 TTL
	}
}

func (m *redisCooldownManager) redisKey(cooldownKey string) string {
	return redisCooldownPrefix + cooldownKey
}

func (m *redisCooldownManager) RecordFailure(cooldownKey string, errCategory string) bool {
	config := GetCooldownConfig()
	if !config.Enabled {
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 先从 Redis 加载当前状态
	entry := m.loadFromRedis(ctx, cooldownKey)
	if entry == nil {
		entry = &CooldownEntry{
			CooldownKey: cooldownKey,
			ChannelID:   ExtractChannelID(cooldownKey),
		}
	}

	now := time.Now().Unix()
	// 如果已在冷却中，不重复计数
	if entry.CooldownUntil > now {
		return false
	}

	entry.FailCount++
	entry.LastFailTime = now
	entry.ErrorCategory = errCategory

	triggered := false
	if entry.FailCount >= config.FailThreshold {
		entry.CooldownCount++
		duration := calculateCooldownDuration(entry.CooldownCount, errCategory)
		entry.CooldownUntil = now + int64(duration.Seconds())
		entry.FailCount = 0
		triggered = true
		common.SysLog(fmt.Sprintf("渠道冷却触发(Redis): key=%s, 类型=%s, 冷却 %v, 第 %d 次冷却",
			cooldownKey, errCategory, duration, entry.CooldownCount))

		// 冷却次数达到阈值，自动禁用渠道
		if config.AutoBanAfterCooldowns > 0 && entry.CooldownCount >= config.AutoBanAfterCooldowns {
			channelID := ExtractChannelID(cooldownKey)
			go autoDisableChannel(channelID, entry.CooldownCount, errCategory)
		}
	}

	// 保存到 Redis
	m.saveToRedis(ctx, cooldownKey, entry)

	// 清除本地缓存，使下次 IsCoolingDown 查 Redis
	m.localCache.Delete(cooldownKey)
	m.localCacheTime.Delete(cooldownKey)

	return triggered
}

func (m *redisCooldownManager) RecordSuccess(cooldownKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	common.RDB.Del(ctx, m.redisKey(cooldownKey))
	m.localCache.Delete(cooldownKey)
	m.localCacheTime.Delete(cooldownKey)
}

func (m *redisCooldownManager) IsCoolingDown(cooldownKey string) bool {
	config := GetCooldownConfig()
	if !config.Enabled {
		return false
	}

	// 先查本地缓存（热路径）
	if cachedTime, exists := m.localCacheTime.Load(cooldownKey); exists {
		if time.Since(cachedTime.(time.Time)) < m.cacheTTL {
			if cached, ok := m.localCache.Load(cooldownKey); ok {
				return cached.(bool)
			}
		}
	}

	// 本地缓存过期或不存在，查 Redis
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	entry := m.loadFromRedis(ctx, cooldownKey)
	cooling := entry != nil && entry.CooldownUntil > time.Now().Unix()

	// 更新本地缓存
	m.localCache.Store(cooldownKey, cooling)
	m.localCacheTime.Store(cooldownKey, time.Now())

	return cooling
}

func (m *redisCooldownManager) GetCooldownInfo(cooldownKey string) *CooldownEntry {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	entry := m.loadFromRedis(ctx, cooldownKey)
	if entry != nil {
		now := time.Now().Unix()
		remaining := int(entry.CooldownUntil - now)
		if remaining < 0 {
			remaining = 0
		}
		entry.RemainingSeconds = remaining
	}
	return entry
}

func (m *redisCooldownManager) GetAllCoolingDown() []*CooldownEntry {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var result []*CooldownEntry
	var cursor uint64
	for {
		keys, nextCursor, err := common.RDB.Scan(ctx, cursor, redisCooldownPrefix+"*", 100).Result()
		if err != nil {
			break
		}
		for _, rKey := range keys {
			cooldownKey := strings.TrimPrefix(rKey, redisCooldownPrefix)
			entry := m.loadFromRedis(ctx, cooldownKey)
			if entry != nil && entry.CooldownUntil > time.Now().Unix() {
				remaining := int(entry.CooldownUntil - time.Now().Unix())
				entry.RemainingSeconds = remaining
				result = append(result, entry)
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return result
}

func (m *redisCooldownManager) ClearCooldown(cooldownKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	common.RDB.Del(ctx, m.redisKey(cooldownKey))
	m.localCache.Delete(cooldownKey)
	m.localCacheTime.Delete(cooldownKey)
}

func (m *redisCooldownManager) ClearAllCooldowns() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var cursor uint64
	for {
		keys, nextCursor, err := common.RDB.Scan(ctx, cursor, redisCooldownPrefix+"*", 100).Result()
		if err != nil {
			break
		}
		for _, key := range keys {
			common.RDB.Del(ctx, key)
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	m.localCache = sync.Map{}
	m.localCacheTime = sync.Map{}
}

func (m *redisCooldownManager) GetLeastCooldown(cooldownKeys []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var minKey string
	var minUntil int64 = 1<<63 - 1
	for _, key := range cooldownKeys {
		entry := m.loadFromRedis(ctx, key)
		if entry == nil {
			return key
		}
		if entry.CooldownUntil < minUntil {
			minUntil = entry.CooldownUntil
			minKey = key
		}
	}
	return minKey
}

func (m *redisCooldownManager) Cleanup(activeChannelIDs []int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	activeSet := make(map[int]bool, len(activeChannelIDs))
	for _, id := range activeChannelIDs {
		activeSet[id] = true
	}

	var cursor uint64
	for {
		keys, nextCursor, err := common.RDB.Scan(ctx, cursor, redisCooldownPrefix+"*", 100).Result()
		if err != nil {
			break
		}
		for _, rKey := range keys {
			cooldownKey := strings.TrimPrefix(rKey, redisCooldownPrefix)
			channelID := ExtractChannelID(cooldownKey)
			if !activeSet[channelID] {
				common.RDB.Del(ctx, rKey)
				m.localCache.Delete(cooldownKey)
				m.localCacheTime.Delete(cooldownKey)
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
}

// --- Redis 序列化辅助 ---

func (m *redisCooldownManager) loadFromRedis(ctx context.Context, cooldownKey string) *CooldownEntry {
	data, err := common.RDB.Get(ctx, m.redisKey(cooldownKey)).Result()
	if err != nil {
		return nil
	}
	var entry CooldownEntry
	if err := common.UnmarshalJsonStr(data, &entry); err != nil {
		return nil
	}
	return &entry
}

func (m *redisCooldownManager) saveToRedis(ctx context.Context, cooldownKey string, entry *CooldownEntry) {
	data, err := common.Marshal(entry)
	if err != nil {
		common.SysError(fmt.Sprintf("冷却数据序列化失败: key=%s, err=%v", cooldownKey, err))
		return
	}
	config := GetCooldownConfig()
	// Redis TTL 设为最大冷却时间的 2 倍，确保数据不会在冷却期间过期
	ttl := time.Duration(config.MaxCooldownSec*2) * time.Second
	if err := common.RDB.Set(ctx, m.redisKey(cooldownKey), string(data), ttl).Err(); err != nil {
		common.SysError(fmt.Sprintf("冷却数据写入 Redis 失败: key=%s, err=%v", cooldownKey, err))
	}
}

// SetDirectCooldown 直接设置冷却（不经过失败计数器），用于慢请求等非错误场景（Redis 模式）
func (m *redisCooldownManager) SetDirectCooldown(cooldownKey string, duration time.Duration) {
	config := GetCooldownConfig()
	if !config.Enabled {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	entry := m.loadFromRedis(ctx, cooldownKey)
	if entry == nil {
		entry = &CooldownEntry{
			CooldownKey: cooldownKey,
			ChannelID:   ExtractChannelID(cooldownKey),
		}
	}

	now := time.Now().Unix()
	// 如果已经在冷却中，不覆盖
	if entry.CooldownUntil > now {
		return
	}

	entry.CooldownUntil = now + int64(duration.Seconds())
	entry.ErrorCategory = ErrCategorySlow

	m.saveToRedis(ctx, cooldownKey, entry)
	m.localCache.Delete(cooldownKey)
	m.localCacheTime.Delete(cooldownKey)
	common.SysLog(fmt.Sprintf("慢请求直接冷却(Redis): key=%s, 冷却 %v", cooldownKey, duration))
}

// autoDisableChannel 冷却次数达到阈值后自动禁用渠道
// 使用 ChannelStatusAutoDisabled(3)，后续测试成功可自动启用
// 注意：不使用 UpdateChannelStatus（MultiKey 传空 usingKey 会有边界问题），
// 直接操作 DB + 缓存更新整个渠道状态
func autoDisableChannel(channelID int, cooldownCount int, errCategory string) {
	reason := fmt.Sprintf("冷却次数达到阈值: %d 次, 最后错误类型: %s", cooldownCount, errCategory)

	// 直接 DB 更新渠道状态为自动禁用
	channel, err := model.GetChannelById(channelID, true)
	if err != nil || channel == nil {
		return
	}
	if channel.Status == common.ChannelStatusAutoDisabled || channel.Status == common.ChannelStatusManuallyDisabled {
		return // 已经禁用，不重复操作
	}

	// 记录禁用原因
	info := channel.GetOtherInfo()
	info["status_reason"] = reason
	info["status_time"] = common.GetTimestamp()
	channel.SetOtherInfo(info)
	channel.Status = common.ChannelStatusAutoDisabled
	if err := channel.SaveWithoutKey(); err != nil {
		common.SysError(fmt.Sprintf("冷却自动禁用渠道失败: channel=#%d, err=%v", channelID, err))
		return
	}

	// 更新缓存
	if common.MemoryCacheEnabled {
		model.CacheUpdateChannelStatus(channelID, common.ChannelStatusAutoDisabled)
	}
	// 更新 ability 表
	_ = model.UpdateAbilityStatus(channelID, false)

	// 通知管理员
	subject := fmt.Sprintf("通道 #%d 因连续冷却被自动禁用", channelID)
	NotifyRootUser(fmt.Sprintf("%s_%d_%d", dto.NotifyTypeChannelUpdate, channelID, common.ChannelStatusAutoDisabled), subject, reason)

	// 清除冷却状态，避免自动启用后立刻再次触发
	if GlobalCooldownManager != nil {
		GlobalCooldownManager.ClearCooldown(BuildCooldownKeySimple(channelID))
	}
	common.SysLog(fmt.Sprintf("渠道自动禁用: channel=#%d, %s", channelID, reason))
}
