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

// LanguageAudience counts the customers who speak one language.
type LanguageAudience struct {
	// Language is empty for customers whose language nobody knows.
	Language string `json:"language"`
	// TextLanguage is the language that they are written to in.
	TextLanguage string `json:"text_language"`
	Total        int    `json:"total"`
	SMS          int    `json:"sms"`
	Email        int    `json:"email"`
}

// Reachable is false when nobody of them gave consent.
func (a LanguageAudience) Reachable() bool { return a.SMS+a.Email > 0 }
