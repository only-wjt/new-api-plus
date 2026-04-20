package service

import (
	"strings"
)

// DetectSoftError 检测响应体中的软错误
// 有些上游会返回 HTTP 200 + JSON error body（假成功）
// 返回 true 表示检测到软错误
func DetectSoftError(statusCode int, responseBody string) bool {
	// 只检查 HTTP 200 的响应
	if statusCode != 200 {
		return false
	}
	if responseBody == "" {
		return false
	}

	// 常见的假成功错误模式
	return containsSoftErrorPattern(responseBody)
}

// DetectSoftErrorInStream 检测流式响应中的软错误
// SSE 流中途返回的错误 data 段
func DetectSoftErrorInStream(sseData string) bool {
	if sseData == "" {
		return false
	}
	return containsSoftErrorPattern(sseData)
}

// containsSoftErrorPattern 检查是否包含软错误关键词
func containsSoftErrorPattern(body string) bool {
	lower := strings.ToLower(body)

	// 各上游常见的假成功错误模式
	softErrorPatterns := []string{
		// OpenAI 风格 — 必须匹配 error 对象，排除 "error":null
		"\"error\":{",
		"\"error\": {",
		"\"error_code\":",
		// Claude 风格
		"\"type\":\"error\"",
		"\"type\": \"error\"",
		// 通用限流/认证错误关键词
		"rate limit exceeded",
		"quota exceeded",
		"insufficient_quota",
		"account_deactivated",
		"invalid_api_key",
		"authentication_error",
		// 上游返回错误但用 200 包裹
		"\"status\":\"error\"",
		"\"status\": \"error\"",
		"internal server error",
	}

	for _, pattern := range softErrorPatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}
