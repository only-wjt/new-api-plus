package service

import (
	"regexp"
	"testing"

	"github.com/QuantumNous/new-api/model"
)

func TestDetectForbiddenTextMatchesCompactRegexText(t *testing.T) {
	forbiddenWordCache.Lock()
	originalLoaded := forbiddenWordCache.loaded
	originalRules := forbiddenWordCache.rules
	forbiddenWordCache.loaded = true
	forbiddenWordCache.rules = []compiledForbiddenWordRule{
		{
			Rule: model.ForbiddenWordRule{
				Id:        1,
				Name:      "test",
				Pattern:   "精子买卖",
				MatchType: model.ForbiddenWordMatchTypeRegex,
				Severity:  model.ForbiddenWordSeveritySevere,
			},
			Regex: regexp.MustCompile("精子买卖"),
		},
	}
	forbiddenWordCache.Unlock()
	defer func() {
		forbiddenWordCache.Lock()
		forbiddenWordCache.loaded = originalLoaded
		forbiddenWordCache.rules = originalRules
		forbiddenWordCache.Unlock()
	}()

	hit, ok := DetectForbiddenText("精子 买卖")
	if !ok {
		t.Fatal("expected spaced text to match compact regex rule")
	}
	if hit.MatchedText != "精子买卖" {
		t.Fatalf("expected compact matched text, got %q", hit.MatchedText)
	}
}

func TestDetectForbiddenTextMatchesCompactKeywordText(t *testing.T) {
	forbiddenWordCache.Lock()
	originalLoaded := forbiddenWordCache.loaded
	originalRules := forbiddenWordCache.rules
	forbiddenWordCache.loaded = true
	forbiddenWordCache.rules = []compiledForbiddenWordRule{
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
	}
	forbiddenWordCache.Unlock()
	defer func() {
		forbiddenWordCache.Lock()
		forbiddenWordCache.loaded = originalLoaded
		forbiddenWordCache.rules = originalRules
		forbiddenWordCache.Unlock()
	}()

	if _, ok := DetectForbiddenText("精子​买卖"); !ok {
		t.Fatal("expected zero-width separated text to match compact keyword rule")
	}
}

func TestDetectForbiddenTextSkipsNilRegexRule(t *testing.T) {
	forbiddenWordCache.Lock()
	originalLoaded := forbiddenWordCache.loaded
	originalRules := forbiddenWordCache.rules
	forbiddenWordCache.loaded = true
	forbiddenWordCache.rules = []compiledForbiddenWordRule{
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
	}
	forbiddenWordCache.Unlock()
	defer func() {
		forbiddenWordCache.Lock()
		forbiddenWordCache.loaded = originalLoaded
		forbiddenWordCache.rules = originalRules
		forbiddenWordCache.Unlock()
	}()

	if _, ok := DetectForbiddenText("导出密钥"); ok {
		t.Fatal("expected nil regex rule to be skipped")
	}
}
