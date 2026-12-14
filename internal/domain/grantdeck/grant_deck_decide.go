package grantdeck

import (
	"cmp"
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// 変えても同じになる操作（同じ枚数・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

// 登録は、配布デッキの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）
func DecideGrantDeckRegister(
	state GrantDeckRegisterState, cmd GrantDeckRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidGrantDeckState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&GrantDeckRegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			GrantDeckID:            cmd.GrantDeckID,
			PublicID:               cmd.PublicID,
			RegisteredByOperatorID: cmd.RegisteredByOperatorID,
		},
		&GrantDeckNameRegisteredEvent{
			EventMeta:   domain.NewEventMeta(now),
			Name:        cmd.Name,
			GrantDeckID: cmd.GrantDeckID,
		},
	}, nil
}

// ライフサイクルの状態によらず変えられ、配布デッキの状態を見ない（状態をほかの情報と依存させないため。合計がちょうど決まりの枚数かは、
// 使うもの・選ぶものを決めるときに、その場のルールで確かめる。2026-12-11 オーナー。core#223）。
// 新しく入れるカード（今入っていないカード）は公開中だけ（2026-12-14 オーナー。core#228）。今入っているカードは、使用不可になっていても
// そのまま残せ、枚数も変えられる（外さずに、ほかのカードだけを変えられるように）
func DecideGrantDeckSetCardCounts(
	state GrantDeckSetCardCountsState, cmd GrantDeckSetCardCountsCommand, now time.Time,
) ([]domain.Event, error) {
	changes, err := cardCountChanges(state.Cards, cmd.Set, cmd.Remove)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	if unavailable := unavailableCards(state, cmd.Set); len(unavailable) > 0 {
		return nil, &CardsUnavailableError{CardIDs: unavailable}
	}
	total := state.TotalCount()
	for _, change := range changes {
		total += change.Delta
	}
	if total > cmd.MatchSpec.TotalCardCount.Int() {
		return nil, ErrTotalCountTooLarge
	}
	event := &GrantDeckCardCountsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GrantDeckID:         cmd.GrantDeckID,
		Changes:             changes,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 新しく入れるカードのうち、公開中でないもの（カードの ID の順）
func unavailableCards(state GrantDeckSetCardCountsState, set map[card.ID]card.DeckQuantity) []card.ID {
	var unavailable []card.ID
	for cardID := range set {
		if _, ok := state.Cards[cardID]; ok {
			continue
		}
		if status, ok := state.CardStatuses[cardID]; !ok || status != card.StatusPublished {
			unavailable = append(unavailable, cardID)
		}
	}
	slices.Sort(unavailable)
	return unavailable
}

// 公開・使用不可はカードの構成を見ない（card.DecideCardPublish と同じ）
func DecideGrantDeckPublish(
	state GrantDeckPublishState, cmd GrantDeckPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &GrantDeckPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		GrantDeckID:           cmd.GrantDeckID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideGrantDeckRetire(
	state GrantDeckRetireState, cmd GrantDeckRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &GrantDeckRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		GrantDeckID:         cmd.GrantDeckID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものはスターターセットから使われうるため）。名前も手放す
func DecideGrantDeckDelete(
	state GrantDeckDeleteState, cmd GrantDeckDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &GrantDeckDeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GrantDeckID:         cmd.GrantDeckID,
		Name:                state.Name,
		DeletedByOperatorID: cmd.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// map の順は決まらないため、カードの ID の順に並べる（同じ操作から同じイベントを作るため）
func cardCountChanges(
	current map[card.ID]card.DeckQuantity, set map[card.ID]card.DeckQuantity, remove []card.ID,
) ([]GrantDeckCardCountChange, error) {
	var changes []GrantDeckCardCountChange
	for cardID, quantity := range set {
		if delta := quantity.Int() - current[cardID].Int(); delta != 0 {
			changes = append(changes, GrantDeckCardCountChange{CardID: cardID, Delta: delta})
		}
	}
	for _, cardID := range remove {
		if _, ok := set[cardID]; ok {
			return nil, ErrCardConflict
		}
		if quantity := current[cardID].Int(); quantity != 0 {
			changes = append(changes, GrantDeckCardCountChange{CardID: cardID, Delta: -quantity})
		}
	}
	slices.SortFunc(changes, func(a, b GrantDeckCardCountChange) int { return cmp.Compare(a.CardID, b.CardID) })
	// 同じカードを 2 回外す指定は 1 回にする（差分を重ねて、持っている枚数より多く引かないため）
	return slices.CompactFunc(changes, func(a, b GrantDeckCardCountChange) bool { return a.CardID == b.CardID }), nil
}
