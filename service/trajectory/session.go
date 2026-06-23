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

// sessionHashOpenAI 从 OpenAI 格式请求体推导稳定 session id。
// OpenAI chat/completions 无 metadata.user_id，system 也是 messages 里的一条 role，
// 故优先级：
//  1. 顶层 user 字段（OpenAI 标准的终端用户标识，若客户端传了）。
//  2. 首条 system message + 首条 user message 的文本摘要 hash（同一会话稳定）。
//  3. 都没有 → 空串（调用方用 uuid 兜底）。
//
// content 可能是字符串或 [{type:text,text:...}] 数组，两种都取其文本。
func sessionHashOpenAI(reqBody []byte) string {
	if uid := strings.TrimSpace(gjson.GetBytes(reqBody, "user").String()); uid != "" {
		return hashStr("uid\x00" + uid)
	}

	var firstSystem, firstUser string
	gjson.GetBytes(reqBody, "messages").ForEach(func(_, m gjson.Result) bool {
		role := m.Get("role").String()
		if role == "system" && firstSystem == "" {
			firstSystem = openAIMessageText(m.Get("content"))
		}
		if role == "user" && firstUser == "" {
			firstUser = openAIMessageText(m.Get("content"))
		}
		return firstUser == "" || firstSystem == "" // 两个都拿到就停
	})
	if firstSystem != "" || firstUser != "" {
		return hashStr(firstSystem + "\x00" + firstUser)
	}
	return ""
}

// openAIMessageText 取一条 OpenAI message 的文本：content 为字符串直接返回；
// 为数组则拼接其中所有 text 块。
func openAIMessageText(content gjson.Result) string {
	if content.Type == gjson.String {
		return content.String()
	}
	var b strings.Builder
	content.ForEach(func(_, part gjson.Result) bool {
		if part.Get("type").String() == "text" {
			b.WriteString(part.Get("text").String())
		}
		return true
	})
	return b.String()
}

// orUUID 空串兜底为 uuid。
func orUUID(s string) string {
	if strings.TrimSpace(s) == "" {
		return uuid.NewString()
	}
	return s
}
