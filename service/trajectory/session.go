package trajectory

// session.go
// session id 生成：把"同一轮对话的多次 call"准确归到同一个 sid。
// 口径（确定性、非模糊匹配）：
//  1. 显式 session id（最准）：Claude 的 metadata.user_id；OpenAI/Gemini 的顶层 user。
//  2. 稳定文本锚点：hash(system 文本 + 首条 user 消息文本)。只取文本、剥离 cache_control
//     等易变字段，故同一会话随轮次增长 / cache breakpoint 漂移时 sid 保持不变。
//  3. 都没有 → 空串（调用方用 uuid 兜底，宁可拆成单 call 也不误并）。
//
// 注意：此前用「带 cache_control ephemeral 的 cacheable content hash」做锚点，
// 因 breakpoint 漂移会把同一 session 拆开，已弃用（不准的主因）。

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

// sessionHash 从 Claude 原生请求体推导稳定 session id。
func sessionHash(reqBody []byte) string {
	// 1. metadata.user_id 优先（Claude Code 传 session_xxx，质量最高）。
	if uid := strings.TrimSpace(gjson.GetBytes(reqBody, "metadata.user_id").String()); uid != "" {
		return hashStr("uid\x00" + uid)
	}

	// 2. 稳定文本锚点：system 文本 + 首条 user 消息文本（剥离 cache_control 等易变字段）。
	sys := claudeSystemText(gjson.GetBytes(reqBody, "system"))
	var firstUser string
	gjson.GetBytes(reqBody, "messages").ForEach(func(_, m gjson.Result) bool {
		if m.Get("role").String() == "user" {
			firstUser = extractUserText(m.Get("content"))
			return false
		}
		return true
	})
	if sys != "" || firstUser != "" {
		return hashStr(sys + "\x00" + firstUser)
	}
	return ""
}

// claudeSystemText 取 Claude system 字段的纯文本（字符串原样；block 数组拼接其 text）。
func claudeSystemText(sys gjson.Result) string {
	if sys.Type == gjson.String {
		return sys.String()
	}
	var b strings.Builder
	sys.ForEach(func(_, blk gjson.Result) bool {
		b.WriteString(blk.Get("text").String())
		return true
	})
	return b.String()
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

// sessionHashGemini 从 Gemini 原生请求体推导稳定 session id。
// 优先顶层 user；否则用 systemInstruction + 首条 user content 文本摘要。
func sessionHashGemini(reqBody []byte) string {
	if uid := strings.TrimSpace(gjson.GetBytes(reqBody, "user").String()); uid != "" {
		return hashStr("uid\x00" + uid)
	}
	var sys, firstUser string
	sys = geminiPartsText(gjson.GetBytes(reqBody, "systemInstruction.parts"))
	gjson.GetBytes(reqBody, "contents").ForEach(func(_, c gjson.Result) bool {
		role := c.Get("role").String()
		if (role == "user" || role == "") && firstUser == "" {
			firstUser = geminiPartsText(c.Get("parts"))
		}
		return firstUser == ""
	})
	if sys != "" || firstUser != "" {
		return hashStr(sys + "\x00" + firstUser)
	}
	return ""
}

func geminiPartsText(parts gjson.Result) string {
	var b strings.Builder
	parts.ForEach(func(_, part gjson.Result) bool {
		b.WriteString(part.Get("text").String())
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
