package presetdeck

import (
	"maps"
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開した時点の姿（Snapshot）を出す。中身が前と同じでも出す（公開は何度もする操作で、変わったかはここで見ない。core#231）
// 参照先のタグは読む前に要るので、カードの ID は呼ぶ側が先に読んで入れる（読んだ後に構成が変わっていれば Decide が断る）
type PublishCommand struct {
	PresetDeckID ID
	// 入っているカード（ID の順）
	CardIDs []card.ID
	// 枚数の決まりを読むルール（今選ばれているルール）
	GameRuleID            gamerule.ID
	PublishedByOperatorID operator.ID
}

// 公開する中身のタグは、画面が見た後に変わっていれば断る。公開のタグを revision と比べないのは、公開しただけで画面を古くしないため
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.PresetDeckID),
		AvailabilityTag(c.PresetDeckID),
		NameOwnerTag(c.PresetDeckID),
		SpecTag(c.PresetDeckID),
	}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	tags := []domain.Tag{PublicationTag(c.PresetDeckID), gamerule.MatchSpecTag(c.GameRuleID)}
	for _, cardID := range c.CardIDs {
		tags = append(tags, card.PublishReferenceTags(cardID)...)
	}
	return tags
}

type PublishState struct {
	Lifecycle      Lifecycle
	Availability   master.Availability
	Name           Name
	Cards          map[card.ID]card.DeckQuantity
	MatchSpec      gamerule.MatchSpec
	CardReferences map[card.ID]master.PublishReference
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.PresetDeckID, events)
	if err != nil {
		return PublishState{}, err
	}
	availability, availabilityErr := EvolveAvailability(c.PresetDeckID, events)
	if availabilityErr != nil {
		return PublishState{}, availabilityErr
	}
	name, nameErr := EvolveCurrentName(c.PresetDeckID, events)
	if nameErr != nil {
		return PublishState{}, nameErr
	}
	cards, cardsErr := EvolveCards(c.PresetDeckID, events)
	if cardsErr != nil {
		return PublishState{}, cardsErr
	}
	matchSpec, matchSpecErr := gamerule.EvolveMatchSpec(c.GameRuleID, events)
	if matchSpecErr != nil {
		return PublishState{}, matchSpecErr
	}
	cardReferences := make(map[card.ID]master.PublishReference, len(c.CardIDs))
	for _, cardID := range c.CardIDs {
		reference, referenceErr := card.EvolvePublishReference(cardID, events)
		if referenceErr != nil {
			return PublishState{}, referenceErr
		}
		cardReferences[cardID] = reference
	}
	return PublishState{
		Lifecycle: lifecycle, Availability: availability, Name: name,
		Cards: cards, MatchSpec: matchSpec, CardReferences: cardReferences,
	}, nil
}

// 使用不可なら中身を確かめない（card.PublishCommand と同じ）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	cardIDs := slices.Sorted(maps.Keys(state.Cards))
	if !slices.Equal(cardIDs, c.CardIDs) {
		return nil, domain.ErrRevisionConflict
	}
	if state.Availability == master.AvailabilityAvailable {
		if problems := publishProblems(cardIDs, state); len(problems) > 0 {
			return nil, &NotPublishableError{Problems: problems}
		}
	}
	cards := make([]DeckCard, 0, len(cardIDs))
	for _, cardID := range cardIDs {
		cards = append(cards, DeckCard{CardID: cardID, Quantity: state.Cards[cardID]})
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		PresetDeckID:          c.PresetDeckID,
		Name:                  state.Name,
		Availability:          state.Availability,
		Cards:                 cards,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func publishProblems(cardIDs []card.ID, state PublishState) []PublishProblem {
	total := 0
	var exceeded, unavailable, unpublished []card.ID
	for _, cardID := range cardIDs {
		quantity := state.Cards[cardID].Int()
		total += quantity
		if quantity > state.MatchSpec.MaxCardDuplicates.Int() {
			exceeded = append(exceeded, cardID)
		}
		if !state.CardReferences[cardID].Available {
			unavailable = append(unavailable, cardID)
		}
		if !state.CardReferences[cardID].Published {
			unpublished = append(unpublished, cardID)
		}
	}
	var problems []PublishProblem
	if required := state.MatchSpec.TotalCardCount.Int(); total != required {
		problems = append(problems, TotalCardCountMismatched{TotalCount: total, RequiredCount: required})
	}
	if len(exceeded) > 0 {
		problems = append(problems, CardDuplicatesExceeded{
			CardIDs: exceeded, MaxCount: state.MatchSpec.MaxCardDuplicates.Int(),
		})
	}
	if len(unavailable) > 0 {
		problems = append(problems, CardsUnavailable{CardIDs: unavailable})
	}
	if len(unpublished) > 0 {
		problems = append(problems, CardsUnpublished{CardIDs: unpublished})
	}
	return problems
}
