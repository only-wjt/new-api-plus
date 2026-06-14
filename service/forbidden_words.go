package service

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// ForbiddenWordHit 表示一次违禁词检测的最终结果。当 Severity == severe 时表示
// 应拦截；当 Severity == normal 时表示仅记录（含 severe → normal 的降级——
// 此时 OriginalSeverity == "severe" 且 HitAction == "downgraded"）。
//
// 注意：exempt 规则仅用于把 severe 降级为 normal，对 normal 命中没有抑制作用——
// 这是一个设计选择，避免被滥用为"放行某个语境的全部记录"。
type ForbiddenWordHit struct {
	RuleId            int    `json:"rule_id"`
	RuleName          string `json:"rule_name"`
	MatchType         string `json:"match_type"`
	Severity          string `json:"severity"`
	MatchedText       string `json:"matched_text"`
	OriginalSeverity  string `json:"original_severity,omitempty"`
	ExemptRuleId      int    `json:"exempt_rule_id,omitempty"`
	ExemptRuleName    string `json:"exempt_rule_name,omitempty"`
	ExemptMatchedText string `json:"exempt_matched_text,omitempty"`
	HitAction         string `json:"hit_action,omitempty"`
}

const (
	ForbiddenWordHitActionBlocked    = "blocked"
	ForbiddenWordHitActionLogged     = "logged"
	ForbiddenWordHitActionDowngraded = "downgraded"
)

type compiledForbiddenWordRule struct {
	Rule    model.ForbiddenWordRule
	Pattern string
	Regex   *regexp.Regexp
}

// forbiddenWordRuleSet 把启用的规则按严重级别预分桶，避免每个请求都扫全表，
// 同时让检测可以做"扫到 non_exemptable severe 即返回"的快路径。
//
// `all` 维持原始顺序，仅给测试 / HasEnabledForbiddenWordRules 这类不关心分类
// 的调用方使用——业务路径请走 severe/normal/exempt 三个桶。
type forbiddenWordRuleSet struct {
	all    []compiledForbiddenWordRule
	severe []compiledForbiddenWordRule
	normal []compiledForbiddenWordRule
	exempt []compiledForbiddenWordRule
}

var forbiddenWordCache = struct {
	sync.RWMutex
	loaded bool
	rules  *forbiddenWordRuleSet
}{}

func ValidateForbiddenWordPattern(rule *model.ForbiddenWordRule) error {
	if err := model.ValidateForbiddenWordRule(rule); err != nil {
		return err
	}
	if rule.MatchType == model.ForbiddenWordMatchTypeRegex {
		_, err := regexp.Compile(rule.Pattern)
		return err
	}
	return nil
}

func ReloadForbiddenWordRules() error {
	rules, err := model.GetEnabledForbiddenWordRules()
	if err != nil {
		return err
	}
	set := &forbiddenWordRuleSet{
		all:    make([]compiledForbiddenWordRule, 0, len(rules)),
		severe: make([]compiledForbiddenWordRule, 0),
		normal: make([]compiledForbiddenWordRule, 0),
		exempt: make([]compiledForbiddenWordRule, 0),
	}
	for _, rule := range rules {
		if err := ValidateForbiddenWordPattern(rule); err != nil {
			continue
		}
		item := compiledForbiddenWordRule{Rule: *rule}
		if rule.MatchType == model.ForbiddenWordMatchTypeRegex {
			item.Regex = regexp.MustCompile(rule.Pattern)
		} else {
			item.Pattern = strings.ToLower(removeForbiddenWordWhitespace(rule.Pattern))
		}
		set.all = append(set.all, item)
		switch rule.Severity {
		case model.ForbiddenWordSeveritySevere:
			set.severe = append(set.severe, item)
		case model.ForbiddenWordSeverityExempt:
			set.exempt = append(set.exempt, item)
		default:
			set.normal = append(set.normal, item)
		}
	}
	forbiddenWordCache.Lock()
	forbiddenWordCache.rules = set
	forbiddenWordCache.loaded = true
	forbiddenWordCache.Unlock()
	return nil
}

func getForbiddenWordRuleSet() *forbiddenWordRuleSet {
	forbiddenWordCache.RLock()
	loaded := forbiddenWordCache.loaded
	rules := forbiddenWordCache.rules
	forbiddenWordCache.RUnlock()
	if !loaded {
		_ = ReloadForbiddenWordRules()
		forbiddenWordCache.RLock()
		rules = forbiddenWordCache.rules
		forbiddenWordCache.RUnlock()
	}
	if rules == nil {
		return &forbiddenWordRuleSet{}
	}
	return rules
}

func HasEnabledForbiddenWordRules() (enabled bool) {
	defer func() {
		if r := recover(); r != nil {
			common.SysLog(fmt.Sprintf("failed to check forbidden word rules: panic: %v", r))
			enabled = false
		}
	}()
	return len(getForbiddenWordRuleSet().all) > 0
}

