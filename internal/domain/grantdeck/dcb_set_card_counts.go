package grantdeck

import (
	"cmp"
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 枚数を変える境界。書くのは性能のタグ、読むのは枚数を決めるカードのライフサイクルのタグ（新しく入れるカードが公開中かを見るため）。
// 読むタグは画面の revision と比べず、保存のときに進んでいないことだけを確かめる（読んでから保存するまでの間に使用不可にされたら、
// 読み直して判断し直す）。カードの側は配布デッキのタグを読まないので、カードの公開・使用不可はこの操作を待たない。
// どのカードが新しいかは読むまで分からないので、枚数を決めるカードをすべて読む（今入っているカードが使用不可になっても、
// 読み直して同じ判断になるだけ）
func GrantDeckSetCardCountsBoundary(
	grantDeckID ID, cardIDs []card.ID,
) domain.Boundary[GrantDeckSetCardCountsState] {
	readTags := make([]domain.Tag, 0, len(cardIDs))
	for _, cardID := range cardIDs {
		readTags = append(readTags, card.CardLifecycleTag(cardID))
	}
	return domain.NewBoundary(
		[]domain.Tag{GrantDeckSpecTag(grantDeckID)}, readTags,
		func(events []domain.RecordedEvent) (GrantDeckSetCardCountsState, error) {
			return EvolveGrantDeckSetCardCounts(grantDeckID, cardIDs, events)
		},
	)
}

// 入力は「その枚数にする」で、イベントの差分は Decide が計算する。外す（0 にする）カードを分けるのは、0 は枚数ではなく
// 操作の入力の概念のため。ルールは、ドメインが既定の値を読まず、コマンドを動かす側が game_rules を読んで渡す
type GrantDeckSetCardCountsCommand struct {
	GrantDeckID         ID
	Set                 map[card.ID]card.DeckQuantity
	Remove              []card.ID
	MatchSpec           gamerule.MatchSpec
	ChangedByOperatorID operator.ID
}

type GrantDeckSetCardCountsState struct {
	// 枚数が 0 のカードは持たない（DeckQuantity は 1 以上）
	Cards map[card.ID]card.DeckQuantity
	// 枚数を決めるカードのライフサイクルの状態（読むタグで読む）。登録されていないカードは入らない
	CardStatuses map[card.ID]card.Status
}

func (s GrantDeckSetCardCountsState) TotalCount() int {
	total := 0
	for _, quantity := range s.Cards {
		total += quantity.Int()
	}
	return total
}

// cardIDs は枚数を決めるカード（境界の読むタグ）
func EvolveGrantDeckSetCardCounts(
	grantDeckID ID, cardIDs []card.ID, events []domain.RecordedEvent,
) (GrantDeckSetCardCountsState, error) {
	cards, exists, err := evolveCards(grantDeckID, events)
	if err != nil {
		return GrantDeckSetCardCountsState{}, err
	}
	if !exists {
		return GrantDeckSetCardCountsState{}, ErrGrantDeckNotFound
	}
	statuses := make(map[card.ID]card.Status, len(cardIDs))
	for _, cardID := range cardIDs {
		status, registered, statusErr := card.EvolveCardLifecycleStatus(cardID, events)
		if statusErr != nil {
			return GrantDeckSetCardCountsState{}, statusErr
		}
		if registered {
			statuses[cardID] = status
		}
	}
	return GrantDeckSetCardCountsState{Cards: cards, CardStatuses: statuses}, nil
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
