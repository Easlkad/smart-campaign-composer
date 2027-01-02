package campaign

import (
	"errors"
	"time"
)

var ErrNotApproved = errors.New("the campaign is not approved yet")

// Progress shows how far the messages of an approved campaign are.
type Progress struct {
	// Started is false as long as the scheduled start is ahead. Nothing is
	// counted then. It stays false when the campaign was stopped before.
	Started bool            `json:"started"`
	SMS     ChannelProgress `json:"sms"`
	Email   ChannelProgress `json:"email"`
	// Variants splits the same numbers in an A/B test and is nil without one.
	Variants *VariantProgress `json:"variants"`
	// Finished is true when no message is preparing or waiting anymore.
	Finished bool `json:"finished"`
	// Stopped is true as soon as the marketer has stopped the campaign.
	Stopped bool `json:"stopped"`
	// StoppedAt and StoppedBy are nil unless Stopped is true. Nobody may be
	// known for an old campaign.
	StoppedAt *time.Time `json:"stopped_at"`
	StoppedBy *Person    `json:"stopped_by"`
	// FinishedAt is when the last message was closed. It is nil until Finished
	// is true, and when sending never started.
	FinishedAt *time.Time `json:"finished_at"`
}

type VariantProgress struct {
	A ChannelsProgress `json:"a"`
	B ChannelsProgress `json:"b"`
}

type ChannelsProgress struct {
	SMS   ChannelProgress `json:"sms"`
	Email ChannelProgress `json:"email"`
}

type ChannelProgress struct {
	// Preparing counts recipients whose message is still to be written.
	Preparing int `json:"preparing"`
	// Waiting includes messages that will be tried again.
	Waiting int `json:"waiting"`
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
	// Unknown messages may or may not have been delivered.
	Unknown int `json:"unknown"`
	// Reasons counts why messages have failed or were skipped.
	Reasons map[string]int `json:"reasons"`
}

// Open counts the messages that still have to be dealt with.
func (p ChannelProgress) Open() int { return p.Preparing + p.Waiting }
