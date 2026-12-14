package npcdeck

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今の構成・状態・名前を組み立て、判断に要る値だけを State に写す

func EvolveNPCDeckRegister(npcDeckID ID, name Name, events []domain.RecordedEvent) (NPCDeckRegisterState, error) {
	_, registered, err := evolveCards(npcDeckID, events)
	if err != nil {
		return NPCDeckRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っている NPC のデッキは見ない
	_, used, err := evolveNameUse(name, events)
	if err != nil {
		return NPCDeckRegisterState{}, err
	}
	return NPCDeckRegisterState{Registered: registered, NameUsed: used}, nil
}

// cardIDs は枚数を決めるカード（境界の読むタグ）
func EvolveNPCDeckSetCardCounts(
	npcDeckID ID, cardIDs []card.ID, events []domain.RecordedEvent,
) (NPCDeckSetCardCountsState, error) {
	cards, exists, err := evolveCards(npcDeckID, events)
	if err != nil {
		return NPCDeckSetCardCountsState{}, err
	}
	if !exists {
		return NPCDeckSetCardCountsState{}, ErrNPCDeckNotFound
	}
	statuses := make(map[card.ID]card.Status, len(cardIDs))
	for _, cardID := range cardIDs {
		status, registered, statusErr := card.EvolveCardLifecycleStatus(cardID, events)
		if statusErr != nil {
			return NPCDeckSetCardCountsState{}, statusErr
		}
		if registered {
			statuses[cardID] = status
		}
	}
	return NPCDeckSetCardCountsState{Cards: cards, CardStatuses: statuses}, nil
}

func EvolveNPCDeckPublish(npcDeckID ID, events []domain.RecordedEvent) (NPCDeckPublishState, error) {
	status, err := existingStatus(npcDeckID, events)
	return NPCDeckPublishState{Status: status}, err
}

func EvolveNPCDeckRetire(npcDeckID ID, events []domain.RecordedEvent) (NPCDeckRetireState, error) {
	status, err := existingStatus(npcDeckID, events)
	return NPCDeckRetireState{Status: status}, err
}

func EvolveNPCDeckDelete(npcDeckID ID, events []domain.RecordedEvent) (NPCDeckDeleteState, error) {
	status, err := existingStatus(npcDeckID, events)
	if err != nil {
		return NPCDeckDeleteState{}, err
	}
	current, registered, err := evolveCurrentName(npcDeckID, events)
	if err != nil {
		return NPCDeckDeleteState{}, err
	}
	// 登録は NPC のデッキと名前を 1 回で保存するので、NPC のデッキがあれば名前もある
	if !registered {
		return NPCDeckDeleteState{}, ErrInvalidNPCDeckNameState
	}
	return NPCDeckDeleteState{Status: status, Name: current}, nil
}

// ライフサイクルの状態。ほかのリソースの判断も、NPC のデッキが使えるかを読むのに使う（NPC のアバターに新しく割り当てる等）。
// 登録していない・削除したなら exists が false
func EvolveNPCDeckLifecycleStatus(npcDeckID ID, events []domain.RecordedEvent) (Status, bool, error) {
	var status Status
	registered, deleted := false, false
	tag := NPCDeckLifecycleTag(npcDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidNPCDeckState
		}
		switch recorded.Event.(type) {
		case *NPCDeckRegisteredEvent:
			if registered {
				return "", false, ErrInvalidNPCDeckState
			}
			status, registered = StatusDraft, true
		case *NPCDeckPublishedEvent:
			if !registered {
				return "", false, ErrInvalidNPCDeckState
			}
			next, _, err := status.Publish()
			if err != nil {
				return "", false, err
			}
			status = next
		case *NPCDeckRetiredEvent:
			if !registered {
				return "", false, ErrInvalidNPCDeckState
			}
			next, _, err := status.Retire()
			if err != nil {
				return "", false, err
			}
			status = next
		case *NPCDeckDeletedEvent:
			if !registered {
				return "", false, ErrInvalidNPCDeckState
			}
			deleted = true
		default:
			return "", false, ErrInvalidNPCDeckState
		}
	}
	return status, registered && !deleted, nil
}

func existingStatus(npcDeckID ID, events []domain.RecordedEvent) (Status, error) {
	status, exists, err := EvolveNPCDeckLifecycleStatus(npcDeckID, events)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrNPCDeckNotFound
	}
	return status, nil
}

// 性能のタグを持つイベントを順に当てて、今のカードの構成を作る。登録していない・削除したなら exists が false
func evolveCards(npcDeckID ID, events []domain.RecordedEvent) (map[card.ID]card.DeckQuantity, bool, error) {
	var cards map[card.ID]card.DeckQuantity
	registered, deleted := false, false
	tag := NPCDeckSpecTag(npcDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidNPCDeckState
		}
		switch e := recorded.Event.(type) {
		case *NPCDeckRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidNPCDeckState
			}
			cards, registered = map[card.ID]card.DeckQuantity{}, true
		case *NPCDeckCardCountsChangedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCDeckState
			}
			next, err := changedCards(cards, e.Changes)
			if err != nil {
				return nil, false, err
			}
			cards = next
		case *NPCDeckDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCDeckState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidNPCDeckState
		}
	}
	return cards, registered && !deleted, nil
}

func changedCards(
	current map[card.ID]card.DeckQuantity, changes []NPCDeckCardCountChange,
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
