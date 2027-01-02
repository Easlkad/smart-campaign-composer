package campaign

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// Store keeps campaigns. Its changes are atomic, also when several requests
// arrive at the same time.
type Store interface {
	Create(ctx context.Context, by account.UserID, origin Origin, draft Draft) (Campaign, error)
	Get(ctx context.Context, id string) (Campaign, error)
	// List returns the newest campaigns first.
	List(ctx context.Context, limit int) ([]Summary, error)
	// CountVariants divides the recipients. Before the approval these are the
	// customers whom the rule selects now, afterwards those with a message.
	CountVariants(ctx context.Context, campaign Campaign) (VariantCounts, error)
	// Update fails with ErrVersionConflict or ErrAlreadyApproved when the
	// campaign is no longer the draft that the caller has read.
	Update(ctx context.Context, id string, version int, draft Draft, unsupported []segment.Gap) (Campaign, error)
	// Approve freezes the campaign and queues its messages. Approving the
	// same version for the same time again changes nothing and returns the
	// campaign, with the person who has approved it first.
	Approve(ctx context.Context, id string, by account.UserID, approval Approval) (Campaign, error)
	// Decline closes a draft for good. It changes nothing when the campaign is
	// approved or was declined before.
	Decline(ctx context.Context, id string, reason compose.DeclineReason) error
	// Stop ends an approved campaign for good, also before its first message.
	// Stopping it again changes nothing. A draft fails with ErrNotApproved.
	Stop(ctx context.Context, id string, by account.UserID) (Campaign, error)
}

// Audience knows the customers.
type Audience interface {
	compose.VocabularySource
	compose.LongestValuesSource
	CountAudience(ctx context.Context, rule segment.Rule) (segment.Audience, error)
}

// listLength is enough to find recent work again. There is no paging.
const listLength = 50

type Service struct {
	store    Store
	audience Audience
	// trusted are the sites that a text may link to.
	trusted content.Sites
}

func NewService(store Store, audience Audience, trusted content.Sites) *Service {
	return &Service{store: store, audience: audience, trusted: trusted}
}

// Create saves a draft. Its content may still have problems, which only
// matter at the approval.
func (s *Service) Create(ctx context.Context, by account.UserID, origin Origin, draft Draft) (Campaign, error) {
	brief, err := compose.CleanBrief(origin.Brief)
	if err != nil {
		return Campaign{}, err
	}
	origin.Brief = brief
	if err := checkTexts(origin.Language, draft); err != nil {
		return Campaign{}, err
	}
	if err := s.checkRule(ctx, draft.Rule); err != nil {
		return Campaign{}, err
	}
	// The browser sends the gaps back, so they are checked like the rule.
	if origin.Unsupported, err = segment.ResolveGaps(origin.Unsupported, draft.Rule, origin.Brief); err != nil {
		return Campaign{}, err
	}
	return s.store.Create(ctx, by, origin, draft)
}

func (s *Service) Get(ctx context.Context, id string) (Campaign, error) {
	return s.store.Get(ctx, id)
}

// CountVariants tells how many customers each text of an A/B test reaches.
func (s *Service) CountVariants(ctx context.Context, id string) (VariantCounts, error) {
	saved, err := s.store.Get(ctx, id)
	if err != nil {
		return VariantCounts{}, err
	}
	return s.store.CountVariants(ctx, saved)
}

func (s *Service) List(ctx context.Context) ([]Summary, error) {
	return s.store.List(ctx, listLength)
}

func (s *Service) Update(ctx context.Context, id string, version int, draft Draft) (Campaign, error) {
	if err := s.checkRule(ctx, draft.Rule); err != nil {
		return Campaign{}, err
	}
	saved, err := s.store.Get(ctx, id)
	if err != nil {
		return Campaign{}, err
	}
	if err := checkTexts(saved.Language, draft); err != nil {
		return Campaign{}, err
	}
	draft.rememberOrigins(saved.Draft)
	unsupported := saved.Unsupported
	if !reflect.DeepEqual(draft.Rule, saved.Rule) {
		unsupported = segment.UncheckGaps(unsupported)
	}
	// The store refuses the update when the campaign has changed since Get.
	return s.store.Update(ctx, id, version, draft, unsupported)
}

// Approve accepts exactly the version that the marketer has seen. When the
// rule misses a part of the brief, the marketer must have accepted that.
func (s *Service) Approve(ctx context.Context, id string, by account.UserID, approval Approval) (Campaign, error) {
	saved, err := s.store.Get(ctx, id)
	if err != nil {
		return Campaign{}, err
	}
	if saved.Version != approval.Version {
		return Campaign{}, ErrVersionConflict
	}
	if saved.ApprovedAt != nil {
		return saved, saved.ConfirmApproval(approval)
	}
	if saved.Declined != "" {
		return Campaign{}, &compose.DeclinedError{Reason: saved.Declined}
	}
	if err := approval.checkSchedule(time.Now()); err != nil {
		return Campaign{}, err
	}

	if segment.SelectsEveryoneByAccident(saved.Rule, saved.Unsupported) {
		return Campaign{}, ErrUnclearSegment
	}
	if len(saved.Unsupported) > 0 && !approval.GapsAccepted {
		return Campaign{}, ErrGapsNotAccepted
	}
	if saved.Rule.SelectsEveryone() && !approval.EveryoneAccepted {
		return Campaign{}, ErrEveryoneNotAccepted
	}
	if len(saved.Rule.AnyOf) > 0 && !approval.GroupsAccepted {
		return Campaign{}, ErrGroupsNotAccepted
	}

	audience, err := s.audience.CountAudience(ctx, saved.Rule)
	if err != nil {
		return Campaign{}, err
	}
	if missing := saved.findMissingTexts(audience, approval.FallbacksAccepted); len(missing) > 0 {
		return Campaign{}, &MissingTextsError{Languages: missing}
	}
	if missing := saved.findMissingVariants(); len(missing) > 0 {
		return Campaign{}, &MissingVariantError{Languages: missing}
	}
	if outdated := saved.findOutdatedTexts(); len(outdated) > 0 {
		return Campaign{}, &OutdatedTextsError{Texts: outdated}
	}
	longest, err := compose.LongestValuesFor(ctx, s.audience, saved.Rule, saved.contents()...)
	if err != nil {
		return Campaign{}, err
	}
	if err := validateTexts(saved.Texts, longest, s.trusted); err != nil {
		return Campaign{}, fmt.Errorf("%w: %w", ErrInvalidContent, err)
	}
	return s.store.Approve(ctx, id, by, approval)
}

// Decline remembers that the model has refused a text, whatever becomes of the
// page that asked for it.
func (s *Service) Decline(ctx context.Context, id string, reason compose.DeclineReason) error {
	return s.store.Decline(ctx, id, reason)
}

// Stop needs no version: an approved campaign does not change anymore.
func (s *Service) Stop(ctx context.Context, id string, by account.UserID) (Campaign, error) {
	return s.store.Stop(ctx, id, by)
}

func (s *Service) checkRule(ctx context.Context, rule segment.Rule) error {
	vocabulary, err := s.audience.Vocabulary(ctx)
	if err != nil {
		return err
	}
	return rule.Validate(vocabulary)
}
