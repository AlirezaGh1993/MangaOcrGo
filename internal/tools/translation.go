package tools

import (
	"regexp"
	"strconv"
	"strings"
)

// TranslationItem یک بلوک [001] از متن ترجمهٔ واردشده.
type TranslationItem struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

var translationTag = regexp.MustCompile(`\[(\d+)\]`)

// ParseTranslation جایگزین regex lookaheadدارِ parseAndApplyTranslation.
// اسکن موقعیت تگ‌ها و برش بین آن‌ها — سازگار با RE2 و مقاوم به فرمت خراب.
// مانند JS، در ID تکراری آخرین مقدار اعمال می‌شود (ترتیب حفظ می‌شود).
func ParseTranslation(raw string) []TranslationItem {
	locs := translationTag.FindAllStringSubmatchIndex(raw, -1)
	items := make([]TranslationItem, 0, len(locs))
	for i, loc := range locs {
		id, err := strconv.Atoi(raw[loc[2]:loc[3]])
		if err != nil {
			continue
		}
		start := loc[1]
		end := len(raw)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		items = append(items, TranslationItem{ID: id, Text: strings.TrimSpace(raw[start:end])})
	}
	return items
}