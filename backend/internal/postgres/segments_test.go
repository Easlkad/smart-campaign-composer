package postgres

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// Ada speaks Turkish, Bora English, Derya German, and nobody knows about Cem.
// Ada:   İstanbul, cart 5 days ago, no order, both consents.
// Bora:  İstanbul, cart and shoe order 5 days ago (2 x 500 TL), sms consent withdrawn.
// Cem:   İstanbul, cart 40 days ago, never asked for consent.
// Derya: Ankara, two book orders 10 and 50 days ago (100 TL each), email consent only.
const segmentFixture = `
	INSERT INTO customers (first_name, last_name, email, phone, city, language, created_at) VALUES
		('Ada',   'A', 'ada@example.com',   '1', 'İstanbul', 'tr', now() - interval '10 days'),
		('Bora',  'B', 'bora@example.com',  '2', 'İstanbul', 'en', now() - interval '100 days'),
		('Cem',   'C', 'cem@example.com',   '3', 'İstanbul', NULL, now() - interval '200 days'),
		('Derya', 'D', 'derya@example.com', '4', 'Ankara',   'de', now() - interval '400 days');

	INSERT INTO channel_consents (customer_id, channel, granted)
	SELECT c.id, v.channel, v.granted
	FROM (VALUES
		('Ada', 'sms', true), ('Ada', 'email', true),
		('Bora', 'sms', false), ('Bora', 'email', true),
		('Derya', 'email', true)
	) AS v (name, channel, granted) JOIN customers c ON c.first_name = v.name;

	INSERT INTO products (name, category, price_kurus) VALUES
		('Bot', 'Ayakkabı', 60000), ('Roman', 'Kitap', 10000);

	INSERT INTO carts (customer_id) SELECT id FROM customers WHERE first_name <> 'Derya';
	INSERT INTO cart_items (cart_id, product_id, quantity, added_at)
	SELECT carts.id, p.id, 1, now() - make_interval(days => CASE c.first_name WHEN 'Cem' THEN 40 ELSE 5 END)
	FROM carts JOIN customers c ON c.id = carts.customer_id JOIN products p ON p.name = 'Bot';

	INSERT INTO orders (customer_id, ordered_at)
	SELECT c.id, now() - make_interval(days => v.age)
	FROM (VALUES ('Bora', 5), ('Derya', 10), ('Derya', 50)) AS v (name, age)
	JOIN customers c ON c.first_name = v.name;
	INSERT INTO order_items (order_id, product_id, quantity, unit_price_kurus)
	SELECT o.id, p.id, CASE c.first_name WHEN 'Bora' THEN 2 ELSE 1 END, CASE c.first_name WHEN 'Bora' THEN 50000 ELSE 10000 END
	FROM orders o JOIN customers c ON c.id = o.customer_id
	JOIN products p ON p.name = CASE c.first_name WHEN 'Bora' THEN 'Bot' ELSE 'Roman' END;`

