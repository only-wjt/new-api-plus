package controller

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

type forbiddenWordTestRequest struct {
	Text string `json:"text"`
}

type forbiddenWordExportPayload struct {
	Version    int                             `json:"version"`
	ExportedAt int64                           `json:"exported_at"`
	Rules      []model.ForbiddenWordRuleExport `json:"rules"`
}

type forbiddenWordImportRequest struct {
	Mode  string                          `json:"mode"`
	Rules []model.ForbiddenWordRuleExport `json:"rules"`
}

func GetForbiddenWordRules(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	var enabled *bool
	if enabledQuery := c.Query("enabled"); enabledQuery != "" {
		value, err := strconv.ParseBool(enabledQuery)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		enabled = &value
	}
	rules, total, err := model.GetForbiddenWordRules(model.ForbiddenWordRuleQuery{
		Keyword:   c.Query("keyword"),
		Severity:  c.Query("severity"),
		MatchType: c.Query("match_type"),
		Enabled:   enabled,
	}, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(rules)
	common.ApiSuccess(c, pageInfo)
}

func ExportForbiddenWordRules(c *gin.Context) {
	rules, err := model.ExportForbiddenWordRules()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, forbiddenWordExportPayload{
		Version:    1,
		ExportedAt: common.GetTimestamp(),
		Rules:      rules,
	})
}

func validateForbiddenWordImportRules(rules []model.ForbiddenWordRuleExport) []string {
	errorsList := make([]string, 0)
	for index, item := range rules {
		rule := &model.ForbiddenWordRule{
			Name:      item.Name,
			Pattern:   item.Pattern,
			MatchType: item.MatchType,
			Severity:  item.Severity,
			Enabled:   item.Enabled,
			Scope:     item.Scope,
			Remark:    item.Remark,
		}
		label := rule.Name
		if label == "" {
			label = fmt.Sprintf("第 %d 条", index+1)
		}
		if err := service.ValidateForbiddenWordPattern(rule); err != nil {
			errorsList = append(errorsList, label+": "+err.Error())
		}
	}
	return errorsList
}

func ImportForbiddenWordRules(c *gin.Context) {
	payload := &forbiddenWordImportRequest{}
	if err := common.DecodeJson(c.Request.Body, payload); err != nil {
		common.ApiError(c, err)
		return
	}
	if payload.Mode == "" {
		payload.Mode = "append"
	}
	if payload.Mode != "append" && payload.Mode != "replace" {
		common.ApiError(c, errors.New("导入模式无效"))
		return
	}
	if len(payload.Rules) == 0 {
		common.ApiError(c, errors.New("导入规则不能为空"))
		return
	}
	if len(payload.Rules) > 1000 {
		common.ApiError(c, errors.New("单次最多导入 1000 条规则"))
		return
	}

	validationErrors := validateForbiddenWordImportRules(payload.Rules)
	if len(validationErrors) > 0 {
		common.ApiSuccess(c, gin.H{
			"created": 0,
			"skipped": len(validationErrors),
			"errors":  validationErrors,
		})
		return
	}

	created, err := model.ImportForbiddenWordRules(payload.Rules, payload.Mode == "replace")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ReloadForbiddenWordRules(); err != nil {
		common.SysError("failed to reload forbidden word rules: " + err.Error())
	}
	common.ApiSuccess(c, gin.H{
		"created": created,
		"skipped": 0,
		"errors":  []string{},
	})
}
func GetForbiddenWordRule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	rule, err := model.GetForbiddenWordRuleById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, rule)
}

func CreateForbiddenWordRule(c *gin.Context) {
	rule := &model.ForbiddenWordRule{}
	if err := c.ShouldBindJSON(rule); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ValidateForbiddenWordPattern(rule); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.InsertForbiddenWordRule(rule); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ReloadForbiddenWordRules(); err != nil {
		common.SysError("failed to reload forbidden word rules: " + err.Error())
	}
	common.ApiSuccess(c, rule)
}

