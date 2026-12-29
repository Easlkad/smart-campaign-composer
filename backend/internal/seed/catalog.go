package seed

import (
	"cmp"
	"slices"
	"unicode/utf8"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// weighted pairs a value with how often it should be picked, relative to
// the other values of the same list.
type weighted[T any] struct {
	value  T
	weight int
}

// The long names are deliberate: they show whether an SMS still fits
// its limit after {{first_name}} is filled in.
var firstNames = []string{
	"Ayşe", "Fatma", "Zeynep", "Elif", "Merve", "Büşra", "Esra", "Selin", "Derya", "Gül",
	"İrem", "Şeyma", "Özlem", "Çiğdem", "Ece", "Defne", "Nazlı", "Ebru", "Pınar", "Ayşe Nur",
	"Mehmet", "Mustafa", "Ahmet", "Ali", "Hüseyin", "Hasan", "İbrahim", "Emre", "Burak", "Can",
	"Oğuz", "Ömer", "Yusuf", "Kerem", "Çağrı", "Umut", "Barış", "Serkan", "Tolga", "Muhammed Abdurrahman",
}

var lastNames = []string{
	"Yılmaz", "Kaya", "Demir", "Çelik", "Şahin", "Yıldız", "Yıldırım", "Öztürk", "Aydın", "Özdemir",
	"Arslan", "Doğan", "Kılıç", "Aslan", "Çetin", "Kara", "Koç", "Kurt", "Özkan", "Şimşek",
	"Polat", "Korkmaz", "Güneş", "Erdoğan", "Acar", "Bulut", "Tekin", "Aksoy", "Uçar", "Işık",
}

var cities = []weighted[string]{
	{"İstanbul", 32}, {"Ankara", 14}, {"İzmir", 11}, {"Bursa", 8}, {"Antalya", 8},
	{"Adana", 5}, {"Konya", 5}, {"Gaziantep", 4}, {"Kocaeli", 4}, {"Eskişehir", 3},
	{"Diyarbakır", 2}, {"Samsun", 2}, {"Trabzon", 1}, {"Muğla", 1},
}

var catalog = []Product{
	{Name: "Basic Tişört", Category: "Giyim", PriceKurus: 34990},
	{Name: "Slim Fit Kot Pantolon", Category: "Giyim", PriceKurus: 89990},
	{Name: "Yün Kaban", Category: "Giyim", PriceKurus: 349990},
	{Name: "Koşu Ayakkabısı", Category: "Ayakkabı", PriceKurus: 279990},
	{Name: "Deri Bot", Category: "Ayakkabı", PriceKurus: 319990},
	{Name: "Günlük Sneaker", Category: "Ayakkabı", PriceKurus: 199990},
	{Name: "Kablosuz Kulaklık", Category: "Elektronik", PriceKurus: 249990},
	{Name: "Akıllı Saat", Category: "Elektronik", PriceKurus: 599990},
	{Name: "Taşınabilir Şarj Cihazı", Category: "Elektronik", PriceKurus: 79990},
	{Name: "Nevresim Takımı", Category: "Ev", PriceKurus: 129990},
	{Name: "Kahve Makinesi", Category: "Ev", PriceKurus: 449990},
	{Name: "Seramik Kupa", Category: "Ev", PriceKurus: 19990},
	{Name: "Nemlendirici Krem", Category: "Kozmetik", PriceKurus: 39990},
	{Name: "Parfüm", Category: "Kozmetik", PriceKurus: 189990},
	{Name: "Yoga Matı", Category: "Spor", PriceKurus: 59990},
	{Name: "Dambıl Seti", Category: "Spor", PriceKurus: 149990},
}

// Vocabulary lists the cities and categories that the generated customers
// and products use.
func Vocabulary() segment.Vocabulary {
	var vocabulary segment.Vocabulary
	for _, city := range cities {
		vocabulary.Cities = append(vocabulary.Cities, city.value)
	}
	for _, product := range catalog {
		if !slices.Contains(vocabulary.Categories, product.Category) {
			vocabulary.Categories = append(vocabulary.Categories, product.Category)
		}
	}
	return vocabulary
}

// LongestValues is the customer whose personalized texts are the longest.
func LongestValues() content.Recipient {
	return content.Recipient{
		FirstName: longest(firstNames), LastName: longest(lastNames), City: longest(Vocabulary().Cities),
	}
}

func longest(values []string) string {
	return slices.MaxFunc(values, func(a, b string) int {
		return cmp.Compare(utf8.RuneCountInString(a), utf8.RuneCountInString(b))
	})
}
