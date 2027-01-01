package content

import (
	"errors"
	"testing"

	"smart-campaign-composer/internal/validation"
)

func TestLinksAreAllowedOnlyToTrustedSites(t *testing.T) {
	sites := Sites{"magaza.example", "mağaza.example"}
	const ok = ""
	tests := []struct{ text, want string }{
		{"Göz at: https://magaza.example", ok},
		{"Göz at: https://magaza.example/yaz?k=1", ok},
		{"Adres: (https://magaza.example).", ok},
		{"Bak: https://Magaza.Example, kaçırma", ok},
		{"HTTPS://MAGAZA.EXAMPLE/yaz!", ok},
		{"https://magaza.example.", ok},
		{"https://magaza.example:443/yaz", ok},
		{"https://mağaza.example", ok},

		{"magaza.example", codeInsecureLink},
		{"magaza.example/yaz'da görüşürüz", codeInsecureLink},

		{"http://magaza.example/yaz", codeInsecureLink},
		{"http://sahte.example", codeUntrustedLink},
		{"sahte.example/yaz", codeUntrustedLink},
		{"www.sahte.example", codeUntrustedLink},
		{"bit.ly/3xYz", codeUntrustedLink},
		{"ftp://magaza.example", codeUntrustedLink},
		{"javascript://magaza.example/%0aalert(1)", codeUntrustedLink},

		// A subdomain has to be listed itself.
		{"https://www.magaza.example", codeUntrustedLink},
		{"https://blog.magaza.example/yaz", codeUntrustedLink},
		{"https://magaza.example./yaz", ok},

		// Names that only look like the trusted one.
		{"magaza.example.sahte.example", codeUntrustedLink},
		{"sahtemagaza.example", codeUntrustedLink},
		{"sahte-magaza.example", codeUntrustedLink},
		{"mаgaza.example", codeUntrustedLink}, // The first "a" is Cyrillic.
		{"magaza.example。sahte.example", codeUntrustedLink},
		{"magaza.example\u200b.sahte.example", codeUntrustedLink},
		{"sahte.exam\u200bple", codeUntrustedLink},
		{"sahte.\u00adexample", codeUntrustedLink},
		{"xn--mgaza-0ve.example", codeUntrustedLink},
		{"https://magaza.example@sahte.example", codeUntrustedLink},
		{"https://magaza.example:sifre@sahte.example", codeUntrustedLink},
		{`https://sahte.example\@magaza.example`, codeUntrustedLink},
		{`https://magaza.example\.sahte.example`, codeUntrustedLink},
		{"biri@sahte.example/giris", codeUntrustedLink},
		{"Link=sahte.example", codeUntrustedLink},
		{"https://magaza.example,sahte.example", codeUntrustedLink},

		{"192.168.1.10/yaz", codeUntrustedLink},
		{"https://192.168.1.10", codeUntrustedLink},
		{"https://3232235786/", codeUntrustedLink},
		{"https://", codeUntrustedLink},

		{"magaza.example/?ad={{first_name}}", codeLinkVariable},
		{"https://magaza.example/{{ city }}", codeLinkVariable},
		{"https://{{city}}.magaza.example", codeLinkVariable},
		{"{{city}}.example", codeUntrustedLink},
		{"magaza.example{{first_name}}", codeUntrustedLink},
		{"sahte.{{city}}", codeUntrustedLink},

		// No links.
		{"Merhaba {{first_name}}, 1.250,90 TL ve 24.90TL", ok},
		{"Saat 10.30'da, 15.08.2026 günü. Kaçırma...hemen gel", ok},
		{"Örnek A.Ş., T.C. ve vb. Hemen", ok},
		{"Sorular: destek@sahte.example", ok},
		{"Yazı ve/veya kışı seç, 7/24", ok},
		// A missing space looks like a link, and phones may make it one.
		{"İndirim bitti.Hemen gel", codeUntrustedLink},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			var problems validation.Problems
			sites.check(&problems, "sms", tt.text)
			got := ok
			for _, problem := range problems {
				got = problem.Code
			}
			if got != tt.want || len(problems) > 1 {
				t.Errorf("got %+v, want %q", problems, tt.want)
			}
		})
	}
}

func TestWithoutTrustedSitesNoLinkIsAllowed(t *testing.T) {
	linked := validContent()
	linked.EmailBody += " https://magaza.example"
	assertProblems(t, linked.Validate(longest, nil), "email_body")
	if err := linked.Validate(longest, Sites{"magaza.example"}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestALinkIsReportedAsItWasWritten(t *testing.T) {
	text := "Selam {{first_name}}! Bak: (https://sahte.example/{{ city }}/{{last_name}}), sonra sahte.example."
	links := FindLinks(text)
	if len(links) != 2 || links[0].Text != "https://sahte.example/{{ city }}/{{last_name}}" || links[1].Text != "sahte.example" {
		t.Errorf("got %+v", links)
	}
}

func TestSameTarget(t *testing.T) {
	first := func(text string) Link { return FindLinks(text)[0] }
	link := first("magaza.example/Yaz")
	for text, want := range map[string]bool{
		"https://magaza.example/Yaz":  true,
		"https://MAGAZA.example/Yaz/": true,
		"magaza.example/yaz":          false,
		"magaza.example":              false,
		"www.magaza.example/Yaz":      false,
	} {
		if got := link.SameTarget(first(text)); got != want {
			t.Errorf("%s: got %v, want %v", text, got, want)
		}
	}
}

func TestParseSites(t *testing.T) {
	got, err := ParseSites(" Magaza.Example, magaza.com.tr ,")
	if err != nil || len(got) != 2 || got[0] != "magaza.example" || got[1] != "magaza.com.tr" {
		t.Errorf("got %v, error %v", got, err)
	}
	if got, err := ParseSites(""); err != nil || len(got) != 0 {
		t.Errorf("an empty list: got %v, error %v", got, err)
	}
	for _, list := range []string{"https://magaza.example", "magaza.example/yaz", "com", "*.example", "a.example b.example", "ok.example,."} {
		if _, err := ParseSites(list); err == nil {
			t.Errorf("accepted %q", list)
		}
	}
}

func FuzzFindLinks(f *testing.F) {
	f.Add("https://a.example@{{city}}.b.example:80\\x")
	f.Fuzz(func(t *testing.T, text string) {
		for _, link := range FindLinks(text) {
			if (Sites{}).Trust(link) {
				t.Errorf("%q is trusted without any site", link.Text)
			}
		}
		var invalid *validation.Error
		_ = errors.As(Content{SMS: text}.Validate(Recipient{}, Sites{"a.example"}), &invalid)
	})
}