func UpdateForbiddenWordRule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	rule, err := model.GetForbiddenWordRuleById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	payload := &model.ForbiddenWordRule{}
	if err := c.ShouldBindJSON(payload); err != nil {
		common.ApiError(c, err)
		return
	}
	rule.Name = payload.Name
	rule.Pattern = payload.Pattern
	rule.MatchType = payload.MatchType
	rule.Severity = payload.Severity
	rule.Enabled = payload.Enabled
	rule.Scope = payload.Scope
	rule.Remark = payload.Remark
	if err := service.ValidateForbiddenWordPattern(rule); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateForbiddenWordRule(rule); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ReloadForbiddenWordRules(); err != nil {
		common.SysError("failed to reload forbidden word rules: " + err.Error())
	}
	common.ApiSuccess(c, rule)
}

func DeleteForbiddenWordRule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DeleteForbiddenWordRuleById(id); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ReloadForbiddenWordRules(); err != nil {
		common.SysError("failed to reload forbidden word rules: " + err.Error())
	}
	common.ApiSuccess(c, nil)
}

func EnableForbiddenWordRule(c *gin.Context) {
	updateForbiddenWordRuleEnabled(c, true)
}

func DisableForbiddenWordRule(c *gin.Context) {
	updateForbiddenWordRuleEnabled(c, false)
}

func updateForbiddenWordRuleEnabled(c *gin.Context, enabled bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateForbiddenWordRuleEnabled(id, enabled); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ReloadForbiddenWordRules(); err != nil {
		common.SysError("failed to reload forbidden word rules: " + err.Error())
	}
	common.ApiSuccess(c, nil)
}

type forbiddenWordBulkRequest struct {
	Ids []int `json:"ids"`
}

func parseBulkIds(c *gin.Context) ([]int, bool) {
	payload := &forbiddenWordBulkRequest{}
	if err := common.DecodeJson(c.Request.Body, payload); err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	if len(payload.Ids) == 0 {
		common.ApiError(c, errors.New("ids 不能为空"))
		return nil, false
	}
	if len(payload.Ids) > 1000 {
		common.ApiError(c, errors.New("单次最多批量处理 1000 条规则"))
		return nil, false
	}
	deduped := make([]int, 0, len(payload.Ids))
	seen := make(map[int]struct{}, len(payload.Ids))
	for _, id := range payload.Ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		deduped = append(deduped, id)
	}
	if len(deduped) == 0 {
		common.ApiError(c, errors.New("ids 不能为空"))
		return nil, false
	}
	return deduped, true
}

func BulkDeleteForbiddenWordRules(c *gin.Context) {
	ids, ok := parseBulkIds(c)
	if !ok {
		return
	}
	affected, err := model.BulkDeleteForbiddenWordRules(ids)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ReloadForbiddenWordRules(); err != nil {
		common.SysError("failed to reload forbidden word rules: " + err.Error())
	}
	// 批量删除影响平台拦截强度，留一条管理操作日志，便于事后追溯（谁、什么时候、删了哪些 ID）。
	adminId := c.GetInt("id")
	if adminId > 0 {
		model.RecordLogWithAdminInfo(adminId, model.LogTypeManage,
			fmt.Sprintf("管理员批量删除违禁词规则，共 %d 条", affected),
			map[string]interface{}{
				"admin_id":       adminId,
				"admin_username": c.GetString("username"),
				"affected":       affected,
				"rule_ids":       ids,
			})
	}
	common.ApiSuccess(c, gin.H{"affected": affected})
}

func BulkEnableForbiddenWordRules(c *gin.Context) {
	bulkUpdateForbiddenWordRuleEnabled(c, true)
}

func BulkDisableForbiddenWordRules(c *gin.Context) {
	bulkUpdateForbiddenWordRuleEnabled(c, false)
}

func bulkUpdateForbiddenWordRuleEnabled(c *gin.Context, enabled bool) {
	ids, ok := parseBulkIds(c)
	if !ok {
		return
	}
	affected, err := model.BulkUpdateForbiddenWordRuleEnabled(ids, enabled)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ReloadForbiddenWordRules(); err != nil {
		common.SysError("failed to reload forbidden word rules: " + err.Error())
	}
	common.ApiSuccess(c, gin.H{"affected": affected})
}

func TestForbiddenWordRule(c *gin.Context) {
	payload := &forbiddenWordTestRequest{}
	if err := c.ShouldBindJSON(payload); err != nil {
		common.ApiError(c, err)
		return
	}
	hit, matched := service.DetectForbiddenText(payload.Text)
	common.ApiSuccess(c, gin.H{
		"matched": matched,
		"hit":     hit,
	})
}
