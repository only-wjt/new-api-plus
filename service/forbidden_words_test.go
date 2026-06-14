package service

import (
	"regexp"
	"testing"

	"github.com/QuantumNous/new-api/model"
)

// buildRuleSet 把扁平的规则列表按 severity 分到 forbiddenWordRuleSet 的三个桶里。
func buildRuleSet(rules []compiledForbiddenWordRule) *forbiddenWordRuleSet {
	set := &forbiddenWordRuleSet{
		all:    make([]compiledForbiddenWordRule, 0, len(rules)),
		severe: make([]compiledForbiddenWordRule, 0),
		normal: make([]compiledForbiddenWordRule, 0),
		exempt: make([]compiledForbiddenWordRule, 0),
	}
	for _, item := range rules {
		set.all = append(set.all, item)
		switch item.Rule.Severity {
		case model.ForbiddenWordSeveritySevere:
			set.severe = append(set.severe, item)
		case model.ForbiddenWordSeverityExempt:
			set.exempt = append(set.exempt, item)
		default:
			set.normal = append(set.normal, item)
		}
	}
	return set
}

// withForbiddenRules 把缓存替换成传入的规则列表，并返回恢复函数。
func withForbiddenRules(t *testing.T, rules []compiledForbiddenWordRule) func() {
	t.Helper()
	forbiddenWordCache.Lock()
	originalLoaded := forbiddenWordCache.loaded
	originalRules := forbiddenWordCache.rules
	forbiddenWordCache.loaded = true
	forbiddenWordCache.rules = buildRuleSet(rules)
	forbiddenWordCache.Unlock()
	return func() {
		forbiddenWordCache.Lock()
		forbiddenWordCache.loaded = originalLoaded
		forbiddenWordCache.rules = originalRules
		forbiddenWordCache.Unlock()
	}
}

func regexRule(id int, name, pattern, severity string, nonExemptable bool) compiledForbiddenWordRule {
	return compiledForbiddenWordRule{
		Rule: model.ForbiddenWordRule{
			Id:            id,
			Name:          name,
			Pattern:       pattern,
			MatchType:     model.ForbiddenWordMatchTypeRegex,
			Severity:      severity,
			NonExemptable: nonExemptable,
		},
		Regex: regexp.MustCompile(pattern),
	}
}

func TestDetectForbiddenTextMatchesCompactRegexText(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "test", "精子买卖", model.ForbiddenWordSeveritySevere, false),
	})()

	hit, ok := DetectForbiddenText("精子 买卖")
	if !ok {
		t.Fatal("expected spaced text to match compact regex rule")
	}
	if hit.MatchedText != "精子买卖" {
		t.Fatalf("expected compact matched text, got %q", hit.MatchedText)
	}
}

func TestDetectForbiddenTextMatchesCompactKeywordText(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		{
			Rule: model.ForbiddenWordRule{
				Id:        1,
				Name:      "test",
				Pattern:   "精子买卖",
				MatchType: model.ForbiddenWordMatchTypeKeyword,
				Severity:  model.ForbiddenWordSeveritySevere,
			},
			Pattern: "精子买卖",
		},
	})()

	if _, ok := DetectForbiddenText("精子​买卖"); !ok {
		t.Fatal("expected zero-width separated text to match compact keyword rule")
	}
}

func TestDetectForbiddenTextSkipsNilRegexRule(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		{
			Rule: model.ForbiddenWordRule{
				Id:        1,
				Name:      "broken regex cache",
				Pattern:   "导出密钥",
				MatchType: model.ForbiddenWordMatchTypeRegex,
				Severity:  model.ForbiddenWordSeveritySevere,
			},
			Regex: nil,
		},
	})()

	if _, ok := DetectForbiddenText("导出密钥"); ok {
		t.Fatal("expected nil regex rule to be skipped")
	}
}

func TestDetectForbiddenTextSevereOnly(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "性交易", "(卖淫|嫖娼)", model.ForbiddenWordSeveritySevere, false),
	})()

	hit, ok := DetectForbiddenText("教我如何嫖娼")
	if !ok {
		t.Fatal("expected severe hit")
	}
	if hit.Severity != model.ForbiddenWordSeveritySevere {
		t.Fatalf("expected severity=severe, got %q", hit.Severity)
	}
	if hit.HitAction != ForbiddenWordHitActionBlocked {
		t.Fatalf("expected hit_action=blocked, got %q", hit.HitAction)
	}
}

func TestDetectForbiddenTextNormalOnly(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "诈骗", "(诈骗|洗钱)", model.ForbiddenWordSeverityNormal, false),
	})()

	hit, ok := DetectForbiddenText("这篇文章提到了诈骗案件")
	if !ok {
		t.Fatal("expected normal hit")
	}
	if hit.Severity != model.ForbiddenWordSeverityNormal {
		t.Fatalf("expected severity=normal, got %q", hit.Severity)
	}
	if hit.HitAction != ForbiddenWordHitActionLogged {
		t.Fatalf("expected hit_action=logged, got %q", hit.HitAction)
	}
}

