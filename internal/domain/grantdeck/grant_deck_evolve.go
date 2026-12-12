package grantdeck

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// 性能のタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveGrantDeck(initial GrantDeckState, events []domain.RecordedEvent) (GrantDeckState, error) {
	return evolve(initial, events, grantDeckSpecTagType, evolveGrantDeck)
}

// EvolveGrantDeck と同じ形で、ライフサイクルの状態のタグを持つイベントだけを当てる
func EvolveGrantDeckLifecycle(initial GrantDeckState, events []domain.RecordedEvent) (GrantDeckState, error) {
	return evolve(initial, events, grantDeckLifecycleTagType, evolveGrantDeckLifecycle)
}

func evolve(
	initial GrantDeckState, events []domain.RecordedEvent, tagType domain.TagType, apply func(GrantDeckState, domain.Event) (GrantDeckState, error),
) (GrantDeckState, error) {
	state := initial
	versions := initial.GetVersions()
	position := positionOf(initial)
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, tagType) {
			continue
		}
		next, err := apply(state, recorded.Event)
		if err != nil {
			return nil, err
		}
		state = next
		versions = versions.Refresh(recorded.Tags)
		position = recorded.Position
	}
	switch s := state.(type) {
	case UnregisteredGrantDeck:
		s.Versions = versions
		return s, nil
	case GrantDeck:
		s.Versions, s.Position = versions, position
		return s, nil
	case GrantDeckLifecycle:
		s.Versions, s.Position = versions, position
		return s, nil
	case DeletedGrantDeck:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidGrantDeckState
	}
}

func positionOf(state GrantDeckState) int64 {
	switch s := state.(type) {
	case GrantDeck:
		return s.Position
	case GrantDeckLifecycle:
		return s.Position
	case DeletedGrantDeck:
		return s.Position
	default:
		return 0
	}
}

func evolveGrantDeck(state GrantDeckState, event domain.Event) (GrantDeckState, error) {
	switch e := event.(type) {
	case *GrantDeckRegisteredEvent:
		if _, ok := state.(UnregisteredGrantDeck); !ok {
			return nil, ErrInvalidGrantDeckState
		}
		return GrantDeck{ID: e.GrantDeckID, PublicID: e.PublicID, Cards: map[card.ID]card.DeckQuantity{}}, nil
	case *GrantDeckCardCountsChangedEvent:
		deck, ok := state.(GrantDeck)
		if !ok {
			return nil, ErrInvalidGrantDeckState
		}
		cards := maps.Clone(deck.Cards)
		for _, change := range e.Changes {
			next, remains, err := cards[change.CardID].Add(change.Delta)
			if err != nil {
				return nil, err
			}
			if remains {
				cards[change.CardID] = next
			} else {
				delete(cards, change.CardID)
			}
		}
		deck.Cards = cards
		return deck, nil
	case *GrantDeckDeletedEvent:
		deck, ok := state.(GrantDeck)
		if !ok {
			return nil, ErrInvalidGrantDeckState
		}
		return DeletedGrantDeck{ID: deck.ID}, nil
	default:
		return nil, ErrInvalidGrantDeckState
	}
}

func evolveGrantDeckLifecycle(state GrantDeckState, event domain.Event) (GrantDeckState, error) {
	switch e := event.(type) {
	case *GrantDeckRegisteredEvent:
		if _, ok := state.(UnregisteredGrantDeck); !ok {
			return nil, ErrInvalidGrantDeckState
		}
		return GrantDeckLifecycle{ID: e.GrantDeckID, Status: StatusDraft}, nil
	case *GrantDeckPublishedEvent:
		deck, ok := state.(GrantDeckLifecycle)
		if !ok {
			return nil, ErrInvalidGrantDeckState
		}
		status, _, err := deck.Status.Publish()
		if err != nil {
			return nil, err
		}
		deck.Status = status
		return deck, nil
	case *GrantDeckRetiredEvent:
		deck, ok := state.(GrantDeckLifecycle)
		if !ok {
			return nil, ErrInvalidGrantDeckState
		}
		status, _, err := deck.Status.Retire()
		if err != nil {
			return nil, err
		}
		deck.Status = status
		return deck, nil
	case *GrantDeckDeletedEvent:
		deck, ok := state.(GrantDeckLifecycle)
		if !ok {
			return nil, ErrInvalidGrantDeckState
		}
		return DeletedGrantDeck{ID: deck.ID}, nil
	default:
		return nil, ErrInvalidGrantDeckState
	}
}
