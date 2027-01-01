package mock

import (
	"context"
	"reflect"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/examples"
	"smart-campaign-composer/internal/seed"
	"smart-campaign-composer/internal/segment"
)

type seededVocabulary struct{}

func (seededVocabulary) Vocabulary(context.Context) (segment.Vocabulary, error) {
	return seed.Vocabulary(), nil
}

// The examples are the first thing that people try, mostly without an API key.
func TestTheMockUnderstandsEveryExample(t *testing.T) {
	type answer struct {
		conditions []segment.Condition
		groups     []segment.Group
		gaps       []string
	}
	want := map[string]answer{
		"Sepetini unutanlar": {conditions: []segment.Condition{
			segment.City{Cities: []string{"İstanbul"}},
			segment.Carts{Count: segment.AtLeast(1), WithinDays: 30},
			segment.Orders{Count: segment.AtMost(0), WithinDays: 30},
		}},
		"Kategori ve iki şehir": {conditions: []segment.Condition{
			segment.City{Cities: []string{"Ankara", "İzmir"}},
			segment.Carts{Count: segment.AtLeast(1), WithinDays: 60, Category: "Ayakkabı"},
		}},
		"“Veya” ile iki grup": {conditions: []segment.Condition{}, groups: []segment.Group{
			{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}},
			{Conditions: []segment.Condition{segment.Carts{Count: segment.AtLeast(1), WithinDays: 30}}},
		}},
		"Herkese duyuru": {conditions: []segment.Condition{}},
		"Karşılanamayan istek": {
			conditions: []segment.Condition{segment.City{Cities: []string{"İzmir"}}},
			gaps:       []string{"kadın"},
		},
	}
	if len(want) != len(examples.Briefs) {
		t.Errorf("%d examples, but %d expected answers", len(examples.Briefs), len(want))
	}
	for _, example := range examples.Briefs {
		t.Run(example.Title, func(t *testing.T) {
			proposal, err := compose.NewSegmentComposer(Model{}, seededVocabulary{}).Compose(t.Context(), example.Text)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := answer{conditions: proposal.Rule.Conditions, groups: proposal.Rule.AnyOf}
			for _, gap := range proposal.Unsupported {
				got.gaps = append(got.gaps, gap.Quote)
			}
			if !reflect.DeepEqual(got, want[example.Title]) {
				t.Errorf("got %+v, want %+v", got, want[example.Title])
			}
		})
	}
}
