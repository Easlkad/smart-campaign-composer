package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// ContentRequest is everything the model may know. It never contains customer
// data. The rule is needed beside the brief, because the marketer may have
// edited it.
type ContentRequest struct {
	Brief string
	Rule  segment.Rule
}

// ContentModel writes a content.Content as JSON and passes on every piece of
// it immediately. The pieces are unverified, and only a nil error means that
// the answer is complete. It must stop when onPiece returns an error.
type ContentModel interface {
	WriteContent(ctx context.Context, request ContentRequest, onPiece func(string) error) error
}

// ContentStore knows the customers that will receive the content.
type ContentStore interface {
	VocabularySource
	LongestValues(ctx context.Context, rule segment.Rule) (content.Recipient, error)
}

// ContentProgress is the next piece of one field.
type ContentProgress struct {
	Field string `json:"field"`
	Text  string `json:"text"`
	// Length is the whole field so far, with the longest customer values.
	Length int `json:"length"`
	Limit  int `json:"limit"`
}

// FieldSize compares a field, with the longest customer values, to its limit.
type FieldSize struct {
	Length int `json:"length"`
	Limit  int `json:"limit"`
}

// ContentDraft is a finished text that the marketer can edit. It must not be
// sent while it has problems. Warnings only ask for attention.
type ContentDraft struct {
	Content  content.Content      `json:"content"`
	Sizes    map[string]FieldSize `json:"sizes"`
	SMSSize  content.SMSSize      `json:"sms_size"`
	Problems []validation.Problem `json:"problems"`
	Warnings []validation.Problem `json:"warnings"`
}

// ContentComposer writes the SMS and the email of a campaign.
type ContentComposer struct {
	model ContentModel
	store ContentStore
}

func NewContentComposer(model ContentModel, store ContentStore) *ContentComposer {
	return &ContentComposer{model: model, store: store}
}

// Compose reports the text while it is being written. A text that breaks a
// limit is not an error: the marketer has already seen it and corrects it.
func (c *ContentComposer) Compose(
	ctx context.Context, brief string, rule segment.Rule, onProgress func(ContentProgress) error,
) (ContentDraft, error) {
	brief, err := CleanBrief(brief)
	if err != nil {
		return ContentDraft{}, err
	}
	longest, err := c.longestValues(ctx, rule)
	if err != nil {
		return ContentDraft{}, err
	}

	answer := &partialAnswer{longest: longest}
	err = c.model.WriteContent(ctx, ContentRequest{Brief: brief, Rule: rule}, func(piece string) error {
		for _, progress := range answer.add(piece) {
			if err := onProgress(progress); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ContentDraft{}, fmt.Errorf("write content: %w", err)
	}
	written, err := decodeContent(answer.received)
	if err != nil {
		return ContentDraft{}, err
	}
	return review(brief, written, longest), nil
}

// Check reviews a text that the marketer has edited.
func (c *ContentComposer) Check(
	ctx context.Context, brief string, rule segment.Rule, edited content.Content,
) (ContentDraft, error) {
	longest, err := c.longestValues(ctx, rule)
	if err != nil {
		return ContentDraft{}, err
	}
	return review(brief, edited, longest), nil
}

func (c *ContentComposer) longestValues(ctx context.Context, rule segment.Rule) (content.Recipient, error) {
	vocabulary, err := c.store.Vocabulary(ctx)
	if err != nil {
		return content.Recipient{}, err
	}
	if err := rule.Validate(vocabulary); err != nil {
		return content.Recipient{}, err
	}
	return c.store.LongestValues(ctx, rule)
}

func decodeContent(answer []byte) (content.Content, error) {
	decoder := json.NewDecoder(bytes.NewReader(answer))
	decoder.DisallowUnknownFields()

	var written content.Content
	if err := decoder.Decode(&written); err != nil {
		return content.Content{}, fmt.Errorf("%w: decode content: %w", ErrUnusableAnswer, err)
	}
	return written, nil
}

func review(brief string, written content.Content, longest content.Recipient) ContentDraft {
	draft := ContentDraft{
		Content:  written,
		Sizes:    map[string]FieldSize{},
		SMSSize:  content.MeasureSMS(content.Render(written.SMS, longest)),
		Problems: []validation.Problem{},
		Warnings: findInventedDiscounts(brief, written),
	}
	for _, field := range written.Fields() {
		draft.Sizes[field.Name] = FieldSize{Length: content.Length(field.Text, longest), Limit: field.Limit}
	}
	var invalid *validation.Error
	if errors.As(written.Validate(longest), &invalid) {
		draft.Problems = invalid.Problems
	}
	return draft
}
