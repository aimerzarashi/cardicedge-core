package grantdeck

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今の構成・状態・名前を組み立て、判断に要る値だけを State に写す

func EvolveGrantDeckRegister(grantDeckID ID, name Name, events []domain.RecordedEvent) (GrantDeckRegisterState, error) {
	_, registered, err := evolveCards(grantDeckID, events)
	if err != nil {
		return GrantDeckRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っている配布デッキは見ない
	_, used, err := evolveNameUse(name, events)
	if err != nil {
		return GrantDeckRegisterState{}, err
	}
	return GrantDeckRegisterState{Registered: registered, NameUsed: used}, nil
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

func EvolveGrantDeckPublish(grantDeckID ID, events []domain.RecordedEvent) (GrantDeckPublishState, error) {
	status, err := existingStatus(grantDeckID, events)
	return GrantDeckPublishState{Status: status}, err
}

func EvolveGrantDeckRetire(grantDeckID ID, events []domain.RecordedEvent) (GrantDeckRetireState, error) {
	status, err := existingStatus(grantDeckID, events)
	return GrantDeckRetireState{Status: status}, err
}

func EvolveGrantDeckDelete(grantDeckID ID, events []domain.RecordedEvent) (GrantDeckDeleteState, error) {
	status, err := existingStatus(grantDeckID, events)
	if err != nil {
		return GrantDeckDeleteState{}, err
	}
	current, registered, err := evolveCurrentName(grantDeckID, events)
	if err != nil {
		return GrantDeckDeleteState{}, err
	}
	// 登録は配布デッキと名前を 1 回で保存するので、配布デッキがあれば名前もある
	if !registered {
		return GrantDeckDeleteState{}, ErrInvalidGrantDeckNameState
	}
	return GrantDeckDeleteState{Status: status, Name: current}, nil
}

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
