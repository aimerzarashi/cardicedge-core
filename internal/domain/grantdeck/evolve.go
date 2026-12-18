package grantdeck

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// ライフサイクルの状態。ほかのリソースの Evolve も、配布デッキが使えるかを読むのに使う（スターターセットに新しく割り当てる等）。
// 保存済みのイベントを信じて当てるだけで、並び（登録の前の公開・削除の後のイベント）は確かめない（壊れたイベントを出させないのは Decide。
// card.EvolveLifecycle と同じ）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ
func EvolveLifecycle(grantDeckID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(grantDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *RegisteredEvent:
			lifecycle = Registered{Status: StatusDraft}
		case *PublishedEvent:
			lifecycle = Registered{Status: StatusPublished}
		case *RetiredEvent:
			lifecycle = Registered{Status: StatusRetired}
		case *DeletedEvent:
			lifecycle = Deleted{}
		default:
			return nil, ErrInvalidGrantDeckState
		}
	}
	return lifecycle, nil
}

// まだ新しい形に移していないパッケージ（starterset）が使う。2 段目で移したら消す（core#229）
func EvolveLifecycleStatus(grantDeckID ID, events []domain.RecordedEvent) (Status, bool, error) {
	lifecycle, err := EvolveLifecycle(grantDeckID, events)
	if err != nil {
		return "", false, err
	}
	registered, ok := lifecycle.(Registered)
	return registered.Status, ok, nil
}

// 性能のタグを持つイベントを順に当てて、今のカードの構成を作る。登録していなければ空（有るかはライフサイクルで見る）
func evolveCards(grantDeckID ID, events []domain.RecordedEvent) (map[card.ID]card.DeckQuantity, error) {
	cards := map[card.ID]card.DeckQuantity{}
	tag := SpecTag(grantDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			cards = map[card.ID]card.DeckQuantity{}
		case *CardCountsChangedEvent:
			next, err := changedCards(cards, e.Changes)
			if err != nil {
				return nil, err
			}
			cards = next
		default:
			return nil, ErrInvalidGrantDeckState
		}
	}
	return cards, nil
}

func changedCards(
	current map[card.ID]card.DeckQuantity, changes []CardCountChange,
) (map[card.ID]card.DeckQuantity, error) {
	cards := maps.Clone(current)
	for _, change := range changes {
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
	return cards, nil
}

// 1 つの配布デッキの今の名前。持ち主のタグを持つイベントだけを当てる。登録していなければ空（有るかはライフサイクルで見る）。
// 削除した後も、手放した名前のまま返す
func evolveCurrentName(grantDeckID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(grantDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NameRegisteredEvent:
			current = e.Name
		case *NameChangedEvent:
			current = e.Name
		case *DeletedEvent:
		default:
			return "", ErrInvalidGrantDeckNameState
		}
	}
	return current, nil
}

// 1 つの名前を今使っている配布デッキ。名前のタグを持つイベントだけを当てる。名前の重なりは確かめない（出させないのは Decide）
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := NameTag(name)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NameRegisteredEvent:
			user, used = e.GrantDeckID, true
		case *NameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、手放してすぐ同じ配布デッキが使う
			if NameTag(e.PreviousName) == tag && used && user == e.GrantDeckID {
				used = false
			}
			if NameTag(e.Name) == tag {
				user, used = e.GrantDeckID, true
			}
		case *DeletedEvent:
			if used && user == e.GrantDeckID {
				used = false
			}
		default:
			return 0, false, ErrInvalidGrantDeckNameState
		}
	}
	return user, used, nil
}
