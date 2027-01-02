package content

import (
	"slices"
	"testing"
)

func TestParseLanguages(t *testing.T) {
	tests := []struct {
		list string
		want []string
	}{
		{"tr", []string{"tr"}},
		{" tr, EN ,de", []string{"tr", "en", "de"}},
		{"", nil},
		{"tr,", nil},
		{"tr,tr", nil},
		{"turkish", nil},
		{"aa,ab,ac,ad,ae,af,ag,ah,ai,aj", []string{"aa", "ab", "ac", "ad", "ae", "af", "ag", "ah", "ai", "aj"}},
		{"aa,ab,ac,ad,ae,af,ag,ah,ai,aj,ak", nil},
	}
	for _, tt := range tests {
		got, err := ParseLanguages(tt.list)
		if !slices.Equal(got, tt.want) || (err == nil) != (tt.want != nil) {
			t.Errorf("%q: got %q, error %v", tt.list, got, err)
		}
	}
}

func TestTheMainLanguageComesFirst(t *testing.T) {
	offered := Languages{"tr", "en", "de"}
	for mainLanguage, want := range map[string][]string{
		"tr": {"tr", "en", "de"}, "de": {"de", "tr", "en"}, "ar": {"ar", "tr", "en", "de"},
	} {
		if got := offered.With(mainLanguage); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", mainLanguage, got, want)
		}
	}
	if got := LanguagesBeforeChoice("de"); !slices.Equal(got, []string{"de", "tr", "en"}) {
		t.Errorf("before the choice: got %q", got)
	}
}
