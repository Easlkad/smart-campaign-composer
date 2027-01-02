package campaign

import (
	"context"
	"errors"
	"slices"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

var (
	ErrProposalNotFound    = errors.New("the proposal does not exist or is too old")
	ErrTooManyInstructions = errors.New("the campaign already has as many instructions as possible")
)

// EditRequest asks for proposals. They are made from the saved campaign.
type EditRequest struct {
	Version     int            `json:"version"`
	Instruction string         `json:"instruction"`
	Scope       *compose.Scope `json:"scope"`
}

// Instructed is what the history keeps about an accepted proposal.
type Instructed struct {
	Instruction string         `json:"instruction"`
	Scope       *compose.Scope `json:"scope"`
	// Unfulfilled quotes the parts that were not carried out.
	Unfulfilled []string `json:"unfulfilled"`
}

// StoredProposal is what accepting needs. Nobody can change it in between.
type StoredProposal struct {
	// Version is the one of the campaign that the proposal was made from.
	Version int
	After   Snapshot
	Instructed
}

// Proposal is a whole draft that somebody may accept, and what it changes.
type Proposal struct {
	// ID is nil when nothing would change.
	ID *string `json:"proposal_id"`
	// Alternative counts from 1.
	Alternative int            `json:"alternative"`
	Version     int            `json:"version"`
	Scope       *compose.Scope `json:"scope"`
	Instruction string         `json:"instruction"`
	Draft       Draft          `json:"draft"`
	Unsupported []segment.Gap  `json:"unsupported"`
	Changes     Changes        `json:"changes"`
	Audience    AudienceChange `json:"audience"`
	// Checks reviews every text that was written.
	Checks []compose.EditedText `json:"checks"`
	// Outdated names texts that were written for another audience, like "tr.a".
	Outdated    []string              `json:"outdated"`
	Fulfilled   []string              `json:"fulfilled"`
	Unfulfilled []compose.Unfulfilled `json:"unfulfilled"`
}

// AudienceChange also tells who comes and goes, because the same number may be
// other people.
type AudienceChange struct {
	Before segment.Audience `json:"before"`
	After  segment.Audience `json:"after"`
	Joined segment.Reach    `json:"joined"`
	Left   segment.Reach    `json:"left"`
}

// EditEvents receives what happens before the proposals are ready.
type EditEvents struct {
	OnPlan     func(compose.EditPlan) error
	OnProgress func(compose.EditProgress) error
}

// ProposalStore keeps proposals for a while.
type ProposalStore interface {
	Get(ctx context.Context, id string) (Campaign, error)
	// SaveProposals returns the IDs in the same order.
	SaveProposals(ctx context.Context, campaignID string, by account.UserID, proposals []StoredProposal) ([]string, error)
}

type EditPlanner interface {
	Plan(ctx context.Context, task compose.EditTask) (compose.EditPlan, error)
}

type EditWriter interface {
	Write(ctx context.Context, task compose.EditTask, plan compose.EditPlan, onProgress func(compose.EditProgress) error) ([][]compose.EditedText, error)
}

type AudienceComparer interface {
	Count(ctx context.Context, rule segment.Rule, mainLanguage string, chosen []string) (segment.Audience, error)
	// Compare counts who joins and who leaves.
	Compare(ctx context.Context, before, after segment.Rule) (joined, left segment.Reach, err error)
}

// Editor turns what a person wants into proposals. It never changes a campaign.
type Editor struct {
	store    ProposalStore
	planner  EditPlanner
	writer   EditWriter
	audience AudienceComparer
}

func NewEditor(store ProposalStore, planner EditPlanner, writer EditWriter, audience AudienceComparer) *Editor {
	return &Editor{store: store, planner: planner, writer: writer, audience: audience}
}

// Propose returns one proposal, or one for each alternative.
func (e *Editor) Propose(ctx context.Context, id string, by account.UserID, request EditRequest, events EditEvents) ([]Proposal, error) {
	saved, err := e.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := saved.checkEditable(request.Version); err != nil {
		return nil, err
	}
	if len(saved.Instructions) >= compose.MaxInstructions {
		return nil, ErrTooManyInstructions // Before anything is paid for.
	}
	task := newEditTask(saved, request)
	plan, err := e.planner.Plan(ctx, task)
	if err != nil {
		return nil, err
	}
	if len(saved.Instructions)+len(plan.Kept) > compose.MaxInstructions {
		return nil, ErrTooManyInstructions
	}
	if err := events.OnPlan(plan); err != nil {
		return nil, err
	}
	audience, err := e.compareAudiences(ctx, saved, plan)
	if err != nil {
		return nil, err
	}
	written, err := e.writer.Write(ctx, task, plan, events.OnProgress)
	if err != nil {
		return nil, err
	}

	proposals := make([]Proposal, 0, len(written))
	for i, texts := range written {
		proposal := propose(saved, plan, texts)
		proposal.Alternative, proposal.Audience = i+1, audience
		proposal.Instruction, proposal.Scope = request.Instruction, request.Scope
		proposals = append(proposals, proposal)
	}
	return proposals, e.save(ctx, saved.ID, by, proposals)
}

func (c Campaign) checkEditable(version int) error {
	switch {
	case c.ApprovedAt != nil:
		return ErrAlreadyApproved
	case c.Declined != "":
		return &compose.DeclinedError{Reason: c.Declined}
	case c.Version != version:
		return ErrVersionConflict
	default:
		return nil
	}
}

func newEditTask(saved Campaign, request EditRequest) compose.EditTask {
	task := compose.EditTask{
		Instruction: request.Instruction, Scope: request.Scope, Brief: saved.Brief, Rule: saved.Rule,
		MainLanguage: saved.Language, Languages: saved.Languages, AngleB: saved.AngleB, Instructions: saved.Instructions,
	}
	for _, text := range saved.Texts {
		task.Texts = append(task.Texts, compose.EditText{Language: text.Language, Variant: text.Variant, Content: text.Content})
	}
	return task
}

func (e *Editor) compareAudiences(ctx context.Context, saved Campaign, plan compose.EditPlan) (AudienceChange, error) {
	var change AudienceChange
	var err error
	if change.Before, err = e.audience.Count(ctx, saved.Rule, saved.Language, saved.Languages); err != nil {
		return change, err
	}
	isSameRule := plan.Rule.Equal(saved.Rule)
	if isSameRule && slices.Equal(plan.Languages, saved.Languages) {
		change.After = change.Before // Counting a large audience takes long.
		return change, nil
	}
	// The languages also decide who is written to in which one.
	if change.After, err = e.audience.Count(ctx, plan.Rule, saved.Language, plan.Languages); err != nil {
		return change, err
	}
	if !isSameRule {
		change.Joined, change.Left, err = e.audience.Compare(ctx, saved.Rule, plan.Rule)
	}
	return change, err
}

// propose puts the written texts into the draft. All others stay as they are.
func propose(saved Campaign, plan compose.EditPlan, written []compose.EditedText) Proposal {
	after := saved.Snapshot()
	after.Rule, after.Languages = plan.Rule, plan.Languages
	after.Texts = slices.Clone(saved.Texts)
	if !plan.Rule.Equal(saved.Rule) {
		after.Unsupported = segment.UncheckGaps(after.Unsupported)
	}
	before := saved.textsByKey()
	for i, text := range written {
		after.replaceText(text, plan.Texts[i], before)
	}
	after.rememberOrigins(saved.Draft)
	after.recheckTextsB(before)

	done := reviewWishes(before, plan, written)
	after.Instructions = append(slices.Clone(saved.Instructions), done.kept...)
	outdated := Campaign{Draft: after.Draft}.findOutdatedTexts()
	checks := slices.Clone(written)
	for i, text := range checks {
		checks[i].Draft.Outdated = slices.Contains(outdated, text.Language+"."+string(text.Variant))
	}
	return Proposal{
		Version: saved.Version, Draft: after.Draft, Unsupported: append([]segment.Gap{}, after.Unsupported...),
		Changes: Compare(saved.Snapshot(), after), Checks: append([]compose.EditedText{}, checks...),
		Outdated: append([]string{}, outdated...), Fulfilled: done.fulfilled, Unfulfilled: done.unfulfilled,
	}
}

// replaceText keeps the audience that the source was written for: making a text
// shorter or translating it does not make it fit another one.
func (d *Draft) replaceText(written compose.EditedText, planned compose.PlannedText, saved map[textKey]Text) {
	place := slices.IndexFunc(d.Texts, func(text Text) bool { return text.Language == written.Language && text.Variant == written.Variant })
	if place < 0 {
		place = len(d.Texts)
		d.Texts = append(d.Texts, Text{Language: written.Language, Variant: written.Variant})
	}
	text := &d.Texts[place]
	text.Content = written.Draft.Content
	if planned.TranslatedFrom == nil {
		return
	}
	source := saved[textKey{*planned.TranslatedFrom, written.Variant}]
	if len(planned.Fields) == len(compose.TextFields) {
		// Nothing of the old text is left, also not what was edited by hand.
		text.WrittenFor, text.Edited, text.Recheck = source.WrittenFor, false, source.Recheck
		return
	}
	// A text of two parts is as old as the older one.
	text.Recheck = text.Recheck || source.Recheck
	if source.WrittenFor != nil && !source.WrittenFor.Equal(d.Rule) {
		text.WrittenFor = source.WrittenFor
	}
}

// recheckTextsB marks a text B that somebody has edited by hand when only text A
// beside it has changed, like rewriting A alone does.
func (d *Draft) recheckTextsB(before map[textKey]Text) {
	now := Draft{Rule: d.Rule, Texts: d.Texts}.textsByKey()
	isChanged := func(language string, variant content.Variant) bool {
		key := textKey{language, variant}
		return before[key].Content != now[key].Content
	}
	for i, text := range d.Texts {
		if text.Variant == content.B && text.Edited && isChanged(text.Language, content.A) && !isChanged(text.Language, content.B) {
			d.Texts[i].Recheck = true
		}
	}
}

type reviewedWishes struct {
	fulfilled   []string
	unfulfilled []compose.Unfulfilled
	kept        []compose.Instruction
}

// reviewWishes does not believe that a wish was followed when none of its texts
// is different.
func reviewWishes(before map[textKey]Text, plan compose.EditPlan, written []compose.EditedText) reviewedWishes {
	changed := map[string]bool{}
	for i, planned := range plan.Texts {
		if before[textKey{planned.Language, planned.Variant}].Content == written[i].Draft.Content {
			continue
		}
		for _, wish := range planned.Wishes {
			changed[wish.Text] = true
		}
	}
	isIgnored := func(instruction compose.Instruction) bool { return !changed[instruction.Text] }
	done := reviewedWishes{fulfilled: []string{}, unfulfilled: append([]compose.Unfulfilled{}, plan.Unfulfilled...)}
	for _, quote := range plan.Fulfilled {
		if slices.ContainsFunc(plan.Kept, func(kept compose.Instruction) bool { return kept.Text == quote && isIgnored(kept) }) {
			done.unfulfilled = append(done.unfulfilled, compose.Unfulfilled{Quote: quote, Reason: compose.NoChange})
			continue
		}
		done.fulfilled = append(done.fulfilled, quote)
	}
	done.kept = slices.DeleteFunc(slices.Clone(plan.Kept), isIgnored)
	return done
}

// save gives an ID to every proposal that changes something.
func (e *Editor) save(ctx context.Context, campaignID string, by account.UserID, proposals []Proposal) error {
	var stored []StoredProposal
	var places []int
	for i, proposal := range proposals {
		if proposal.Changes.none() {
			continue
		}
		unfulfilled := []string{}
		for _, part := range proposal.Unfulfilled {
			unfulfilled = append(unfulfilled, part.Quote)
		}
		places = append(places, i)
		stored = append(stored, StoredProposal{
			Version: proposal.Version, After: Snapshot{Draft: proposal.Draft, Unsupported: proposal.Unsupported},
			Instructed: Instructed{Instruction: proposal.Instruction, Scope: proposal.Scope, Unfulfilled: unfulfilled},
		})
	}
	if len(stored) == 0 {
		return nil
	}
	ids, err := e.store.SaveProposals(ctx, campaignID, by, stored)
	if err != nil {
		return err
	}
	for i, id := range ids {
		proposals[places[i]].ID = &id
	}
	return nil
}

func (c Changes) none() bool {
	return !c.Rule && !c.AngleB && !c.Languages && !c.Instructions && len(c.Texts) == 0
}

// AcceptProposal saves the whole proposal as a new version. What is valid may
// have changed since, so it is checked like an old version.
func (s *Service) AcceptProposal(ctx context.Context, id string, by account.UserID, proposalID string, known KnownRequest) (Campaign, error) {
	saved, err := s.store.Get(ctx, id)
	if err != nil {
		return Campaign{}, err
	}
	proposal, err := s.store.Proposal(ctx, id, proposalID)
	if err != nil {
		return Campaign{}, err
	}
	if err := saved.checkEditable(proposal.Version); err != nil {
		return Campaign{}, err
	}
	if err := s.checkRule(ctx, proposal.After.Rule); err != nil {
		return Campaign{}, err
	}
	if err := s.checkOldLanguages(saved.Language, proposal.After.Languages, saved.Languages); err != nil {
		return Campaign{}, err
	}
	if err := checkTexts(proposal.After.Draft); err != nil {
		return Campaign{}, err
	}
	return s.store.Update(ctx, id, by, Edit{Before: saved, After: proposal.After, Instructed: &proposal.Instructed, KnownRequest: known})
}
