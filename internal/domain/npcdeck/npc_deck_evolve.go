package npcdeck

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// 性能のタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveNPCDeck(initial NPCDeckState, events []domain.RecordedEvent) (NPCDeckState, error) {
	return evolve(initial, events, npcDeckSpecTagType, evolveNPCDeck)
}

// EvolveNPCDeck と同じ形で、ライフサイクルの状態のタグを持つイベントだけを当てる
func EvolveNPCDeckLifecycle(initial NPCDeckState, events []domain.RecordedEvent) (NPCDeckState, error) {
	return evolve(initial, events, npcDeckLifecycleTagType, evolveNPCDeckLifecycle)
}

func evolve(
	initial NPCDeckState, events []domain.RecordedEvent, tagType domain.TagType, apply func(NPCDeckState, domain.Event) (NPCDeckState, error),
) (NPCDeckState, error) {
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
	case UnregisteredNPCDeck:
		s.Versions = versions
		return s, nil
	case NPCDeck:
		s.Versions, s.Position = versions, position
		return s, nil
	case NPCDeckLifecycle:
		s.Versions, s.Position = versions, position
		return s, nil
	case DeletedNPCDeck:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidNPCDeckState
	}
}

func positionOf(state NPCDeckState) int64 {
	switch s := state.(type) {
	case NPCDeck:
		return s.Position
	case NPCDeckLifecycle:
		return s.Position
	case DeletedNPCDeck:
		return s.Position
	default:
		return 0
	}
}

func evolveNPCDeck(state NPCDeckState, event domain.Event) (NPCDeckState, error) {
	switch e := event.(type) {
	case *NPCDeckRegisteredEvent:
		if _, ok := state.(UnregisteredNPCDeck); !ok {
			return nil, ErrInvalidNPCDeckState
		}
		return NPCDeck{ID: e.NPCDeckID, PublicID: e.PublicID, Cards: map[card.ID]card.DeckQuantity{}}, nil
	case *NPCDeckCardCountsChangedEvent:
		deck, ok := state.(NPCDeck)
		if !ok {
			return nil, ErrInvalidNPCDeckState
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
	case *NPCDeckDeletedEvent:
		deck, ok := state.(NPCDeck)
		if !ok {
			return nil, ErrInvalidNPCDeckState
		}
		return DeletedNPCDeck{ID: deck.ID}, nil
	default:
		return nil, ErrInvalidNPCDeckState
	}
}

func evolveNPCDeckLifecycle(state NPCDeckState, event domain.Event) (NPCDeckState, error) {
	switch e := event.(type) {
	case *NPCDeckRegisteredEvent:
		if _, ok := state.(UnregisteredNPCDeck); !ok {
			return nil, ErrInvalidNPCDeckState
		}
		return NPCDeckLifecycle{ID: e.NPCDeckID, Status: StatusDraft}, nil
	case *NPCDeckPublishedEvent:
		deck, ok := state.(NPCDeckLifecycle)
		if !ok {
			return nil, ErrInvalidNPCDeckState
		}
		status, _, err := deck.Status.Publish()
		if err != nil {
			return nil, err
		}
		deck.Status = status
		return deck, nil
	case *NPCDeckRetiredEvent:
		deck, ok := state.(NPCDeckLifecycle)
		if !ok {
			return nil, ErrInvalidNPCDeckState
		}
		status, _, err := deck.Status.Retire()
		if err != nil {
			return nil, err
		}
		deck.Status = status
		return deck, nil
	case *NPCDeckDeletedEvent:
		deck, ok := state.(NPCDeckLifecycle)
		if !ok {
			return nil, ErrInvalidNPCDeckState
		}
		return DeletedNPCDeck{ID: deck.ID}, nil
	default:
		return nil, ErrInvalidNPCDeckState
	}
}
