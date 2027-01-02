package content

import "testing"

func TestSharedWords(t *testing.T) {
	const subject = "Kışlık ürünlerde %40 indirim"
	for other, want := range map[string]float64{
		subject: 1,
		"Şimdi değerlendir: kışlık ürünlerde %40 indirim": 0.6,
		"KIŞLIK ürünlerde İNDİRİM":                        1,
		"Dolabını yenilemenin zamanı":                     0,
		"":                                                0,
	} {
		if got := SharedWords(subject, other); got != want {
			t.Errorf("%q: got %v, want %v", other, got, want)
		}
	}
	if got := SharedWords("", ""); got != 0 {
		t.Errorf("empty texts: got %v", got)
	}
}
