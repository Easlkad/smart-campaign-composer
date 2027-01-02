package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

var (
	ErrInvalidAngle = errors.New("the angle of an alternative text is unknown")
	ErrNoReaders    = errors.New("nobody who may be contacted would get this text")
)

// ContentRequest is everything the model may know. It never contains customer
// data. The rule is needed beside the brief, because the marketer may have
// edited it.
type ContentRequest struct {
	Brief string
	Rule  segment.Rule
	// Language is the one to write in, which may differ from the brief's.
	Language string
	// Alternative is set for text B of an A/B test.
	Alternative *Alternative
	// Instructions are the ones for this text, the oldest first.
	Instructions []WrittenInstruction
}

// Alternative asks for a text that differs from another one by its angle.
type Alternative struct {
	Angle content.Angle `json:"angle"`
	// Original is text A in the same language. It comes from the browser.
	Original content.Content `json:"original"`
}

func (a *Alternative) check() error {
	if a == nil {
		return nil
	}
	if !a.Angle.Known() {
		return ErrInvalidAngle
	}
	// The marketer may have added something by hand.
	original := strings.Join([]string{a.Original.SMS, a.Original.EmailSubject, a.Original.EmailBody}, "\n")
	if kinds := findPersonalData(original); len(kinds) > 0 {
		return &PersonalDataError{Kinds: kinds, InOriginal: true}
	}
	return nil
}

// contentAnswer is what the model writes: a text, or why there is none.
type contentAnswer struct {
	Declined DeclineReason `json:"declined"`
	content.Content
}

// ContentModel writes a contentAnswer as JSON and passes on every piece of
// it immediately. The pieces are unverified, and only a nil error means that
// the answer is complete. It must stop when onPiece returns an error.
type ContentModel interface {
	WriteContent(ctx context.Context, request ContentRequest, onPiece func(string) error) error
}

// maxPreviews is enough to see names and cities of different lengths.
const maxPreviews = 3

// ContentStore knows the customers that will receive the content.
type ContentStore interface {
	VocabularySource
	LongestValuesSource
	// SampleRecipients returns a few readers, the one with the longest values
	// first.
	SampleRecipients(ctx context.Context, rule segment.Rule, readers content.Readers, limit int) ([]content.Recipient, error)
	// HasReaders is true when somebody would get the text who may be contacted.
	HasReaders(ctx context.Context, rule segment.Rule, readers content.Readers) (bool, error)
}

// Task describes one text of a campaign.
type Task struct {
	Brief string
	Rule  segment.Rule
	content.Readers
	Alternative *Alternative
	// Variant and Instructions belong to the campaign.
	Variant      content.Variant
	Instructions []Instruction
	// WrittenFor is the rule that a text to check was written for, or nil when
	// that is Rule.
	WrittenFor *segment.Rule
}

// promises is everything that the marketer has said about this text.
func (t Task) promises() string {
	said := []string{t.Brief}
	for _, instruction := range selectInstructions(t.Instructions, t.Language, t.Variant) {
		said = append(said, instruction.Text)
	}
	return strings.Join(said, "\n")
}

// Preview is the content as one customer would receive it.
type Preview struct {
	FirstName string          `json:"first_name"`
	LastName  string          `json:"last_name"`
	City      string          `json:"city"`
	Content   content.Content `json:"content"`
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
	Previews []Preview            `json:"previews"`
	// Outdated means that the text was written for another audience.
	Outdated bool `json:"outdated"`
}

// ContentComposer writes the SMS and the email of a campaign.
type ContentComposer struct {
	model ContentModel
	store ContentStore
	// trusted are the sites that a text may link to.
	trusted content.Sites
	offered content.Languages
}

func NewContentComposer(model ContentModel, store ContentStore, trusted content.Sites, offered content.Languages) *ContentComposer {
	return &ContentComposer{model: model, store: store, trusted: trusted, offered: offered}
}

