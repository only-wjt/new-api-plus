package common

import "os"

// GetNodeType 返回当前节点类型
// primary: 运行定时任务的节点（有 Redis，非 slave）
// worker: 不运行定时任务的节点（NODE_TYPE=slave）
// standalone: 单机部署（无 Redis）
func GetNodeType() string {
	if os.Getenv("NODE_TYPE") == "slave" {
		return "worker"
	}
	if !RedisEnabled {
		return "standalone"
	}
	return "primary"
}

