package segment

// Audience says how many customers a rule selects and how many of them
// gave consent for each channel.
type Audience struct {
	Total int `json:"total"`
	SMS   int `json:"sms"`
	Email int `json:"email"`
}
