package presetdeck

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 入力は「その枚数にする」で、イベントの差分は Decide が計算する。外す（0 にする）カードを分けるのは、0 は枚数ではなく
// 操作の入力の概念のため。ルールは、ドメインが既定の値を読まず、コマンドを動かす側が game_rules を読んで渡す
type SetCardCountsCommand struct {
	PresetDeckID        ID
	Set                 map[card.ID]card.DeckQuantity
	Remove              []card.ID
	MatchSpec           gamerule.MatchSpec
	ChangedByOperatorID operator.ID
}

// 書くのは性能のタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る
func (c SetCardCountsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.PresetDeckID), SpecTag(c.PresetDeckID)}
}

// 枚数を決めるカードの使用可否のタグ（新しく入れるカードが使用可かを見るため。登録も同じタグに載るので、カードが有るかも分かる）。ほかのリソースのイベントなので、
// 画面の revision と比べず、保存のときに進んでいないことだけを確かめる（読んでから保存するまでの間に使用不可にされたら、
// 読み直して判断し直す）。カードの側はプリセットデッキのタグを読まないので、カードの使用可否の変更はこの操作を待たない。
// どのカードが新しいかは読むまで分からないので、枚数を決めるカードをすべて読む（今入っているカードが使用不可になっても、
// 読み直して同じ判断になるだけ）
func (c SetCardCountsCommand) ReferenceTags() []domain.Tag {
	cardIDs := c.setCardIDs()
	tags := make([]domain.Tag, 0, len(cardIDs))
	for _, cardID := range cardIDs {
		tags = append(tags, card.AvailabilityTag(cardID))
	}
	return tags
}

// 枚数を決めるカードを、カードの ID の順に並べる（map の順は決まらないため）
func (c SetCardCountsCommand) setCardIDs() []card.ID {
	return slices.Sorted(maps.Keys(c.Set))
}

type SetCardCountsState struct {
	Lifecycle Lifecycle
	// 枚数が 0 のカードは持たない（DeckQuantity は 1 以上）
	Cards map[card.ID]card.DeckQuantity
	// 枚数を決めるカードの使用可否（読むタグで読む）。登録されていないカードは空
	CardAvailabilities map[card.ID]master.Availability
}

func (s SetCardCountsState) TotalCount() int {
	total := 0
	for _, quantity := range s.Cards {
		total += quantity.Int()
	}
	return total
}

func (c SetCardCountsCommand) Evolve(events []domain.RecordedEvent) (SetCardCountsState, error) {
	lifecycle, err := EvolveLifecycle(c.PresetDeckID, events)
	if err != nil {
		return SetCardCountsState{}, err
	}
	cards, cardsErr := EvolveCards(c.PresetDeckID, events)
	if cardsErr != nil {
		return SetCardCountsState{}, cardsErr
	}
	cardAvailabilities := make(map[card.ID]master.Availability, len(c.Set))
	for _, cardID := range c.setCardIDs() {
		cardAvailability, cardErr := card.EvolveAvailability(cardID, events)
		if cardErr != nil {
			return SetCardCountsState{}, cardErr
		}
		cardAvailabilities[cardID] = cardAvailability
	}
	return SetCardCountsState{Lifecycle: lifecycle, Cards: cards, CardAvailabilities: cardAvailabilities}, nil
}

// ライフサイクルの状態によらず変えられ、プリセットデッキの状態を見ない（状態をほかの情報と依存させないため。合計がちょうど決まりの枚数かは、
// 公開のときに確かめる。core#231）。
// 新しく入れるカード（今入っていないカード）は使用可だけで、公開したことが無くてもよい（公開のときに確かめる。2026-12-19 オーナー。core#231）。今入っているカードは、使用不可になっていても
// そのまま残せ、枚数も変えられる（外さずに、ほかのカードだけを変えられるように）
func (c SetCardCountsCommand) Decide(state SetCardCountsState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	changes, err := cardCountChanges(state.Cards, c.Set, c.Remove)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	if unavailable := unavailableCards(state, c.Set); len(unavailable) > 0 {
		return nil, &CardsUnavailableError{CardIDs: unavailable}
	}
	total := state.TotalCount()
	for _, change := range changes {
		total += change.Delta
	}
	if total > c.MatchSpec.TotalCardCount.Int() {
		return nil, ErrTotalCountTooLarge
	}
	event := &CardCountsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		PresetDeckID:        c.PresetDeckID,
		Changes:             changes,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 新しく入れるカードのうち、使用可でないもの（カードの ID の順）
func unavailableCards(state SetCardCountsState, set map[card.ID]card.DeckQuantity) []card.ID {
	var unavailable []card.ID
	for cardID := range set {
		if _, ok := state.Cards[cardID]; ok {
			continue
		}
		if state.CardAvailabilities[cardID] != master.AvailabilityAvailable {
			unavailable = append(unavailable, cardID)
		}
	}
	slices.Sort(unavailable)
	return unavailable
}

// map の順は決まらないため、カードの ID の順に並べる（同じ操作から同じイベントを作るため）
func cardCountChanges(
	current map[card.ID]card.DeckQuantity, set map[card.ID]card.DeckQuantity, remove []card.ID,
) ([]CardCountChange, error) {
	var changes []CardCountChange
	for cardID, quantity := range set {
		if delta := quantity.Int() - current[cardID].Int(); delta != 0 {
			changes = append(changes, CardCountChange{CardID: cardID, Delta: delta})
		}
	}
	for _, cardID := range remove {
		if _, ok := set[cardID]; ok {
			return nil, ErrCardConflict
		}
		if quantity := current[cardID].Int(); quantity != 0 {
			changes = append(changes, CardCountChange{CardID: cardID, Delta: -quantity})
		}
	}
	slices.SortFunc(changes, func(a, b CardCountChange) int { return cmp.Compare(a.CardID, b.CardID) })
	// 同じカードを 2 回外す指定は 1 回にする（差分を重ねて、持っている枚数より多く引かないため）
	return slices.CompactFunc(changes, func(a, b CardCountChange) bool { return a.CardID == b.CardID }), nil
}
