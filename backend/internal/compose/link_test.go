package compose

import (
	"testing"

	"smart-campaign-composer/internal/content"
)

func TestLinksAreComparedWithTheBrief(t *testing.T) {
	tests := []struct {
		name, brief, sms  string
		problems, warning string
	}{
		{"from the brief", "Link: magaza.example/yaz", "https://magaza.example/yaz", "", ""},
		{"trusted but invented", "Yazı duyur", "https://magaza.example/yaz", "", "invented_link"},
		{"another page", "Link: magaza.example/yaz", "https://magaza.example/kis", "", "invented_link"},
		{"without https", "Link: magaza.example/yaz", "magaza.example/yaz", "insecure_link", ""},
		{"not trusted, even in the brief", "Link: sahte.example", "sahte.example", "untrusted_link", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			composer := NewContentComposer(nil, contentStore{}, content.Sites{"magaza.example"}, content.Languages{"tr", "en"})
			draft, err := composer.Check(t.Context(), taskFor(tt.brief), content.Content{SMS: tt.sms, EmailSubject: "Konu", EmailBody: "Metin"})
			if err != nil {
				t.Fatal(err)
			}
			if draft.Problems == nil || draft.Warnings == nil {
				t.Error("the web application needs a list, even an empty one")
			}
			problem, warning := "", ""
			for _, found := range draft.Problems {
				problem += found.Code
			}
			for _, found := range draft.Warnings {
				warning += found.Code
			}
			if problem != tt.problems || warning != tt.warning {
				t.Errorf("got problem %q and warning %q", problem, warning)
			}
		})
	}
}
