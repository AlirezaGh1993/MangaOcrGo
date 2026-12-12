package tools

import "testing"

func TestParseTranslation(t *testing.T) {
	cases := []struct {
		in   string
		want []TranslationItem
	}{
		{"[001] سلام\n[002] خداحافظ", []TranslationItem{{1, "سلام"}, {2, "خداحافظ"}}},
		{"[001] line one\nstill line one\n[002] two", []TranslationItem{{1, "line one\nstill line one"}, {2, "two"}}},
		{"[003] dup\n[003] final wins", []TranslationItem{{3, "dup"}, {3, "final wins"}}},
		{"preamble ignored\n[010] ده", []TranslationItem{{10, "ده"}}},
		{"[001]   spaced   \n\n[002]\t\ttabbed", []TranslationItem{{1, "spaced"}, {2, "tabbed"}}},
		{"no tags at all", []TranslationItem{}},
		{"", []TranslationItem{}},
	}
	for _, c := range cases {
		got := ParseTranslation(c.in)
		if len(got) != len(c.want) {
			t.Errorf("ParseTranslation(%q) len=%d want %d", c.in, len(got), len(c.want))
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("ParseTranslation(%q)[%d] = %+v want %+v", c.in, i, got[i], c.want[i])
			}
		}
	}
}