func TestSegmentFilterSelectsTheRightCustomers(t *testing.T) {
	pool := newSegmentTestPool(t)
	between := func(minimum, maximum int64) segment.Range {
		return segment.Range{Min: &minimum, Max: &maximum}
	}

	tests := []struct {
		name       string
		conditions []segment.Condition
		want       []string
	}{
		{"no conditions", nil, []string{"Ada", "Bora", "Cem", "Derya"}},
		{"one city", []segment.Condition{
			segment.City{Cities: []string{"Ankara"}},
		}, []string{"Derya"}},
		{"several cities", []segment.Condition{
			segment.City{Cities: []string{"Ankara", "İstanbul"}},
		}, []string{"Ada", "Bora", "Cem", "Derya"}},
		{"recent cart", []segment.Condition{
			segment.Carts{Count: segment.AtLeast(1), WithinDays: 30},
		}, []string{"Ada", "Bora"}},
		{"cart in a category nobody chose", []segment.Condition{
			segment.Carts{Count: segment.AtLeast(1), WithinDays: 30, Category: "Kitap"},
		}, nil},
		{"no recent order", []segment.Condition{
			segment.Orders{Count: segment.AtMost(0), WithinDays: 30},
		}, []string{"Ada", "Cem"}},
		{"no order in a category", []segment.Condition{
			segment.Orders{Count: segment.AtMost(0), WithinDays: 60, Category: "Kitap"},
		}, []string{"Ada", "Bora", "Cem"}},
		{"exactly one order", []segment.Condition{
			segment.Orders{Count: between(1, 1), WithinDays: 60},
		}, []string{"Bora"}},
		{"at least zero orders", []segment.Condition{
			segment.Orders{Count: segment.AtLeast(0), WithinDays: 60},
		}, []string{"Ada", "Bora", "Cem", "Derya"}},
		{"repeat buyer", []segment.Condition{
			segment.Orders{Count: segment.AtLeast(2), WithinDays: 60},
		}, []string{"Derya"}},
		{"bought from a category", []segment.Condition{
			segment.Orders{Count: segment.AtLeast(1), WithinDays: 60, Category: "Ayakkabı"},
		}, []string{"Bora"}},
		{"spent at least 1000 TL", []segment.Condition{
			segment.TotalSpent{AmountTRY: segment.AtLeast(1000), WithinDays: 60},
		}, []string{"Bora"}},
		{"spent between 100 and 200 TL", []segment.Condition{
			segment.TotalSpent{AmountTRY: between(100, 200), WithinDays: 60},
		}, []string{"Derya"}},
		{"new member", []segment.Condition{
			segment.Membership{Days: segment.AtMost(30)},
		}, []string{"Ada"}},
		{"example brief: abandoned cart in İstanbul", []segment.Condition{
			segment.City{Cities: []string{"İstanbul"}},
			segment.Carts{Count: segment.AtLeast(1), WithinDays: 30},
			segment.Orders{Count: segment.AtMost(0), WithinDays: 30},
		}, []string{"Ada"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectFirstNames(t, pool, segment.Rule{Conditions: tt.conditions}, time.Now())
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSegmentFilterJoinsGroupsByOr(t *testing.T) {
	pool := newSegmentTestPool(t)
	group := func(conditions ...segment.Condition) segment.Group { return segment.Group{Conditions: conditions} }
	istanbul, ankara := segment.City{Cities: []string{"İstanbul"}}, segment.City{Cities: []string{"Ankara"}}
	newMember := segment.Membership{Days: segment.AtMost(30)}
	bought := segment.Orders{Count: segment.AtLeast(1), WithinDays: 30}

	tests := []struct {
		name string
		rule segment.Rule
		want []string
	}{
		{"either side", segment.Rule{AnyOf: []segment.Group{group(ankara), group(newMember)}}, []string{"Ada", "Derya"}},
		{"all conditions of a side", segment.Rule{AnyOf: []segment.Group{group(istanbul, bought), group(ankara, newMember)}}, []string{"Bora"}},
		// Without brackets, Derya would be selected for her order alone.
		{"a shared condition binds every side", segment.Rule{
			Conditions: []segment.Condition{istanbul}, AnyOf: []segment.Group{group(newMember), group(bought)},
		}, []string{"Ada", "Bora"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := selectFirstNames(t, pool, tt.rule, time.Now()); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReadingsCountTheSameCustomersAsTheirRules(t *testing.T) {
	pool := newSegmentTestPool(t)
	rule := segment.Rule{
		Conditions: []segment.Condition{segment.City{Cities: []string{"İstanbul"}}},
		AnyOf: []segment.Group{
			{Conditions: []segment.Condition{segment.Membership{Days: segment.AtMost(30)}}},
			{Conditions: []segment.Condition{segment.Orders{Count: segment.AtLeast(1), WithinDays: 30}}},
		},
	}
	overlaps, err := NewSegments(pool).CountOverlaps(t.Context(), rule.Parts())
	if err != nil {
		t.Fatal(err)
	}
	readings := rule.Readings(overlaps)

	// Ada is the new member, Bora and Derya have bought something.
	for i, want := range [][]int{{1, 1}, {1, 2}, {3, 1, 2}} {
		if got := readings[i].Groups; !slices.Equal(got, want) {
			t.Errorf("reading %d: got groups %v, want %v", i, got, want)
		}
		if selected := selectFirstNames(t, pool, readings[i].Rule, time.Now()); readings[i].Total != len(selected) {
			t.Errorf("reading %d: got %d customers, but the rule selects %v", i, readings[i].Total, selected)
		}
	}
}

// Fifteen days ago, Cem's cart was 25 days old. Ada, Bora and Derya have
// been active since then.
func TestSegmentFilterCountsPeriodsFromAGivenMoment(t *testing.T) {
	pool := newSegmentTestPool(t)
	fifteenDaysAgo := time.Now().AddDate(0, 0, -15)

	tests := []struct {
		name      string
		condition segment.Condition
		want      []string
	}{
		{"an older cart stays in the period", segment.Carts{Count: segment.AtLeast(1), WithinDays: 30}, []string{"Ada", "Bora", "Cem"}},
		{"a later order is noticed", segment.Orders{Count: segment.AtMost(0), WithinDays: 30}, []string{"Ada", "Cem"}},
		{"membership does not grow", segment.Membership{Days: segment.AtMost(90)}, []string{"Ada", "Bora"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectFirstNames(t, pool, segment.Rule{Conditions: []segment.Condition{tt.condition}}, fifteenDaysAgo)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSegmentFilterKeepsValuesOutOfTheSQL(t *testing.T) {
	const attack = "x'); DROP TABLE customers; --"
	filter, args, err := buildSegmentFilter(segment.Rule{Conditions: []segment.Condition{
		segment.City{Cities: []string{attack}},
		segment.Orders{Count: segment.AtLeast(2), WithinDays: 30, Category: attack},
	}}, time.Now())
	if err != nil {
		t.Fatalf("build filter: %v", err)
	}
	if strings.Contains(filter, "DROP") {
		t.Errorf("value leaked into the SQL: %s", filter)
	}
	if len(args) != 5 {
		t.Errorf("got %d arguments, want 5", len(args))
	}
}

func TestCountAudienceCountsOnlyGrantedConsents(t *testing.T) {
	segments := NewSegments(newSegmentTestPool(t))

	got, err := segments.CountAudience(t.Context(), segment.Rule{})
	if err != nil {
		t.Fatalf("count audience: %v", err)
	}
	want := segment.Audience{Total: 4, SMS: 1, Email: 3, Languages: []segment.LanguageAudience{
		{Language: "", Total: 1},
		{Language: "de", Total: 1, Email: 1},
		{Language: "en", Total: 1, Email: 1},
		{Language: "tr", Total: 1, SMS: 1, Email: 1},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLongestValuesComeFromTheAudience(t *testing.T) {
	segments := NewSegments(newSegmentTestPool(t))

	tests := []struct {
		name string
		city string
		want content.Recipient
	}{
		{"only customers of the segment", "Ankara", content.Recipient{FirstName: "Derya", LastName: "D", City: "Ankara"}},
		{"nobody", "Atlantis", content.Recipient{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{tt.city}}}}
			got, err := segments.LongestValues(t.Context(), rule)
			if err != nil {
				t.Fatalf("find longest values: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSampleRecipientsComeFromTheAudience(t *testing.T) {
	segments := NewSegments(newSegmentTestPool(t))
	sample := func(language, mainLanguage string, limit int, conditions ...segment.Condition) []string {
		t.Helper()
		readers := content.Readers{Language: language, MainLanguage: mainLanguage, Languages: []string{"tr", "en"}}
		samples, err := segments.SampleRecipients(t.Context(), segment.Rule{Conditions: conditions}, readers, limit)
		if err != nil {
			t.Fatalf("find samples: %v", err)
		}
		var names []string
		for _, customer := range samples {
			names = append(names, customer.FirstName+" "+customer.City)
		}
		return names
	}

	istanbul := segment.City{Cities: []string{"İstanbul"}}
	for _, tt := range []struct {
		language, mainLanguage string
		want                   []string
	}{
		{"tr", "tr", []string{"Ada İstanbul", "Cem İstanbul"}},
		{"en", "tr", []string{"Bora İstanbul"}},
		// Bora has the longest values.
		{"en", "en", []string{"Bora İstanbul", "Cem İstanbul"}},
	} {
		if got := sample(tt.language, tt.mainLanguage, 3, istanbul); !slices.Equal(got, tt.want) {
			t.Errorf("the text in %q of a brief in %q: got %v, want %v", tt.language, tt.mainLanguage, got, tt.want)
		}
	}
	onlyTurkish := content.Readers{Language: "tr", MainLanguage: "tr", Languages: []string{"tr"}}
	everybody, err := segments.SampleRecipients(t.Context(), segment.Rule{Conditions: []segment.Condition{istanbul}}, onlyTurkish, 5)
	if err != nil || len(everybody) != 3 {
		t.Errorf("without an English text: got %v, error %v, want Bora too", everybody, err)
	}
	if got := sample("tr", "tr", 2); len(got) != 2 {
		t.Errorf("got %v, want 2 of 3 customers", got)
	}
	if got := sample("tr", "tr", 3, segment.City{Cities: []string{"Atlantis"}}); len(got) != 0 {
		t.Errorf("got %v for an empty audience", got)
	}
}

func TestVocabularyListsExistingValues(t *testing.T) {
	segments := NewSegments(newSegmentTestPool(t))

	got, err := segments.Vocabulary(t.Context())
	if err != nil {
		t.Fatalf("load vocabulary: %v", err)
	}
	slices.Sort(got.Cities)
	if !slices.Equal(got.Cities, []string{"Ankara", "İstanbul"}) {
		t.Errorf("unexpected cities %v", got.Cities)
	}
	if !slices.Equal(got.Categories, []string{"Ayakkabı", "Kitap"}) {
		t.Errorf("unexpected categories %v", got.Categories)
	}
}

func newSegmentTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newTestPool(t)
	if _, err := pool.Exec(t.Context(), segmentFixture); err != nil {
		t.Fatalf("insert fixture: %v", err)
	}
	return pool
}

func selectFirstNames(t *testing.T, pool *pgxpool.Pool, rule segment.Rule, asOf time.Time) []string {
	t.Helper()
	filter, args, err := buildSegmentFilter(rule, asOf)
	if err != nil {
		t.Fatalf("build filter: %v", err)
	}
	rows, err := pool.Query(t.Context(), "SELECT first_name FROM customers c WHERE "+filter+" ORDER BY first_name", args...)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read names: %v", err)
	}
	return names
}

// The fast search must find the same lengths as reading the whole audience.
func TestLongestValuesMatchAFullSearch(t *testing.T) {
	pool := newSegmentTestPool(t)
	segments := NewSegments(pool)
	istanbul, ankara := segment.City{Cities: []string{"İstanbul"}}, segment.City{Cities: []string{"Ankara"}}
	for _, rule := range []segment.Rule{
		{},
		{Conditions: []segment.Condition{istanbul}},
		{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara", "İstanbul"}}}},
		{AnyOf: []segment.Group{{Conditions: []segment.Condition{istanbul}}, {Conditions: []segment.Condition{ankara}}}},
	} {
		filter, args, err := buildSegmentFilter(rule, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var want [3]int
		query := `SELECT max(char_length(first_name)), max(char_length(last_name)), max(char_length(city)) FROM customers c WHERE ` + filter
		if err := pool.QueryRow(t.Context(), query, args...).Scan(&want[0], &want[1], &want[2]); err != nil {
			t.Fatal(err)
		}
		longest, err := segments.LongestValues(t.Context(), rule)
		if err != nil {
			t.Fatal(err)
		}
		got := [3]int{utf8.RuneCountInString(longest.FirstName), utf8.RuneCountInString(longest.LastName), utf8.RuneCountInString(longest.City)}
		if got != want {
			t.Errorf("%+v: got lengths %v, want %v", rule, got, want)
		}
	}
}
