package trajectory

// session.go
// session id 生成（简化版）：把"同一轮对话的多次 call"归到同一个 sid。
// 优先级：
//  1. metadata.user_id（Claude Code 会传 session_xxx，质量最高）。
//  2. 带 cache_control ephemeral 的 cacheable content hash（同一会话稳定）。
//  3. system + 首条 user message 文本摘要 hash。
//  4. 都没有 → 空串（调用方用 uuid 兜底）。

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

// sessionHash 从请求体推导稳定 session id。
func sessionHash(reqBody []byte) string {
	// 1. metadata.user_id 优先。
	if uid := strings.TrimSpace(gjson.GetBytes(reqBody, "metadata.user_id").String()); uid != "" {
		return hashStr("uid\x00" + uid)
	}

	// 2. ephemeral cacheable content。
	var cacheable strings.Builder
	gjson.GetBytes(reqBody, "system").ForEach(func(_, b gjson.Result) bool {
		if b.Get("cache_control.type").String() == "ephemeral" {
			cacheable.WriteString(b.Get("text").String())
		}
		return true
	})
	gjson.GetBytes(reqBody, "messages").ForEach(func(_, m gjson.Result) bool {
		m.Get("content").ForEach(func(_, b gjson.Result) bool {
			if b.Get("cache_control.type").String() == "ephemeral" {
				cacheable.WriteString(b.Get("text").String())
			}
			return true
		})
		return true
	})
	if cacheable.Len() > 0 {
		return hashStr(cacheable.String())
	}

	// 3. system + 首条 user 摘要。
	sys := gjson.GetBytes(reqBody, "system").String()
	firstUser := gjson.GetBytes(reqBody, "messages.0").String()
	if sys != "" || firstUser != "" {
		return hashStr(sys + "\x00" + firstUser)
	}
	return ""
}

func hashStr(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// orUUID 空串兜底为 uuid。
func orUUID(s string) string {
	if strings.TrimSpace(s) == "" {
		return uuid.NewString()
	}
	return s
}
