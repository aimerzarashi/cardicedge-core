package grantdeck

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// ライフサイクルの状態。ほかのリソースの判断も、配布デッキが使えるかを読むのに使う（スターターセットに新しく割り当てる等）。
// 登録していない・削除したなら exists が false
func EvolveGrantDeckLifecycleStatus(grantDeckID ID, events []domain.RecordedEvent) (Status, bool, error) {
	var status Status
	registered, deleted := false, false
	tag := GrantDeckLifecycleTag(grantDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidGrantDeckState
		}
		switch recorded.Event.(type) {
		case *GrantDeckRegisteredEvent:
			if registered {
				return "", false, ErrInvalidGrantDeckState
			}
			status, registered = StatusDraft, true
		case *GrantDeckPublishedEvent:
			if !registered {
				return "", false, ErrInvalidGrantDeckState
			}
			next, _, err := status.Publish()
			if err != nil {
				return "", false, err
			}
			status = next
		case *GrantDeckRetiredEvent:
			if !registered {
				return "", false, ErrInvalidGrantDeckState
			}
			next, _, err := status.Retire()
			if err != nil {
				return "", false, err
			}
			status = next
		case *GrantDeckDeletedEvent:
			if !registered {
				return "", false, ErrInvalidGrantDeckState
			}
			deleted = true
		default:
			return "", false, ErrInvalidGrantDeckState
		}
	}
	return status, registered && !deleted, nil
}

func existingStatus(grantDeckID ID, events []domain.RecordedEvent) (Status, error) {
	status, exists, err := EvolveGrantDeckLifecycleStatus(grantDeckID, events)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrGrantDeckNotFound
	}
	return status, nil
}

// 性能のタグを持つイベントを順に当てて、今のカードの構成を作る。登録していない・削除したなら exists が false
func evolveCards(grantDeckID ID, events []domain.RecordedEvent) (map[card.ID]card.DeckQuantity, bool, error) {
	var cards map[card.ID]card.DeckQuantity
	registered, deleted := false, false
	tag := GrantDeckSpecTag(grantDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidGrantDeckState
		}
		switch e := recorded.Event.(type) {
		case *GrantDeckRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidGrantDeckState
			}
			cards, registered = map[card.ID]card.DeckQuantity{}, true
		case *GrantDeckCardCountsChangedEvent:
			if !registered {
				return nil, false, ErrInvalidGrantDeckState
			}
			next, err := changedCards(cards, e.Changes)
			if err != nil {
				return nil, false, err
			}
			cards = next
		case *GrantDeckDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidGrantDeckState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidGrantDeckState
		}
	}
	return cards, registered && !deleted, nil
}

func changedCards(
	current map[card.ID]card.DeckQuantity, changes []GrantDeckCardCountChange,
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

// 1 つの配布デッキの今の名前。持ち主のタグを持つイベントだけを当てる。登録していない・削除したなら registered が false
func evolveCurrentName(grantDeckID ID, events []domain.RecordedEvent) (Name, bool, error) {
	var current Name
	registered, deleted := false, false
	tag := GrantDeckNameOwnerTag(grantDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidGrantDeckNameState
		}
		switch e := recorded.Event.(type) {
		case *GrantDeckNameRegisteredEvent:
			// 1 つに名前の登録は 1 回だけ
			if registered {
				return "", false, ErrInvalidGrantDeckNameState
			}
			current, registered = e.Name, true
		case *GrantDeckNameChangedEvent:
			if !registered {
				return "", false, ErrInvalidGrantDeckNameState
			}
			current = e.Name
		case *GrantDeckDeletedEvent:
			if !registered {
				return "", false, ErrInvalidGrantDeckNameState
			}
			deleted = true
		default:
			return "", false, ErrInvalidGrantDeckNameState
		}
	}
	return current, registered && !deleted, nil
}

// 1 つの名前を今使っている配布デッキ。名前のタグを持つイベントだけを当てる
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := GrantDeckNameTag(name)
	use := func(grantDeckID ID) error {
		// 名簿の判定を通らずに、ほかの配布デッキが使っている名前が入るのは、壊れた記録
		if used && user != grantDeckID {
			return ErrInvalidGrantDeckNameState
		}
		user, used = grantDeckID, true
		return nil
	}
	release := func(grantDeckID ID) {
		if used && user == grantDeckID {
			used = false
		}
	}
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *GrantDeckNameRegisteredEvent:
			if err := use(e.GrantDeckID); err != nil {
				return user, false, err
			}
		case *GrantDeckNameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、使っている配布デッキが変わらない
			if GrantDeckNameTag(e.PreviousName) == tag {
				release(e.GrantDeckID)
			}
			if GrantDeckNameTag(e.Name) == tag {
				if err := use(e.GrantDeckID); err != nil {
					return user, false, err
				}
			}
		case *GrantDeckDeletedEvent:
			release(e.GrantDeckID)
		default:
			return user, false, ErrInvalidGrantDeckNameState
		}
	}
	return user, used, nil
}
