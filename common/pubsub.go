package common

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
)

// Pub/Sub 频道名称
const (
	PubSubChannelSync = "newapi:sync:channel"
	PubSubOptionSync  = "newapi:sync:option"
)

// CurrentNodeID 当前节点唯一标识
var CurrentNodeID string
var pubsubInitOnce sync.Once
var pubsubCtx context.Context
var pubsubCancel context.CancelFunc

// SyncMessage Pub/Sub 同步消息结构
type SyncMessage struct {
	SourceNodeID string `json:"src"`
	Action       string `json:"action"`
	TargetID     int    `json:"target_id,omitempty"`
	NewStatus    int    `json:"new_status,omitempty"`
	Timestamp    int64  `json:"ts"`
}

// InitNodeID 初始化当前节点唯一标识
func InitNodeID() {
	hostname, _ := os.Hostname()
	suffix := generateRandomSuffix(6)
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	CurrentNodeID = fmt.Sprintf("%s:%s:%s", hostname, port, suffix)
	SysLog(fmt.Sprintf("节点 ID 初始化完成: %s (类型: %s)", CurrentNodeID, GetNodeType()))
}

// PublishChannelStatusChange 发布渠道状态变更（增量同步）
func PublishChannelStatusChange(channelID int, newStatus int) {
	if !RedisEnabled || RDB == nil {
		return
	}
	msg := SyncMessage{
		SourceNodeID: CurrentNodeID,
		Action:       "status_changed",
		TargetID:     channelID,
		NewStatus:    newStatus,
		Timestamp:    time.Now().Unix(),
	}
	publishSync(PubSubChannelSync, msg)
}

// PublishChannelFullSync 发布渠道全量同步通知
func PublishChannelFullSync(action string, channelID int) {
	if !RedisEnabled || RDB == nil {
		return
	}
	msg := SyncMessage{
		SourceNodeID: CurrentNodeID,
		Action:       action,
		TargetID:     channelID,
		Timestamp:    time.Now().Unix(),
	}
	publishSync(PubSubChannelSync, msg)
}

// PublishOptionSync 发布 Option 变更通知
func PublishOptionSync() {
	if !RedisEnabled || RDB == nil {
		return
	}
	msg := SyncMessage{
		SourceNodeID: CurrentNodeID,
		Action:       "option_updated",
		Timestamp:    time.Now().Unix(),
	}
	publishSync(PubSubOptionSync, msg)
}

// SubscribeSync 订阅同步消息
// handler 接收频道名和原始消息字符串
func SubscribeSync(handler func(channel, message string)) {
	if !RedisEnabled || RDB == nil {
		return
	}
	pubsubInitOnce.Do(func() {
		pubsubCtx, pubsubCancel = context.WithCancel(context.Background())
		go subscribeSyncLoop(pubsubCtx, handler)
	})
}

// StopPubSub 停止 Pub/Sub 订阅
func StopPubSub() {
	if pubsubCancel != nil {
		pubsubCancel()
	}
}

// IsSelfMessage 判断消息是否来自自身节点
func IsSelfMessage(msg *SyncMessage) bool {
	return msg.SourceNodeID == CurrentNodeID
}

// --- 内部实现 ---

func publishSync(channel string, msg SyncMessage) {
	data, err := Marshal(msg)
	if err != nil {
		SysError(fmt.Sprintf("Pub/Sub 消息序列化失败: %v", err))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := RDB.Publish(ctx, channel, string(data)).Err(); err != nil {
		SysError(fmt.Sprintf("Pub/Sub 发布失败: channel=%s, err=%v", channel, err))
	}
}

func subscribeSyncLoop(ctx context.Context, handler func(channel, message string)) {
	for {
		select {
		case <-ctx.Done():
			SysLog("Pub/Sub 订阅已停止")
			return
		default:
		}

		err := subscribeOnce(ctx, handler)
		if err != nil {
			if ctx.Err() != nil {
				// 上下文已取消，正常退出
				return
			}
			SysError(fmt.Sprintf("Pub/Sub 订阅断开，5 秒后重连: %v", err))
			// 断线重连等待
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}
}

func subscribeOnce(ctx context.Context, handler func(channel, message string)) error {
	sub := RDB.Subscribe(ctx, PubSubChannelSync, PubSubOptionSync)
	defer sub.Close()

	// 等待订阅确认
	_, err := sub.Receive(ctx)
	if err != nil {
		return fmt.Errorf("Pub/Sub Receive 失败: %w", err)
	}

	SysLog(fmt.Sprintf("Pub/Sub 订阅成功: [%s, %s]", PubSubChannelSync, PubSubOptionSync))

	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-ch:
			if !ok {
				return fmt.Errorf("Pub/Sub 频道已关闭")
			}
			// 异步处理，避免阻塞消息接收
			go func(m *redis.Message) {
				defer func() {
					if r := recover(); r != nil {
						SysError(fmt.Sprintf("Pub/Sub 消息处理异常: %v", r))
					}
				}()
				handler(m.Channel, m.Payload)
			}(msg)
		}
	}
}

func generateRandomSuffix(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, length)
	for i := range result {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		result[i] = charset[n.Int64()]
	}
	return string(result)
}
