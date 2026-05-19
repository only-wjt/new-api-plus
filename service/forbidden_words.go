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

type ForbiddenWordHit struct {
	RuleId      int    `json:"rule_id"`
	RuleName    string `json:"rule_name"`
	MatchType   string `json:"match_type"`
	Severity    string `json:"severity"`
	MatchedText string `json:"matched_text"`
}

type compiledForbiddenWordRule struct {
	Rule    model.ForbiddenWordRule
	Pattern string
	Regex   *regexp.Regexp
}

var forbiddenWordCache = struct {
	sync.RWMutex
	loaded bool
	rules  []compiledForbiddenWordRule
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
	compiled := make([]compiledForbiddenWordRule, 0, len(rules))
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
		compiled = append(compiled, item)
	}
	forbiddenWordCache.Lock()
	forbiddenWordCache.rules = compiled
	forbiddenWordCache.loaded = true
	forbiddenWordCache.Unlock()
	return nil
}

func getForbiddenWordRules() []compiledForbiddenWordRule {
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
	return rules
}

func HasEnabledForbiddenWordRules() (enabled bool) {
	defer func() {
		if r := recover(); r != nil {
			common.SysLog(fmt.Sprintf("failed to check forbidden word rules: panic: %v", r))
			enabled = false
		}
	}()
	rules := getForbiddenWordRules()
	return len(rules) > 0
}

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
	rules := getForbiddenWordRules()
	if len(rules) == 0 {
		return nil, false
	}
	compactText := removeForbiddenWordWhitespace(text)
	lowerCompactText := strings.ToLower(compactText)
	var normalHit *ForbiddenWordHit
	for _, item := range rules {
		matched := ""
		if item.Rule.MatchType == model.ForbiddenWordMatchTypeRegex {
			if item.Regex == nil {
				continue
			}
			matched = item.Regex.FindString(text)
			if matched == "" && compactText != text {
				matched = item.Regex.FindString(compactText)
			}
		} else if strings.Contains(lowerCompactText, item.Pattern) {
			matched = item.Rule.Pattern
		}
		if matched == "" {
			continue
		}
		hit := &ForbiddenWordHit{
			RuleId:      item.Rule.Id,
			RuleName:    item.Rule.Name,
			MatchType:   item.Rule.MatchType,
			Severity:    item.Rule.Severity,
			MatchedText: truncateForbiddenMatchedText(matched),
		}
		if hit.Severity == model.ForbiddenWordSeveritySevere {
			return hit, true
		}
		if normalHit == nil {
			normalHit = hit
		}
	}
	if normalHit != nil {
		return normalHit, true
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
