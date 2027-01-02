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
	// Search returns one page, and counts up to countTo matches.
	Search(ctx context.Context, search Search, pageLength, countTo int) (Page, error)
	// Creators lists everybody who has a campaign, by name.
	Creators(ctx context.Context) ([]Person, error)
	// CountVariants divides the recipients. Before the approval these are the
	// customers whom the rule selects now, afterwards those with a message.
	CountVariants(ctx context.Context, campaign Campaign) (VariantCounts, error)
	// Update fails with ErrVersionConflict or ErrAlreadyApproved when the
	// campaign is no longer the draft that the caller has read, and with
	// ErrRequestChanged when it would end a request that nobody has seen.
	Update(ctx context.Context, id string, by account.UserID, edit Edit) (Campaign, error)
	// RequestApproval asks for the approval of this version. Asking again
	// changes nothing and returns the campaign with the first request.
	RequestApproval(ctx context.Context, id string, by account.UserID, version int) (Campaign, error)
	// Approve freezes the campaign and queues its messages. Approving the
	// same version for the same time again changes nothing and returns the
	// campaign, with the person who has approved it first.
	Approve(ctx context.Context, id string, by account.UserID, approval Approval) (Campaign, error)
	// Decline closes a draft for good. It changes nothing when the campaign is
	// approved or was declined before.
	Decline(ctx context.Context, id string, by account.UserID, reason compose.DeclineReason) error
	// Stop ends an approved campaign for good, also before its first message.
	// Stopping it again changes nothing. A draft fails with ErrNotApproved.
	Stop(ctx context.Context, id string, by account.UserID) (Campaign, error)
	// History returns the newest events first. Every change above adds its own.
	History(ctx context.Context, id string, request HistoryRequest, pageLength int) (History, error)
	// Revision fails with ErrRevisionNotFound for a version that was not kept.
	Revision(ctx context.Context, id string, version int) (Revision, error)
	// Proposal fails with ErrProposalNotFound for one that is too old or belongs
	// to another campaign.
	Proposal(ctx context.Context, campaignID, proposalID string) (StoredProposal, error)
}

// Audience knows the customers.
type Audience interface {
	compose.VocabularySource
	compose.LongestValuesSource
	CountAudience(ctx context.Context, rule segment.Rule) (segment.Audience, error)
}

const (
	// listLength is enough to find recent work again. Search finds the rest.
	listLength = 50
	pageLength = 25
	// countTo keeps a search for a common word fast. Nobody reads that far.
	countTo = 1000
)

type Service struct {
	store    Store
	audience Audience
	// trusted are the sites that a text may link to.
	trusted content.Sites
	offered content.Languages
}

func NewService(store Store, audience Audience, trusted content.Sites, offered content.Languages) *Service {
	return &Service{store: store, audience: audience, trusted: trusted, offered: offered}
}