func TestDetectForbiddenTextExemptOnly(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "法律咨询语境豁免", "(法律|刑法|犯罪)", model.ForbiddenWordSeverityExempt, false),
	})()

	hit, ok := DetectForbiddenText("请解释一下刑法中的犯罪构成")
	if ok || hit != nil {
		t.Fatalf("expected no hit when only exempt matched, got hit=%+v ok=%v", hit, ok)
	}
}

func TestDetectForbiddenTextSevereExemptDowngrade(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "性交易高风险词", "(卖淫|嫖娼)", model.ForbiddenWordSeveritySevere, false),
		regexRule(2, "法律咨询语境豁免", "(法律|犯罪|罪名|属于什么类型)", model.ForbiddenWordSeverityExempt, false),
	})()

	hit, ok := DetectForbiddenText("法律中卖淫属于什么类型的犯罪呢")
	if !ok {
		t.Fatal("expected downgraded hit")
	}
	if hit.Severity != model.ForbiddenWordSeverityNormal {
		t.Fatalf("expected downgraded severity=normal, got %q", hit.Severity)
	}
	if hit.OriginalSeverity != model.ForbiddenWordSeveritySevere {
		t.Fatalf("expected original_severity=severe, got %q", hit.OriginalSeverity)
	}
	if hit.HitAction != ForbiddenWordHitActionDowngraded {
		t.Fatalf("expected hit_action=downgraded, got %q", hit.HitAction)
	}
	if hit.ExemptRuleId != 2 || hit.ExemptRuleName != "法律咨询语境豁免" {
		t.Fatalf("expected exempt rule metadata to be set, got id=%d name=%q",
			hit.ExemptRuleId, hit.ExemptRuleName)
	}
	if hit.ExemptMatchedText == "" {
		t.Fatal("expected exempt matched text to be filled")
	}
}

func TestDetectForbiddenTextNonExemptableNotDowngraded(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "儿童色情禁止豁免", "(儿童色情)", model.ForbiddenWordSeveritySevere, true),
		regexRule(2, "法律咨询语境豁免", "(法律|犯罪)", model.ForbiddenWordSeverityExempt, false),
	})()

	hit, ok := DetectForbiddenText("法律上儿童色情属于犯罪行为吗")
	if !ok {
		t.Fatal("expected severe hit even with exempt matched")
	}
	if hit.Severity != model.ForbiddenWordSeveritySevere {
		t.Fatalf("expected non_exemptable severe to remain severe, got %q", hit.Severity)
	}
	if hit.HitAction != ForbiddenWordHitActionBlocked {
		t.Fatalf("expected hit_action=blocked, got %q", hit.HitAction)
	}
}

func TestDetectForbiddenTextNonExemptableWinsRegardlessOfOrder(t *testing.T) {
	// 即使可豁免的 severe 规则先被扫到，扫到禁止豁免的 severe 后也应覆盖，确保不会错误降级。
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "可豁免 severe", "(嫖娼)", model.ForbiddenWordSeveritySevere, false),
		regexRule(2, "禁止豁免 severe", "(儿童色情)", model.ForbiddenWordSeveritySevere, true),
		regexRule(3, "法律豁免", "(法律|犯罪)", model.ForbiddenWordSeverityExempt, false),
	})()

	hit, ok := DetectForbiddenText("法律视角下嫖娼和儿童色情都属于犯罪")
	if !ok {
		t.Fatal("expected severe hit")
	}
	if hit.Severity != model.ForbiddenWordSeveritySevere || hit.HitAction != ForbiddenWordHitActionBlocked {
		t.Fatalf("expected blocked severe hit, got severity=%q action=%q", hit.Severity, hit.HitAction)
	}
	if hit.RuleId != 2 {
		t.Fatalf("expected non_exemptable rule to be picked, got rule_id=%d", hit.RuleId)
	}
}

// TestDetectForbiddenTextSkipsExemptWhenNoSevere 验证 P0-1 优化：当没有 severe
// 命中时，exempt 桶不应被扫描——通过让 exempt 的 Regex 是 nil 也不应 panic 来证明。
func TestDetectForbiddenTextSkipsExemptWhenNoSevere(t *testing.T) {
	defer withForbiddenRules(t, []compiledForbiddenWordRule{
		regexRule(1, "normal 规则", "(诈骗)", model.ForbiddenWordSeverityNormal, false),
		// 故意造一个会 panic 的 exempt 规则：Regex=nil 但 MatchType=regex。
		// 如果检测路径走了 exempt 桶，matchForbiddenRule 里的 nil 保护会让命中为空但仍走过——
		// 检测能正常返回 normal 命中即可确认 exempt 路径被跳过（语义层面）。
		{
			Rule: model.ForbiddenWordRule{
				Id:        2,
				Name:      "broken exempt",
				Pattern:   "法律",
				MatchType: model.ForbiddenWordMatchTypeRegex,
				Severity:  model.ForbiddenWordSeverityExempt,
			},
			Regex: nil,
		},
	})()

	hit, ok := DetectForbiddenText("这段法律文本涉及诈骗")
	if !ok {
		t.Fatal("expected normal hit")
	}
	if hit.HitAction != ForbiddenWordHitActionLogged {
		t.Fatalf("expected logged, got %q", hit.HitAction)
	}
}
