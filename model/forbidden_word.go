package model

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	ForbiddenWordMatchTypeKeyword = "keyword"
	ForbiddenWordMatchTypeRegex   = "regex"

	ForbiddenWordSeverityNormal = "normal"
	ForbiddenWordSeveritySevere = "severe"
	ForbiddenWordSeverityExempt = "exempt"

	ForbiddenWordScopeRequestContent = "request_content"
)

type ForbiddenWordRule struct {
	Id            int    `json:"id"`
	Name          string `json:"name" gorm:"type:varchar(128);index;not null"`
	Pattern       string `json:"pattern" gorm:"type:text;not null"`
	MatchType     string `json:"match_type" gorm:"type:varchar(16);index;not null"`
	Severity      string `json:"severity" gorm:"type:varchar(16);index;not null"`
	Enabled       bool   `json:"enabled" gorm:"index"`
	Scope         string `json:"scope" gorm:"type:varchar(64);index;default:'request_content'"`
	Remark        string `json:"remark" gorm:"type:text"`
	NonExemptable bool   `json:"non_exemptable" gorm:"default:false"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint;index"`
	UpdatedAt     int64  `json:"updated_at" gorm:"bigint"`
}

type ForbiddenWordRuleQuery struct {
	Keyword   string
	Severity  string
	MatchType string
	Enabled   *bool
}

type ForbiddenWordRuleExport struct {
	Name          string `json:"name"`
	Pattern       string `json:"pattern"`
	MatchType     string `json:"match_type"`
	Severity      string `json:"severity"`
	Enabled       bool   `json:"enabled"`
	Scope         string `json:"scope"`
	Remark        string `json:"remark"`
	NonExemptable bool   `json:"non_exemptable"`
}

func normalizeForbiddenWordRule(rule *ForbiddenWordRule) {
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Pattern = strings.TrimSpace(rule.Pattern)
	rule.MatchType = strings.TrimSpace(rule.MatchType)
	rule.Severity = strings.TrimSpace(rule.Severity)
	rule.Scope = strings.TrimSpace(rule.Scope)
	if rule.MatchType == "" {
		rule.MatchType = ForbiddenWordMatchTypeKeyword
	}
	if rule.Severity == "" {
		rule.Severity = ForbiddenWordSeverityNormal
	}
	if rule.Scope == "" {
		rule.Scope = ForbiddenWordScopeRequestContent
	}
}

func ValidateForbiddenWordRule(rule *ForbiddenWordRule) error {
	normalizeForbiddenWordRule(rule)
	if rule.Name == "" {
		return errors.New("规则名称不能为空")
	}
	if rule.Pattern == "" {
		return errors.New("匹配内容不能为空")
	}
	if len([]rune(rule.Pattern)) > 1000 {
		return errors.New("匹配内容不能超过 1000 个字符")
	}
	if rule.MatchType != ForbiddenWordMatchTypeKeyword && rule.MatchType != ForbiddenWordMatchTypeRegex {
		return errors.New("匹配类型无效")
	}
	if rule.Severity != ForbiddenWordSeverityNormal &&
		rule.Severity != ForbiddenWordSeveritySevere &&
		rule.Severity != ForbiddenWordSeverityExempt {
		return errors.New("严重级别无效")
	}
	if rule.NonExemptable && rule.Severity != ForbiddenWordSeveritySevere {
		return errors.New("non_exemptable 仅对 severe 规则生效，请先将严重级别改为 severe，或取消禁止豁免")
	}
	return nil
}

func GetForbiddenWordRules(query ForbiddenWordRuleQuery, startIdx int, num int) (rules []*ForbiddenWordRule, total int64, err error) {
	tx := DB.Model(&ForbiddenWordRule{})
	if query.Keyword != "" {
		keyword := "%" + query.Keyword + "%"
		tx = tx.Where("name LIKE ? OR pattern LIKE ?", keyword, keyword)
	}
	if query.Severity != "" {
		tx = tx.Where("severity = ?", query.Severity)
	}
	if query.MatchType != "" {
		tx = tx.Where("match_type = ?", query.MatchType)
	}
	if query.Enabled != nil {
		tx = tx.Where("enabled = ?", *query.Enabled)
	}
	if err = tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err = tx.Order("id desc").Limit(num).Offset(startIdx).Find(&rules).Error
	return rules, total, err
}

func GetEnabledForbiddenWordRules() (rules []*ForbiddenWordRule, err error) {
	err = DB.Where("enabled = ?", true).Order("id asc").Find(&rules).Error
	return rules, err
}

func GetForbiddenWordRuleById(id int) (*ForbiddenWordRule, error) {
	if id == 0 {
		return nil, errors.New("id 为空")
	}
	rule := &ForbiddenWordRule{}
	err := DB.First(rule, "id = ?", id).Error
	return rule, err
}

