package system_setting

import (
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// RegionBlockSetting 地区访问限制配置（基于 Cloudflare 的 CF-IPCountry 头判定）。
type RegionBlockSetting struct {
	Enabled        bool   `json:"enabled"`          // 总开关，默认 false = 零影响
	Countries      string `json:"countries"`        // 拦截的国家码 CSV（大写 ISO，如 "CN"）
	Whitelist      string `json:"whitelist"`        // 放行 IP/CIDR CSV（匹配 CF-Connecting-IP），命中即放行
	Scope          string `json:"scope"`            // "page"=只拦前端页面 / "all"=连 API(/v1,/api) 一起拦
	AllowAdminPass bool   `json:"allow_admin_pass"` // 是否放行管理员，默认 true
}

// 默认配置：关闭，拦 CN，只拦页面，放行管理员。
var regionBlockSetting = RegionBlockSetting{
	Enabled:        false,
	Countries:      "CN",
	Whitelist:      "",
	Scope:          "page",
	AllowAdminPass: true,
}

func init() {
	config.GlobalConfig.Register("region_block_setting", &regionBlockSetting)
}

// GetRegionBlockSetting 获取完整地区限制配置。
func GetRegionBlockSetting() *RegionBlockSetting {
	return &regionBlockSetting
}

// UpdateRegionBlockSetting 更新地区限制配置（从控制器调用）。
func UpdateRegionBlockSetting(newSetting RegionBlockSetting) {
	regionBlockSetting = newSetting
}

// GetBlockedCountrySet 解析拦截国家码为大写集合。
func GetBlockedCountrySet() map[string]struct{} {
	set := make(map[string]struct{})
	for _, c := range strings.Split(regionBlockSetting.Countries, ",") {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c != "" {
			set[c] = struct{}{}
		}
	}
	return set
}

// GetWhitelistEntries 解析白名单为去空的条目列表（IP 或 CIDR）。
func GetWhitelistEntries() []string {
	parts := strings.Split(regionBlockSetting.Whitelist, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// IsAllScope 是否连 API 一起拦。
func (s *RegionBlockSetting) IsAllScope() bool {
	return strings.EqualFold(strings.TrimSpace(s.Scope), "all")
}
