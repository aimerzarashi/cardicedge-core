package npcdeck

import (
	"cmp"
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// 変えても同じになる操作（同じ枚数・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

func DecideNPCDeckRegister(state NPCDeckState, cmd NPCDeckRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredNPCDeck)
	if !ok {
		return nil, ErrInvalidNPCDeckState
	}
	event := &NPCDeckRegisteredEvent{
		EventMeta: domain.NewEventMeta(now), NPCDeckID: s.ID, PublicID: cmd.PublicID, RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。合計がちょうど決まりの枚数かは、
// 使うもの・選ぶものを決めるときに、その場のルールで確かめる。2026-12-11 オーナー。core#223）
func DecideNPCDeckSetCardCounts(state NPCDeckState, cmd NPCDeckSetCardCountsCommand, now time.Time) ([]domain.Event, error) {
	deck, ok := state.(NPCDeck)
	if !ok {
		return nil, ErrInvalidNPCDeckState
	}
	changes, err := cardCountChanges(deck, cmd.Set, cmd.Remove)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	total := deck.TotalCount()
	for _, change := range changes {
		total += change.Delta
	}
	if total > cmd.MatchSpec.TotalCardCount.Int() {
		return nil, ErrTotalCountTooLarge
	}
	event := &NPCDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(now), NPCDeckID: deck.ID, Changes: changes, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 公開・使用不可はカードの構成を見ない（card.DecideCardPublish と同じ）
func DecideNPCDeckPublish(state NPCDeckState, cmd NPCDeckPublishCommand, now time.Time) ([]domain.Event, error) {
	deck, ok := state.(NPCDeckLifecycle)
	if !ok {
		return nil, ErrInvalidNPCDeckState
	}
	_, changed, err := deck.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCDeckPublishedEvent{EventMeta: domain.NewEventMeta(now), NPCDeckID: deck.ID, PublishedByOperatorID: cmd.PublishedByOperatorID}
	return []domain.Event{event}, nil
}

func DecideNPCDeckRetire(state NPCDeckState, cmd NPCDeckRetireCommand, now time.Time) ([]domain.Event, error) {
	deck, ok := state.(NPCDeckLifecycle)
	if !ok {
		return nil, ErrInvalidNPCDeckState
	}
	_, changed, err := deck.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCDeckRetiredEvent{EventMeta: domain.NewEventMeta(now), NPCDeckID: deck.ID, RetiredByOperatorID: cmd.RetiredByOperatorID}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものは NPC のアバターから使われうるため）。削除はすべての面を終えるので、性能・ライフサイクルの状態・
// 名簿（消すデッキの持ち主のタグで読んだもの。名前も手放す）の 3 つを受け取る
func DecideNPCDeckDelete(spec NPCDeckState, lifecycle NPCDeckState, name NPCDeckNameState, cmd NPCDeckDeleteCommand, now time.Time) ([]domain.Event, error) {
	deck, ok := spec.(NPCDeck)
	if !ok || !name.Registered {
		return nil, ErrInvalidNPCDeckState
	}
	status, ok := lifecycle.(NPCDeckLifecycle)
	if !ok {
		return nil, ErrInvalidNPCDeckState
	}
	if status.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &NPCDeckDeletedEvent{EventMeta: domain.NewEventMeta(now), NPCDeckID: deck.ID, Name: name.Current, DeletedByOperatorID: cmd.DeletedByOperatorID}
	return []domain.Event{event}, nil
}

// map の順は決まらないため、カードの ID の順に並べる（同じ操作から同じイベントを作るため）
func cardCountChanges(deck NPCDeck, set map[card.ID]card.DeckQuantity, remove []card.ID) ([]NPCDeckCardCountChange, error) {
	var changes []NPCDeckCardCountChange
	for cardID, quantity := range set {
		if delta := quantity.Int() - deck.Cards[cardID].Int(); delta != 0 {
			changes = append(changes, NPCDeckCardCountChange{CardID: cardID, Delta: delta})
		}
	}
	for _, cardID := range remove {
		if _, ok := set[cardID]; ok {
			return nil, ErrCardConflict
		}
		if current := deck.Cards[cardID].Int(); current != 0 {
			changes = append(changes, NPCDeckCardCountChange{CardID: cardID, Delta: -current})
		}
	}
	slices.SortFunc(changes, func(a, b NPCDeckCardCountChange) int { return cmp.Compare(a.CardID, b.CardID) })
	// 同じカードを 2 回外す指定は 1 回にする（差分を重ねて、持っている枚数より多く引かないため）
	return slices.CompactFunc(changes, func(a, b NPCDeckCardCountChange) bool { return a.CardID == b.CardID }), nil
}