func InsertForbiddenWordRule(rule *ForbiddenWordRule) error {
	if err := ValidateForbiddenWordRule(rule); err != nil {
		return err
	}
	now := common.GetTimestamp()
	rule.CreatedAt = now
	rule.UpdatedAt = now
	return DB.Create(rule).Error
}

func UpdateForbiddenWordRule(rule *ForbiddenWordRule) error {
	if err := ValidateForbiddenWordRule(rule); err != nil {
		return err
	}
	rule.UpdatedAt = common.GetTimestamp()
	return DB.Model(rule).Select("name", "pattern", "match_type", "severity", "enabled", "scope", "remark", "non_exemptable", "updated_at").Updates(rule).Error
}

func UpdateForbiddenWordRuleEnabled(id int, enabled bool) error {
	return DB.Model(&ForbiddenWordRule{}).Where("id = ?", id).Updates(map[string]interface{}{
		"enabled":    enabled,
		"updated_at": common.GetTimestamp(),
	}).Error
}

func DeleteForbiddenWordRuleById(id int) error {
	if id == 0 {
		return errors.New("id 为空")
	}
	return DB.Delete(&ForbiddenWordRule{}, id).Error
}

// BulkDeleteForbiddenWordRules 按 ID 列表批量删除规则，返回真正删除的条数。
func BulkDeleteForbiddenWordRules(ids []int) (int64, error) {
	if len(ids) == 0 {
		return 0, errors.New("id 列表为空")
	}
	result := DB.Where("id IN ?", ids).Delete(&ForbiddenWordRule{})
	return result.RowsAffected, result.Error
}

// BulkUpdateForbiddenWordRuleEnabled 按 ID 列表批量启用/禁用规则，返回匹配到的条数。
//
// 注意：这里特意先 Count 匹配数再 Update，而不是直接用 Updates 返回的 RowsAffected。
// 原因是 MySQL 驱动默认 CLIENT_FOUND_ROWS=false，值没变的行不计入 RowsAffected；
// PostgreSQL / SQLite 则计入匹配数。直接返回 RowsAffected 会让"批量启用 10 条全已
// 启用的规则"在 MySQL 上提示"已启用 0 条"——容易被误判成 bug。统一返回匹配数最直观。
func BulkUpdateForbiddenWordRuleEnabled(ids []int, enabled bool) (int64, error) {
	if len(ids) == 0 {
		return 0, errors.New("id 列表为空")
	}
	var matched int64
	if err := DB.Model(&ForbiddenWordRule{}).Where("id IN ?", ids).Count(&matched).Error; err != nil {
		return 0, err
	}
	if matched == 0 {
		return 0, nil
	}
	if err := DB.Model(&ForbiddenWordRule{}).Where("id IN ?", ids).Updates(map[string]interface{}{
		"enabled":    enabled,
		"updated_at": common.GetTimestamp(),
	}).Error; err != nil {
		return 0, err
	}
	return matched, nil
}

func ExportForbiddenWordRules() ([]ForbiddenWordRuleExport, error) {
	rules := make([]*ForbiddenWordRule, 0)
	if err := DB.Order("id asc").Find(&rules).Error; err != nil {
		return nil, err
	}
	exports := make([]ForbiddenWordRuleExport, 0, len(rules))
	for _, rule := range rules {
		exports = append(exports, ForbiddenWordRuleExport{
			Name:          rule.Name,
			Pattern:       rule.Pattern,
			MatchType:     rule.MatchType,
			Severity:      rule.Severity,
			Enabled:       rule.Enabled,
			Scope:         rule.Scope,
			Remark:        rule.Remark,
			NonExemptable: rule.NonExemptable,
		})
	}
	return exports, nil
}

func ImportForbiddenWordRules(rules []ForbiddenWordRuleExport, replace bool) (created int, err error) {
	err = DB.Transaction(func(tx *gorm.DB) error {
		if replace {
			if err := tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&ForbiddenWordRule{}).Error; err != nil {
				return err
			}
		}
		for _, item := range rules {
			rule := &ForbiddenWordRule{
				Name:          item.Name,
				Pattern:       item.Pattern,
				MatchType:     item.MatchType,
				Severity:      item.Severity,
				Enabled:       item.Enabled,
				Scope:         item.Scope,
				Remark:        item.Remark,
				NonExemptable: item.NonExemptable,
			}
			if err := ValidateForbiddenWordRule(rule); err != nil {
				return err
			}
			now := common.GetTimestamp()
			rule.CreatedAt = now
			rule.UpdatedAt = now
			if err := tx.Create(rule).Error; err != nil {
				return err
			}
			created++
		}
		return nil
	})
	return created, err
}
