package ocr

import (
	"regexp"
	"strings"
)

// همهٔ الگوها RE2-safe هستند (بدون backreference/lookahead).
var (
	reThinkBlock  = regexp.MustCompile(`(?is)<think>.*?</think>`)
	reThinkPrefix = regexp.MustCompile(`(?i)^(?:thinking|reasoning)(?:\s*(?:process|content))?\s*[:：]?\s*`)
	reFinalAnswer = regexp.MustCompile(`(?i)\n*(?:final answer|answer)\s*[:：]\s*`)
	reBracketLeak = []*regexp.Regexp{
		regexp.MustCompile(`(?is)\[STRICT RULE:.*?\]`),
		regexp.MustCompile(`(?is)\[TASK:.*?\]`),
		regexp.MustCompile(`(?is)\[PRIMARY LANGUAGE:.*?\]`),
		regexp.MustCompile(`(?is)\[DIRECTION:.*?\]`),
	}
	// فیکس نسبت به JS: لنگر به ابتدای خط + محدود به یک خط (نسخهٔ JS خطوط بعدی را می‌بلعید)
	reLineLeak = regexp.MustCompile(`(?im)^\s*\[?(task|strict rule|no_think|primary language|direction)[^\]\n]*\]?`)
	// فیکس نسبت به JS: اسلش فقط در ابتدا/بعد از فاصله (نسخهٔ JS تگ بستهٔ </name> را خراب می‌کرد)
	reSlashTag   = regexp.MustCompile(`(?i)(^|\s)/(jason|json|text|no_think|task|strict rule)\b`)
	reFakeTags   = regexp.MustCompile(`(?i)</?(jason|json|ocr|text|content|result|output|data|response)[^>]*>`)
	reFenceStart = regexp.MustCompile("(?i)^```[a-zA-Z]*\\s*")
	reFenceEnd   = regexp.MustCompile("(?i)\\s*```$")
	reFenceAny   = regexp.MustCompile("```[a-zA-Z]*")
	rePrefixes   = []*regexp.Regexp{
		// فیکس: فاصلهٔ اختیاری قبل از ":" تا «from the image:» هم پاک شود
		regexp.MustCompile(`(?i)^(here is the|the) (extracted )?text (from the image\s*)?(is|are)?\s*:\s*`),
		regexp.MustCompile(`(?i)^(this is the )?extracted text:\s*`),
		regexp.MustCompile(`(?i)^output:\s*`),
		regexp.MustCompile(`(?i)^text:\s*`),
		regexp.MustCompile(`(?i)^in this image, the text says:\s*`),
	}
)

var fakeTagNames = []string{"jason", "json", "ocr", "text", "content", "result", "output", "data", "response"}

var reTagBlock = func() map[string]*regexp.Regexp {
	m := make(map[string]*regexp.Regexp, len(fakeTagNames))
	for _, n := range fakeTagNames {
		m[n] = regexp.MustCompile(`(?is)<` + n + `[^>]*>(.*?)</` + n + `>`)
	}
	return m
}()

// CleanOutput پورت Goِ cleanOcrOutput در api.js — با سه اصلاح باگ مستندشده در بالا.
func CleanOutput(raw string) string {
	if raw == "" {
		return ""
	}
	t := strings.TrimSpace(raw)
	t = reThinkBlock.ReplaceAllString(t, "")
	t = reThinkPrefix.ReplaceAllString(t, "")
	t = reFinalAnswer.ReplaceAllString(t, "\n")
	for _, re := range reBracketLeak {
		t = re.ReplaceAllString(t, "")
	}
	t = reLineLeak.ReplaceAllString(t, "")
	t = reSlashTag.ReplaceAllString(t, "$1")
	// RE2 backreference ندارد → به‌ازای هر نام تگ، حلقه تا رفع کامل
	for _, n := range fakeTagNames {
		re := reTagBlock[n]
		for re.MatchString(t) {
			t = re.ReplaceAllString(t, "$1")
		}
	}
	t = reFakeTags.ReplaceAllString(t, "")
	t = reFenceStart.ReplaceAllString(t, "")
	t = reFenceEnd.ReplaceAllString(t, "")
	t = reFenceAny.ReplaceAllString(t, "")
	for _, re := range rePrefixes {
		t = re.ReplaceAllString(t, "")
	}
	if len(t) > 1 && strings.HasPrefix(t, "\"") && strings.HasSuffix(t, "\"") {
		t = t[1 : len(t)-1]
	}
	return strings.TrimSpace(t)
}

// IsRepetitiveGarbage پورت rune-awareِ isRepetitiveGarbage در utils.js
func IsRepetitiveGarbage(text string) bool {
	if text == "" {
		return false
	}
	runes := []rune(text)
	if len(runes) < 30 {
		return false
	}
	seen := make(map[rune]struct{}, len(runes))
	for _, r := range runes {
		seen[r] = struct{}{}
	}
	if float64(len(seen))/float64(len(runes)) < 0.1 {
		return true
	}
	words := strings.Fields(text)
	if len(words) > 5 {
		first, second := words[0], words[1]
		count := 0
		for _, w := range words {
			if w == first || w == second {
				count++
			}
		}
		if float64(count)/float64(len(words)) > 0.7 {
			return true
		}
	}
	return false
}