package mock

import (
	"context"
	"reflect"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
)

type fixedVocabulary struct{}

func (fixedVocabulary) Vocabulary(context.Context) (segment.Vocabulary, error) {
	return segment.Vocabulary{
		Cities:     []string{"Ankara", "İstanbul"},
		Categories: []string{"Ayakkabı", "Ev"},
	}, nil
}

func TestMockAnswersPassVerification(t *testing.T) {
	tests := []struct {
		name     string
		brief    string
		language string
		want     []segment.Condition
	}{
		{
			"example brief of the case",
			"Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
			"tr",
			[]segment.Condition{
				segment.City{Cities: []string{"İstanbul"}},
				segment.Carts{Count: segment.AtLeast(1), WithinDays: 30},
				segment.Orders{Count: segment.AtMost(0), WithinDays: 30},
			},
		},
		{
			"category and two cities",
			"son 7 gün içinde sepetine ayakkabı ekleyen ankara ve istanbul müşterileri",
			"tr",
			[]segment.Condition{
				segment.City{Cities: []string{"Ankara", "İstanbul"}},
				segment.Carts{Count: segment.AtLeast(1), WithinDays: 7, Category: "Ayakkabı"},
			},
		},
		{"everyone", "Herkese yeni sezonu duyur", "tr", []segment.Condition{}},
		{
			"english",
			"Remind customers in Ankara who left something in their cart in the last 7 days",
			"en",
			[]segment.Condition{
				segment.City{Cities: []string{"Ankara"}},
				segment.Carts{Count: segment.AtLeast(1), WithinDays: 7},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := compose.NewSegmentComposer(Model{}, fixedVocabulary{}).Compose(t.Context(), tt.brief)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Language != tt.language {
				t.Errorf("got language %q, want %q", got.Language, tt.language)
			}
			if !reflect.DeepEqual(got.Rule.Conditions, tt.want) {
				t.Errorf("got %+v, want %+v", got.Rule.Conditions, tt.want)
			}
		})
	}
}

func TestMockReadsEverySpellingOfOr(t *testing.T) {
	for _, or := range []string{"veya", "ya da", "yada", "ya  da"} {
		brief := "Ankara'da yaşayan " + or + " son 30 günde sepetine ürün ekleyen müşterilere indirim"
		got, err := compose.NewSegmentComposer(Model{}, fixedVocabulary{}).Compose(t.Context(), brief)
		if err != nil || len(got.Rule.AnyOf) != 2 {
			t.Errorf("%q: got %+v, error %v, want two groups", or, got.Rule, err)
		}
	}
}

func TestMockReportsAWishForALanguage(t *testing.T) {
	for brief, want := range map[string]string{
		"Yeni sezonu tüm müşterilere duyur. Mesajlar İngilizce olsun.":     "Mesajlar İngilizce olsun",
		"Announce the new season to everyone. Write the texts in Turkish.": "Write the texts in Turkish",
		"Announce the new season to all customers.":                        "",
		"İngilizce kitap kampanyasını tüm müşterilere duyur.":              "",
	} {
		got, err := compose.NewSegmentComposer(Model{}, fixedVocabulary{}).Compose(t.Context(), brief)
		if err != nil {
			t.Fatal(err)
		}
		var wish string
		for _, gap := range got.Unsupported {
			if gap.Reason != segment.MessageLanguage {
				t.Errorf("%s: unexpected gap %+v", brief, gap)
			}
			wish = gap.Quote
		}
		if wish != want {
			t.Errorf("%s: got wish %q, want %q", brief, wish, want)
		}
	}
}

func TestMockReportsABriefItCannotRead(t *testing.T) {
	const brief = "Paris'teki müşterilerimize selam gönder"

	got, err := compose.NewSegmentComposer(Model{}, fixedVocabulary{}).Compose(t.Context(), brief)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Unsupported) != 1 || got.Unsupported[0].Quote != brief {
		t.Errorf("got unsupported %+v, want the whole brief", got.Unsupported)
	}
}
