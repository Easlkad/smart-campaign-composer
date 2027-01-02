package segment

// Audience says how many customers a rule selects and how many of them
// gave consent for each channel.
type Audience struct {
	Total int `json:"total"`
	SMS   int `json:"sms"`
	Email int `json:"email"`
	// Languages splits the same customers by the language that they speak.
	Languages []LanguageAudience `json:"languages"`
}

// Reach counts customers and how many of them each channel reaches.
type Reach struct {
	Total int `json:"total"`
	SMS   int `json:"sms"`
	Email int `json:"email"`
}

// LanguageAudience counts the customers who speak one language.
type LanguageAudience struct {
	// Language is empty for customers whose language nobody knows.
	Language string `json:"language"`
	// TextLanguage is the language that they are written to in.
	TextLanguage string `json:"text_language"`
	// Available means that a campaign can choose this language.
	Available bool `json:"available"`
	Total     int  `json:"total"`
	SMS       int  `json:"sms"`
	Email     int  `json:"email"`
}

// Reachable is false when nobody of them gave consent.
func (a LanguageAudience) Reachable() bool { return a.SMS+a.Email > 0 }

// SuggestLanguages returns the main language and every available one that
// somebody speaks who may be contacted.
func (a Audience) SuggestLanguages(mainLanguage string) []string {
	suggested := []string{mainLanguage}
	for _, group := range a.Languages {
		if group.Available && group.Reachable() && group.Language != mainLanguage {
			suggested = append(suggested, group.Language)
		}
	}
	return suggested
}