// matchForbiddenRule 返回规则命中的文本，若未命中返回空字符串。
func matchForbiddenRule(item compiledForbiddenWordRule, text, compactText, lowerCompactText string) string {
	if item.Rule.MatchType == model.ForbiddenWordMatchTypeRegex {
		if item.Regex == nil {
			return ""
		}
		matched := item.Regex.FindString(text)
		if matched == "" && compactText != text {
			matched = item.Regex.FindString(compactText)
		}
		return matched
	}
	if strings.Contains(lowerCompactText, item.Pattern) {
		return item.Rule.Pattern
	}
	return ""
}

func buildForbiddenWordHit(rule model.ForbiddenWordRule, matched string) *ForbiddenWordHit {
	return &ForbiddenWordHit{
		RuleId:      rule.Id,
		RuleName:    rule.Name,
		MatchType:   rule.MatchType,
		Severity:    rule.Severity,
		MatchedText: truncateForbiddenMatchedText(matched),
	}
}

// DetectForbiddenText 按下面的矩阵给出最终结果：
//
//   - 仅 severe 命中（含 non_exemptable）→ 拦截
//   - 仅 normal 命中 → 仅记录
//   - 仅 exempt 命中 → 不命中
//   - severe + exempt → 若 severe 标记 non_exemptable 则仍拦截，否则降级为仅记录
//   - severe + normal + exempt → 同上（exempt 优先；severe→normal 降级，normal 命中被覆盖）
//   - severe + normal（无 exempt）→ 拦截
//   - normal + exempt → 仅记录（exempt 不影响 normal）
//
// 扫描策略：先扫 severe 桶——发现 non_exemptable 命中立即返回（剩余规则不可能再翻盘）；
// 否则再决定是否扫 exempt（降级判定）或 normal（保底）。这样在最差情况下也不会重复扫描，
// 在常见的"短文本/规则少量"场景下能比一次性扫全表节省 1/3 ~ 1/2 的工作量。
func DetectForbiddenText(text string) (hit *ForbiddenWordHit, matched bool) {
	defer func() {
		if r := recover(); r != nil {
			common.SysLog(fmt.Sprintf("failed to detect forbidden text: panic: %v", r))
			hit = nil
			matched = false
		}
	}()
	if text == "" {
		return nil, false
	}
	set := getForbiddenWordRuleSet()
	if len(set.all) == 0 {
		return nil, false
	}
	compactText := removeForbiddenWordWhitespace(text)
	lowerCompactText := strings.ToLower(compactText)

	// Pass 1：扫 severe 桶。记录第一个 severe 命中，遇到 non_exemptable 命中立即返回。
	var severeHit *ForbiddenWordHit
	for _, item := range set.severe {
		matchedText := matchForbiddenRule(item, text, compactText, lowerCompactText)
		if matchedText == "" {
			continue
		}
		built := buildForbiddenWordHit(item.Rule, matchedText)
		if item.Rule.NonExemptable {
			// 禁止豁免的 severe 一定拦截，无需再看 exempt / normal。
			built.HitAction = ForbiddenWordHitActionBlocked
			return built, true
		}
		if severeHit == nil {
			severeHit = built
		}
	}

	// Pass 2：有可豁免的 severe 命中——扫 exempt 桶判定是否降级。
	if severeHit != nil {
		for _, item := range set.exempt {
			matchedText := matchForbiddenRule(item, text, compactText, lowerCompactText)
			if matchedText == "" {
				continue
			}
			downgraded := *severeHit
			downgraded.OriginalSeverity = model.ForbiddenWordSeveritySevere
			downgraded.Severity = model.ForbiddenWordSeverityNormal
			downgraded.HitAction = ForbiddenWordHitActionDowngraded
			downgraded.ExemptRuleId = item.Rule.Id
			downgraded.ExemptRuleName = item.Rule.Name
			downgraded.ExemptMatchedText = truncateForbiddenMatchedText(matchedText)
			return &downgraded, true
		}
		severeHit.HitAction = ForbiddenWordHitActionBlocked
		return severeHit, true
	}

	// Pass 3：无 severe 命中——扫 normal 桶。exempt 桶在这条路径上无意义，不扫。
	for _, item := range set.normal {
		matchedText := matchForbiddenRule(item, text, compactText, lowerCompactText)
		if matchedText == "" {
			continue
		}
		built := buildForbiddenWordHit(item.Rule, matchedText)
		built.HitAction = ForbiddenWordHitActionLogged
		return built, true
	}
	return nil, false
}

func removeForbiddenWordWhitespace(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == 0x200b || r == 0x200c || r == 0x200d || r == 0xfeff {
			return -1
		}
		return r
	}, text)
}

func truncateForbiddenMatchedText(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= 80 {
		return text
	}
	runes := []rune(text)
	return string(runes[:80])
}
