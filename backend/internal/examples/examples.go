// Package examples holds briefs that people can try with one click.
package examples

type Brief struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Briefs must also work with the mock model, which knows only a few phrases.
var Briefs = []Brief{
	{
		Title: "Sepetini unutanlar",
		Text:  "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
	},
	{
		Title: "Kategori ve iki şehir",
		Text:  "Son 60 günde sepetine ayakkabı ekleyen Ankara ve İzmir'deki müşterilere %15 indirim duyur. Kısa ve net olsun.",
	},
	{
		Title: "“Veya” ile iki grup",
		Text:  "Ankara'da yaşayan veya son 30 günde sepetine ürün ekleyen müşterilere %10 indirim duyur. Samimi olsun.",
	},
	{
		Title: "Herkese duyuru",
		Text:  "Yeni sezonun başladığını tüm müşterilere heyecanlı bir dille duyur.",
	},
	{
		Title: "Karşılanamayan istek",
		Text:  "İzmir'deki kadın müşterilere %20 indirim duyur. Nazik bir dille yaz.",
	},
}