// Compose reports the text while it is being written. A text that breaks a
// limit is not an error: the marketer has already seen it and corrects it.
func (c *ContentComposer) Compose(
	ctx context.Context, task Task, onProgress func(ContentProgress) error,
) (ContentDraft, error) {
	brief, err := CleanBrief(task.Brief)
	if err != nil {
		return ContentDraft{}, err
	}
	if err := task.Alternative.check(); err != nil {
		return ContentDraft{}, err
	}
	if err := checkInstructions(task.Instructions); err != nil {
		return ContentDraft{}, err
	}
	samples, err := c.findSamples(ctx, task)
	if err != nil {
		return ContentDraft{}, err
	}
	if err := c.confirmReaders(ctx, task); err != nil {
		return ContentDraft{}, err
	}
	// The final text is checked more exactly, so its length may be smaller than
	// the last one reported here.
	longest, err := LongestValuesFor(ctx, c.store, task.Rule)
	if err != nil {
		return ContentDraft{}, err
	}

	request := ContentRequest{
		Brief: brief, Rule: task.Rule, Language: task.Language, Alternative: task.Alternative,
		Instructions: selectInstructions(task.Instructions, task.Language, task.Variant),
	}
	answer := &partialAnswer{longest: longest}
	err = c.model.WriteContent(ctx, request, func(piece string) error {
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
	return c.review(ctx, task, written, samples)
}

// Check reviews a text that the marketer has edited.
func (c *ContentComposer) Check(ctx context.Context, task Task, edited content.Content) (ContentDraft, error) {
	samples, err := c.findSamples(ctx, task)
	if err != nil {
		return ContentDraft{}, err
	}
	draft, err := c.review(ctx, task, edited, samples)
	if err != nil {
		return ContentDraft{}, err
	}
	draft.Outdated = task.WrittenFor != nil && !task.WrittenFor.Equal(task.Rule)
	return draft, nil
}

// findSamples checks the task and returns a few of its readers.
func (c *ContentComposer) findSamples(ctx context.Context, task Task) ([]content.Recipient, error) {
	readers, err := c.completeReaders(task.Readers)
	if err != nil {
		return nil, err
	}
	vocabulary, err := c.store.Vocabulary(ctx)
	if err != nil {
		return nil, err
	}
	if err := task.Rule.Validate(vocabulary); err != nil {
		return nil, err
	}
	return c.store.SampleRecipients(ctx, task.Rule, readers, maxPreviews)
}

func (c *ContentComposer) completeReaders(readers content.Readers) (content.Readers, error) {
	var err error
	if readers.Languages, err = ChooseLanguages(c.offered, readers.MainLanguage, readers.Languages); err != nil {
		return content.Readers{}, err
	}
	if !slices.Contains(readers.Languages, readers.Language) {
		return content.Readers{}, ErrInvalidLanguages
	}
	return readers, nil
}

// confirmReaders saves the call to the model for a text that nobody would get.
// The browser asks only for the others, but it is not the one who pays.
func (c *ContentComposer) confirmReaders(ctx context.Context, task Task) error {
	readers, err := c.completeReaders(task.Readers)
	if err != nil {
		return err
	}
	needed, err := c.store.HasReaders(ctx, task.Rule, readers)
	if err == nil && !needed {
		return ErrNoReaders
	}
	return err
}

func decodeContent(answer []byte) (content.Content, error) {
	decoder := json.NewDecoder(bytes.NewReader(answer))
	decoder.DisallowUnknownFields()

	var answered contentAnswer
	if err := decoder.Decode(&answered); err != nil {
		return content.Content{}, fmt.Errorf("%w: decode content: %w", ErrUnusableAnswer, err)
	}
	if !answered.Declined.isKnown() {
		return content.Content{}, fmt.Errorf("%w: unknown reason to decline", ErrUnusableAnswer)
	}
	if !answered.Declined.isText() {
		return content.Content{}, &DeclinedError{Reason: answered.Declined}
	}
	return answered.Content, nil
}

func (c *ContentComposer) review(
	ctx context.Context, task Task, written content.Content, samples []content.Recipient,
) (ContentDraft, error) {
	longest, err := LongestValuesFor(ctx, c.store, task.Rule, written)
	if err != nil {
		return ContentDraft{}, err
	}
	promised := task.promises()
	draft := ContentDraft{
		Content:  written,
		Sizes:    map[string]FieldSize{},
		SMSSize:  measureSMS(written.SMS, samples, longest),
		Problems: []validation.Problem{},
		// The web application needs a list, even an empty one.
		Warnings: append([]validation.Problem{}, slices.Concat(
			findInventedDiscounts(promised, written), findInventedLinks(promised, written, c.trusted),
			findSimilarSubject(task.Alternative, written),
		)...),
		Previews: preview(written, samples),
	}
	for _, field := range written.Fields() {
		draft.Sizes[field.Name] = FieldSize{Length: content.Length(field.Text, longest), Limit: field.Limit}
	}
	var invalid *validation.Error
	if errors.As(written.Validate(longest, c.trusted), &invalid) {
		draft.Problems = invalid.Problems
	}
	return draft, nil
}

// measureSMS looks at people who will really get the text. A single letter of a
// customer outside the audience could change the encoding, and the price.
func measureSMS(sms string, samples []content.Recipient, longest content.Recipient) content.SMSSize {
	if len(samples) == 0 {
		return content.MeasureSMS(content.Render(sms, longest))
	}
	var largest content.SMSSize
	for _, customer := range samples {
		if size := content.MeasureSMS(content.Render(sms, customer)); size.Parts > largest.Parts {
			largest = size
		}
	}
	return largest
}

func preview(written content.Content, samples []content.Recipient) []Preview {
	previews := make([]Preview, 0, len(samples))
	for _, customer := range samples {
		previews = append(previews, Preview{
			FirstName: customer.FirstName,
			LastName:  customer.LastName,
			City:      customer.City,
			Content:   written.For(customer),
		})
	}
	return previews
}
