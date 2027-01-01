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

// Channels lists every channel.
var Channels = []Channel{SMS, Email}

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

// Batch is what a worker gets when it asks for messages.
type Batch struct {
	Messages []Message
	// Skipped holds the reasons of the messages that must not be sent.
	Skipped []string
}

// empty means that nothing was due.
func (b Batch) empty() bool { return len(b.Messages)+len(b.Skipped) == 0 }

// Prepared is the result of turning some recipients into messages.
type Prepared struct {
	Messages int
	// Cancelled messages belong to a stopped campaign and are closed already.
	Cancelled int
}

// PartError says that some recipients could not be turned into messages. The
// others are not affected.
type PartError struct {
	PartID, CampaignID string
	// Failures counts the attempts so far.
	Failures int
	// SetAside is how many people were given up. Zero means another attempt.
	SetAside int
	Cause    error
}

func (e *PartError) Error() string { return "prepare messages: " + e.Cause.Error() }
func (e *PartError) Unwrap() error { return e.Cause }

// Backlog describes the waiting messages of a channel.
type Backlog struct {
	// Preparing counts recipients whose message is still to be written.
	Preparing int
	// SetAside counts recipients whose message could not be written.
	SetAside int
	Due      int
	// Later counts messages of scheduled campaigns and pauses between retries.
	Later int
	// Delay is how long the oldest message is overdue.
	Delay time.Duration
}

// Letter is what the provider receives.
type Letter struct {
	ID      string
	Channel Channel
	To      string
	Subject string
	Text    string
}

var (
	errUnfitContent  = errors.New("the personalized text breaks a limit")
	errUntrustedLink = errors.New("the personalized text links to a site that is not trusted")
	errDelayed       = errors.New("the last check of the customer is too old")
)

// personalize fills in the customer's values. The limits and links were checked
// at the approval, but the customer's name or the trusted sites may have changed
// since then, or the name itself may contain a link.
func (m Message) personalize(trusted content.Sites) (Letter, error) {
	letter := Letter{ID: m.ID, Channel: m.Channel, To: m.To}
	texts := m.Content.For(m.Recipient)
	if m.Channel == SMS {
		letter.Text = texts.SMS
		return letter, errors.Join(checkLength(letter.Text, content.MaxSMSLength), checkLinks(letter.Text, trusted))
	}

	letter.Subject = texts.EmailSubject
	letter.Text = texts.EmailBody
	if strings.ContainsFunc(letter.Subject, unicode.IsControl) {
		return Letter{}, errUnfitContent
	}
	return letter, errors.Join(
		checkLength(letter.Subject, content.MaxEmailSubjectLength),
		checkLength(letter.Text, content.MaxEmailBodyLength),
		checkLinks(letter.Subject, trusted),
		checkLinks(letter.Text, trusted),
	)
}

// checkLength also refuses an empty text, which is a missing one.
func checkLength(text string, limit int) error {
	if text == "" || len([]rune(text)) > limit {
		return errUnfitContent
	}
	return nil
}

func checkLinks(text string, trusted content.Sites) error {
	if !trusted.TrustAll(text) {
		return errUntrustedLink
	}
	return nil
}
