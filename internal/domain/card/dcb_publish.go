package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開した時点の姿（Snapshot）を出す。中身が前と同じでも出す（公開は何度もする操作で、変わったかはここで見ない。core#231）
type PublishCommand struct {
	CardID                ID
	PublishedByOperatorID operator.ID
}

// 公開する中身のタグは、画面が見た後に変わっていれば断る。公開のタグを revision と比べないのは、公開しただけで画面を古くしないため
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.CardID),
		AvailabilityTag(c.CardID),
		NameOwnerTag(c.CardID),
		SpecTag(c.CardID),
	}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag(c.CardID)}
}

type PublishState struct {
	Lifecycle    Lifecycle
	Availability master.Availability
	Name         Name
	Cost         Cost
	Rarity       Rarity
	Spec         Spec
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return PublishState{}, err
	}
	availability, availabilityErr := EvolveAvailability(c.CardID, events)
	if availabilityErr != nil {
		return PublishState{}, availabilityErr
	}
	name, nameErr := EvolveCurrentName(c.CardID, events)
	if nameErr != nil {
		return PublishState{}, nameErr
	}
	current, specErr := evolveSpec(c.CardID, events)
	return PublishState{
		Lifecycle: lifecycle, Availability: availability, Name: name,
		Cost: current.cost, Rarity: current.rarity, Spec: current.spec,
	}, specErr
}

// 使用不可なら中身を確かめない（game で使われないため。確かめるものが要るかは、おいおい見直す。2026-12-19 オーナー。core#231）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	switch spec := state.Spec.(type) {
	case CreatureSpec:
		return []domain.Event{&CreaturePublishedEvent{
			EventMeta:             domain.NewEventMeta(now),
			CardID:                c.CardID,
			Name:                  state.Name,
			Availability:          state.Availability,
			Cost:                  state.Cost,
			Rarity:                state.Rarity,
			Elements:              spec.Elements,
			Attack:                spec.Attack,
			HitPoints:             spec.HitPoints,
			ItemRestrictions:      spec.ItemRestrictions,
			PlacementRestrictions: spec.PlacementRestrictions,
			Effects:               spec.Effects,
			PublishedByOperatorID: c.PublishedByOperatorID,
		}}, nil
	case ItemSpec:
		return []domain.Event{&ItemPublishedEvent{
			EventMeta:             domain.NewEventMeta(now),
			CardID:                c.CardID,
			Name:                  state.Name,
			Availability:          state.Availability,
			Cost:                  state.Cost,
			Rarity:                state.Rarity,
			Category:              spec.Category,
			Effects:               spec.Effects,
			PublishedByOperatorID: c.PublishedByOperatorID,
		}}, nil
	case SpellSpec:
		if state.Availability == master.AvailabilityAvailable && spec.Effect.IsNone() {
			return nil, ErrSpellEffectMissing
		}
		return []domain.Event{&SpellPublishedEvent{
			EventMeta:             domain.NewEventMeta(now),
			CardID:                c.CardID,
			Name:                  state.Name,
			Availability:          state.Availability,
			Cost:                  state.Cost,
			Rarity:                state.Rarity,
			Effect:                spec.Effect,
			PublishedByOperatorID: c.PublishedByOperatorID,
		}}, nil
	default:
		return nil, ErrInvalidCardState
	}
}
