package compose

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/content"
)

// The numbers are published examples or invented, they belong to nobody.
func TestPersonalDataIsFound(t *testing.T) {
	for text, want := range map[string]PersonalDataKind{
		"Ayşe Örnek, 0555 000 00 00":                   PhoneNumber,
		"Numarası 05550000000.":                        PhoneNumber,
		"+90 (555) 000-00-00 ara":                      PhoneNumber,
		"5550000000'ı ara":                             PhoneNumber,
		"Call +44 7700 900123 now":                     PhoneNumber,
		"Ruf 0049 151 00000000 an":                     PhoneNumber,
		"اتصل على ٠٥٥٥٠٠٠٠٠٠٠":                         PhoneNumber,
		"ayse.ornek@posta.example adresine":            EmailAddress,
		"TC kimlik no: 10000000146":                    NationalID,
		"IBAN: TR33 0006 1005 1978 6457 8413 26":       BankAccount,
		"Konto de89370400440532013000":                 BankAccount,
		"IBAN GB82 WEST 1234 5698 7654 32":             BankAccount,
		"Kart 4111 1111 1111 1111, son kullanma 01/30": CardNumber,
		"card 378282246310005":                         CardNumber,
	} {
		if got := findPersonalData(text); !slices.Equal(got, []PersonalDataKind{want}) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
	both := findPersonalData("0555 000 00 00 ve 0555 000 00 01, kimlik 10000000146")
	if want := []PersonalDataKind{PhoneNumber, NationalID}; !slices.Equal(both, want) {
		t.Errorf("got %q, want each kind once: %q", both, want)
	}
}

func TestNormalCampaignsHaveNoPersonalData(t *testing.T) {
	for _, text := range []string{
		"Son 90 günde 5000 TL ve üzeri harcayanlara %20 indirim, kod SEPET20",
		"Ciromuz 5.000.000.000 TL oldu, 500 000 kişiye ulaştık",
		"Bizi 0850 000 00 00, 444 0 000 veya +90 212 000 00 00 numarasından arayın",
		"Sorular için destek@magaza.example ve INFO@magaza.example",
		"15.01.2027 - 31.01.2027 arasında, saat 10:00-22:00",
		"Barkod 8690000000012, takip no 12345678901",
		"Sipariş no 4111111111111112",
		"IBAN TR00 0000 0000 0000 0000 0000 00",
		"@magaza hesabımızı takip edin",
	} {
		if got := findPersonalData(text); len(got) > 0 {
			t.Errorf("%q: found %q", text, got)
		}
	}
}

func TestPersonalDataNeverReachesTheModel(t *testing.T) {
	const phone = "0555 000 00 00"
	check := func(t *testing.T, err error, called, inOriginal bool) {
		t.Helper()
		var found *PersonalDataError
		if !errors.As(err, &found) || found.InOriginal != inOriginal || !slices.Equal(found.Kinds, []PersonalDataKind{PhoneNumber}) {
			t.Fatalf("got error %v", err)
		}
		if called {
			t.Error("the model was asked")
		}
		if strings.Contains(err.Error(), "555") {
			t.Error("the error repeats the number")
		}
	}

	t.Run("segment", func(t *testing.T) {
		model := &scriptedModel{}
		_, err := NewSegmentComposer(model, fixedVocabulary{}).Compose(t.Context(), "Ayşe için yaz: "+phone)
		check(t, err, len(model.requests) > 0, false)
	})
	t.Run("content", func(t *testing.T) {
		model := &writingModel{}
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), taskFor("Ayşe için yaz: "+phone), ignoreProgress)
		check(t, err, model.called, false)
	})
	t.Run("text A", func(t *testing.T) {
		model := &writingModel{}
		task := taskFor("Yeni sezon")
		task.Alternative = &Alternative{Angle: content.Benefit, Original: content.Content{EmailBody: "Ara: " + phone}}
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), task, ignoreProgress)
		check(t, err, model.called, true)
	})
}
