package middleware

import (
	"html"
	"net"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// regionBlockPage 拦截页 HTML 模板（含 {{SITE_NAME}}/{{CLIENT_IP}} 占位），由 main.go 启动时注入。
var regionBlockPage []byte

// SetRegionBlockPage 注入 embed 的拦截页 HTML。
func SetRegionBlockPage(page []byte) { regionBlockPage = page }

// RegionBlockCheck 地区访问限制中间件（基于 Cloudflare CF-IPCountry 头）。
//
// 挂载点：main.go 全局 server.Use，需在 sessions.Sessions 之后（以便读登录态放行管理员）。
// 完全旁路：未启用 / 无 CF 头 / 不命中国家，一律放行，对正常流量零影响。
func RegionBlockCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		setting := system_setting.GetRegionBlockSetting()
		if !setting.Enabled {
			c.Next()
			return
		}

		path := c.Request.URL.Path
		isAPI := strings.HasPrefix(path, "/v1") || strings.HasPrefix(path, "/api")

		// 范围控制：page 模式不拦 API；all 模式连 API 一起拦。
		if isAPI && !setting.IsAllScope() {
			c.Next()
			return
		}

		// 国家判定：CF-IPCountry。无头（没过 CF / 未知 XX）→ fail-open 放行。
		country := strings.ToUpper(strings.TrimSpace(c.GetHeader("CF-IPCountry")))
		if country == "" {
			c.Next()
			return
		}
		if _, hit := system_setting.GetBlockedCountrySet()[country]; !hit {
			c.Next()
			return
		}

		// ---- 命中拦截国家，判断是否放行 ----
		clientIP := regionClientIP(c)

		// 1) 白名单 IP/CIDR 命中 → 放行（国内也能访问）
		if ipInWhitelist(clientIP, system_setting.GetWhitelistEntries()) {
			c.Next()
			return
		}
		// 2) 管理员放行（读 context 或登录 session）
		if setting.AllowAdminPass && regionRequestIsAdmin(c) {
			c.Next()
			return
		}

		// ---- 拦截 ----
		if isAPI {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Access from your region is restricted.",
				"type":    "region_blocked",
			})
			c.Abort()
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusForbidden, "text/html; charset=utf-8", renderRegionBlockPage(clientIP))
		c.Abort()
	}
}

// regionClientIP 取访客真实 IP：优先 Cloudflare 的 CF-Connecting-IP，其次 X-Real-IP，最后 gin ClientIP。
func regionClientIP(c *gin.Context) string {
	if ip := strings.TrimSpace(c.GetHeader("CF-Connecting-IP")); ip != "" {
		return ip
	}
	if ip := strings.TrimSpace(c.GetHeader("X-Real-IP")); ip != "" {
		return ip
	}
	return c.ClientIP()
}

// ipInWhitelist 判断 ip 是否命中白名单（支持单 IP 与 CIDR）。
func ipInWhitelist(ipStr string, entries []string) bool {
	ip := net.ParseIP(ipStr)
	for _, e := range entries {
		if strings.Contains(e, "/") {
			if _, cidr, err := net.ParseCIDR(e); err == nil && ip != nil && cidr.Contains(ip) {
				return true
			}
			continue
		}
		if strings.EqualFold(strings.TrimSpace(e), ipStr) {
			return true
		}
	}
	return false
}

// regionRequestIsAdmin 尽力判断当前请求是否为管理员（context 优先，其次浏览器 session）。
func regionRequestIsAdmin(c *gin.Context) bool {
	if role, ok := c.Get("role"); ok {
		if r, ok := role.(int); ok && r >= common.RoleAdminUser {
			return true
		}
	}
	if id := c.GetInt("id"); id > 0 && model.IsAdmin(id) {
		return true
	}
	session := sessions.Default(c)
	if r, ok := session.Get("role").(int); ok && r >= common.RoleAdminUser {
		return true
	}
	if id, ok := session.Get("id").(int); ok && id > 0 && model.IsAdmin(id) {
		return true
	}
	return false
}

// renderRegionBlockPage 用站点名与真实 IP 渲染拦截页。
func renderRegionBlockPage(clientIP string) []byte {
	if len(regionBlockPage) == 0 {
		return []byte("Access from your region is restricted.")
	}
	name := strings.TrimSpace(common.SystemName)
	if name == "" {
		name = "Service"
	}
	s := string(regionBlockPage)
	s = strings.ReplaceAll(s, "{{SITE_NAME}}", html.EscapeString(name))
	s = strings.ReplaceAll(s, "{{CLIENT_IP}}", html.EscapeString(clientIP))
	return []byte(s)
}