// Create saves a draft. Its content may still have problems, which only
// matter at the approval.
func (s *Service) Create(ctx context.Context, by account.UserID, origin Origin, draft Draft) (Campaign, error) {
	brief, err := compose.CleanBrief(origin.Brief)
	if err != nil {
		return Campaign{}, err
	}
	origin.Brief = brief
	if draft.Languages, err = s.chooseLanguages(origin.Language, draft.Languages, nil); err != nil {
		return Campaign{}, err
	}
	if draft.Instructions, err = keepInstructions(draft.Instructions, nil); err != nil {
		return Campaign{}, err
	}
	if err := checkTexts(draft); err != nil {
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

func (s *Service) Search(ctx context.Context, search Search) (Page, error) {
	return s.store.Search(ctx, search, pageLength, countTo)
}

func (s *Service) Creators(ctx context.Context) ([]Person, error) { return s.store.Creators(ctx) }

// Update ends the known request for approval, unless the draft is the same as
// before.
func (s *Service) Update(ctx context.Context, id string, by account.UserID, version int, known KnownRequest, draft Draft) (Campaign, error) {
	if err := s.checkRule(ctx, draft.Rule); err != nil {
		return Campaign{}, err
	}
	saved, err := s.store.Get(ctx, id)
	if err != nil {
		return Campaign{}, err
	}
	if draft.Languages, err = s.chooseLanguages(saved.Language, draft.Languages, saved.Languages); err != nil {
		return Campaign{}, err
	}
	if draft.Instructions, err = keepInstructions(draft.Instructions, saved.Instructions); err != nil {
		return Campaign{}, err
	}
	if err := checkTexts(draft); err != nil {
		return Campaign{}, err
	}
	draft.rememberOrigins(saved.Draft)
	if saved.ApprovedAt == nil && saved.Version == version && draft.sameAs(saved.Draft) {
		return saved, nil
	}
	unsupported := saved.Unsupported
	if !reflect.DeepEqual(draft.Rule, saved.Rule) {
		unsupported = segment.UncheckGaps(unsupported)
	}
	if saved.ApprovedAt != nil {
		return Campaign{}, ErrAlreadyApproved
	}
	if saved.Version != version {
		return Campaign{}, ErrVersionConflict
	}
	// The store refuses the update when the campaign has changed since Get.
	return s.store.Update(ctx, id, by, Edit{Before: saved, After: Snapshot{Draft: draft, Unsupported: unsupported}, KnownRequest: known})
}

// Restore makes a new version of an old one. What is valid may have changed
// since, so the old draft is checked like a new one.
func (s *Service) Restore(ctx context.Context, id string, by account.UserID, restoration Restoration) (Campaign, error) {
	saved, err := s.store.Get(ctx, id)
	if err != nil {
		return Campaign{}, err
	}
	if saved.ApprovedAt != nil {
		return Campaign{}, ErrAlreadyApproved
	}
	if saved.Version != restoration.Version {
		return Campaign{}, ErrVersionConflict
	}
	old, err := s.store.Revision(ctx, id, restoration.From)
	if err != nil {
		return Campaign{}, err
	}
	if err := s.checkRule(ctx, old.Rule); err != nil {
		return Campaign{}, err
	}
	if err := s.checkOldLanguages(saved.Language, old.Languages, saved.Languages); err != nil {
		return Campaign{}, err
	}
	if err := checkTexts(old.Draft); err != nil {
		return Campaign{}, err
	}
	if old.Draft.sameAs(saved.Draft) {
		return saved, nil
	}
	return s.store.Update(ctx, id, by, Edit{Before: saved, After: old.Snapshot, RestoredFrom: restoration.From, KnownRequest: restoration.Request})
}

func (s *Service) History(ctx context.Context, id string, request HistoryRequest) (History, error) {
	return s.store.History(ctx, id, request, pageLength)
}

func (s *Service) Revision(ctx context.Context, id string, version int) (Revision, error) {
	return s.store.Revision(ctx, id, version)
}

// RequestApproval refuses what nobody could approve. What the rule misses is
// for the approver to accept.
func (s *Service) RequestApproval(ctx context.Context, id string, by account.UserID, version int) (Campaign, error) {
	saved, err := s.store.Get(ctx, id)
	if err != nil {
		return Campaign{}, err
	}
	if saved.Version != version {
		return Campaign{}, ErrVersionConflict
	}
	if saved.ApprovedAt != nil {
		return Campaign{}, ErrAlreadyApproved
	}
	if err := saved.checkPurpose(); err != nil {
		return Campaign{}, err
	}
	if len(saved.UnpairedLanguages()) > 0 { // Counting a large audience takes long.
		audience, err := s.audience.CountAudience(ctx, saved.Rule)
		if err != nil {
			return Campaign{}, err
		}
		if missing := saved.findMissingVariants(audience); len(missing) > 0 {
			return Campaign{}, &MissingVariantError{Languages: missing}
		}
	}
	if err := s.checkContent(ctx, saved); err != nil {
		return Campaign{}, err
	}
	return s.store.RequestApproval(ctx, id, by, version)
}

// Approve accepts exactly the version that the approver has seen. When the
// rule misses a part of the brief, the approver must have accepted that.
func (s *Service) Approve(ctx context.Context, id string, by account.User, approval Approval) (Campaign, error) {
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
	if err := saved.checkPurpose(); err != nil {
		return Campaign{}, err
	}
	if !saved.mayBeApprovedBy(by) {
		return Campaign{}, ErrApprovalNotRequested
	}
	if err := approval.checkSchedule(time.Now()); err != nil {
		return Campaign{}, err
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
	if missing := saved.findMissingVariants(audience); len(missing) > 0 {
		return Campaign{}, &MissingVariantError{Languages: missing}
	}
	if err := s.checkContent(ctx, saved); err != nil {
		return Campaign{}, err
	}
	return s.store.Approve(ctx, id, by.ID, approval)
}

// checkPurpose stops campaigns whose brief was refused or not understood.
func (c Campaign) checkPurpose() error {
	if c.Declined != "" {
		return &compose.DeclinedError{Reason: c.Declined}
	}
	if segment.SelectsEveryoneByAccident(c.Rule, c.Unsupported) {
		return ErrUnclearSegment
	}
	return nil
}

func (s *Service) checkContent(ctx context.Context, saved Campaign) error {
	if outdated := saved.findOutdatedTexts(); len(outdated) > 0 {
		return &OutdatedTextsError{Texts: outdated}
	}
	longest, err := compose.LongestValuesFor(ctx, s.audience, saved.Rule, saved.contents()...)
	if err != nil {
		return err
	}
	if err := validateTexts(saved.Texts, longest, s.trusted); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidContent, err)
	}
	return nil
}

// Decline remembers that the model has refused a text, whatever becomes of the
// page that asked for it.
func (s *Service) Decline(ctx context.Context, id string, by account.UserID, reason compose.DeclineReason) error {
	return s.store.Decline(ctx, id, by, reason)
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
