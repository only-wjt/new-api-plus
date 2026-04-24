package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// NodeInfo 节点信息
type NodeInfo struct {
	NodeID        string `json:"node_id"`
	NodeType      string `json:"node_type"`
	NodeName      string `json:"node_name"`
	Version       string `json:"version"`
	ListenPort    string `json:"listen_port"`
	StartTime     int64  `json:"start_time"`
	LastHeartbeat int64  `json:"last_heartbeat"`
}

const nodeRedisPrefix = "newapi:nodes:"
const nodeHeartbeatInterval = 30 * time.Second
const nodeExpireTTL = 90 * time.Second

var nodeStartTime int64

// StartNodeHeartbeat 启动节点心跳（仅集群模式）
func StartNodeHeartbeat() {
	nodeStartTime = time.Now().Unix()

	if !common.RedisEnabled || common.RDB == nil {
		common.SysLog("非集群模式，跳过节点注册")
		return
	}

	// 立即注册一次
	registerNode()

	// 定时心跳
	go func() {
		ticker := time.NewTicker(nodeHeartbeatInterval)
		defer ticker.Stop()
		for range ticker.C {
			registerNode()
		}
	}()
	common.SysLog(fmt.Sprintf("节点心跳已启动: %s (每 %v 发送一次, %v 无心跳判定离线)",
		common.CurrentNodeID, nodeHeartbeatInterval, nodeExpireTTL))
}

// GetClusterNodes 获取所有在线节点
func GetClusterNodes() []NodeInfo {
	if !common.RedisEnabled || common.RDB == nil {
		// 非集群模式返回当前节点
		return []NodeInfo{GetCurrentNodeInfo()}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var nodes []NodeInfo
	var cursor uint64
	for {
		keys, nextCursor, err := common.RDB.Scan(ctx, cursor, nodeRedisPrefix+"*", 100).Result()
		if err != nil {
			break
		}
		for _, rKey := range keys {
			data, err := common.RDB.Get(ctx, rKey).Result()
			if err != nil {
				continue
			}
			var node NodeInfo
			if err := common.UnmarshalJsonStr(data, &node); err == nil {
				nodes = append(nodes, node)
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return nodes
}

// GetCurrentNodeInfo 获取当前节点信息
func GetCurrentNodeInfo() NodeInfo {
	port := common.GetEnvOrDefaultString("PORT", "3000")
	return NodeInfo{
		NodeID:        common.CurrentNodeID,
		NodeType:      common.GetNodeType(),
		NodeName:      common.NodeName,
		Version:       common.Version,
		ListenPort:    port,
		StartTime:     nodeStartTime,
		LastHeartbeat: time.Now().Unix(),
	}
}

func registerNode() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	info := GetCurrentNodeInfo()
	data, err := common.Marshal(info)
	if err != nil {
		common.SysError(fmt.Sprintf("节点信息序列化失败: %v", err))
		return
	}

	rKey := nodeRedisPrefix + common.CurrentNodeID
	// 节点信息中的 : 导致 key 较长，但 Redis 性能无影响
	// 使用 SetEX 设置带 TTL 的值
	if err := common.RDB.Set(ctx, rKey, string(data), nodeExpireTTL).Err(); err != nil {
		common.SysError(fmt.Sprintf("节点心跳注册失败: %v", err))
	}
}




// CleanupOfflineNodes 清理离线节点（由 Redis TTL 自动处理，无需手动调用）
// 保留此函数用于调试
func CleanupOfflineNodes() {
	if !common.RedisEnabled || common.RDB == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cleaned := 0
	var cursor uint64
	for {
		keys, nextCursor, err := common.RDB.Scan(ctx, cursor, nodeRedisPrefix+"*", 100).Result()
		if err != nil {
			break
		}
		for _, rKey := range keys {
			data, err := common.RDB.Get(ctx, rKey).Result()
			if err != nil {
				continue
			}
			var node NodeInfo
			if err := common.UnmarshalJsonStr(data, &node); err != nil {
				common.RDB.Del(ctx, rKey)
				cleaned++
				continue
			}
			if time.Now().Unix()-node.LastHeartbeat > int64(nodeExpireTTL.Seconds()) {
				common.RDB.Del(ctx, rKey)
				cleaned++
				nodeID := strings.TrimPrefix(rKey, nodeRedisPrefix)
				common.SysLog(fmt.Sprintf("清理离线节点: %s", nodeID))
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	if cleaned > 0 {
		common.SysLog(fmt.Sprintf("已清理 %d 个离线节点", cleaned))
	}
}
