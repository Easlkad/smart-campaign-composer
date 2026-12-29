// Package delivery takes queued messages, checks them one last time and
// hands them to the provider.
package delivery

import (
	"errors"
	"strings"
	"time"
	"unicode"

	"smart-campaign-composer/internal/content"
)

type Channel string

const (
	SMS   Channel = "sms"
	Email Channel = "email"
)

var channels = []Channel{SMS, Email}

// Message is a queued message that this worker has taken. The queue has just
// checked the customer's consent and that the segment still includes them.
type Message struct {
	ID      string
	Channel Channel
	// To is a phone number or an email address.
	To        string
	Content   content.Content
	Recipient content.Recipient
	// Claims counts how often a worker has taken the message.
	Claims int
	// Attempts counts the earlier failures that used up a chance.
	Attempts int
	// RetryingFor is the time since the first attempt.
	RetryingFor time.Duration
}

// Letter is what the provider receives.
type Letter struct {
	ID      string
	Channel Channel
	To      string
	Subject string
	Text    string
}

var errUnfitContent = errors.New("the personalized text breaks a limit")

// personalize fills in the customer's values. The limits were checked at the
// approval, but the customer's name may have changed since then.
func (m Message) personalize() (Letter, error) {
	letter := Letter{ID: m.ID, Channel: m.Channel, To: m.To}
	if m.Channel == SMS {
		letter.Text = content.Render(m.Content.SMS, m.Recipient)
		return letter, checkLength(letter.Text, content.MaxSMSLength)
	}

	letter.Subject = content.Render(m.Content.EmailSubject, m.Recipient)
	letter.Text = content.Render(m.Content.EmailBody, m.Recipient)
	if strings.ContainsFunc(letter.Subject, unicode.IsControl) {
		return Letter{}, errUnfitContent
	}
	return letter, errors.Join(
		checkLength(letter.Subject, content.MaxEmailSubjectLength),
		checkLength(letter.Text, content.MaxEmailBodyLength),
	)
}

func checkLength(text string, limit int) error {
	if len([]rune(text)) > limit {
		return errUnfitContent
	}
	return nil
}
