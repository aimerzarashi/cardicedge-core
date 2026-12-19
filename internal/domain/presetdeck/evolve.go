package presetdeck

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// ライフサイクルの状態。ほかのリソースの Evolve も、プリセットデッキがあるかを読むのに使う（スターターセットに新しく割り当てる等）。
// 保存済みのイベントを信じて当てるだけで、並び（削除の後のイベント）は確かめない（壊れたイベントを出させないのは Decide。
// card.EvolveLifecycle と同じ）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ
func EvolveLifecycle(presetDeckID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(presetDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *RegisteredEvent:
			lifecycle = Registered{}
		case *DeletedEvent:
			lifecycle = Deleted{}
		default:
			return nil, ErrInvalidPresetDeckState
		}
	}
	return lifecycle, nil
}

// 使用可否。登録していなければ使用不可（有るかはライフサイクルで見る）。参照する側の判断も読む
func EvolveAvailability(presetDeckID ID, events []domain.RecordedEvent) (master.Availability, error) {
	availability := master.AvailabilityUnavailable
	tag := AvailabilityTag(presetDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			availability = master.AvailabilityAvailable
		case *AvailabilityChangedEvent:
			availability = e.Availability
		default:
			return "", ErrInvalidPresetDeckState
		}
	}
	return availability, nil
}

// 公開したことがあるか。参照する側の判断も読む
func EvolvePublished(presetDeckID ID, events []domain.RecordedEvent) (bool, error) {
	published := false
	tag := PublicationTag(presetDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *PublishedEvent:
			published = true
		default:
			return false, ErrInvalidPresetDeckState
		}
	}
	return published, nil
}

// 参照する側の公開が読むタグ（EvolvePublishReference が使う）
func PublishReferenceTags(presetDeckID ID) []domain.Tag {
	return []domain.Tag{LifecycleTag(presetDeckID), AvailabilityTag(presetDeckID), PublicationTag(presetDeckID)}
}

func EvolvePublishReference(presetDeckID ID, events []domain.RecordedEvent) (master.PublishReference, error) {
	lifecycle, err := EvolveLifecycle(presetDeckID, events)
	if err != nil {
		return master.PublishReference{}, err
	}
	availability, availabilityErr := EvolveAvailability(presetDeckID, events)
	if availabilityErr != nil {
		return master.PublishReference{}, availabilityErr
	}
	published, publishedErr := EvolvePublished(presetDeckID, events)
	_, registered := lifecycle.(Registered)
	return master.PublishReference{
		Available: registered && availability == master.AvailabilityAvailable,
		Published: published,
	}, publishedErr
}

// 性能のタグを持つイベントを順に当てて、今のカードの構成を作る。登録していなければ空（有るかはライフサイクルで見る）
func EvolveCards(presetDeckID ID, events []domain.RecordedEvent) (map[card.ID]card.DeckQuantity, error) {
	cards := map[card.ID]card.DeckQuantity{}
	tag := SpecTag(presetDeckID)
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
			return nil, ErrInvalidPresetDeckState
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

// 1 つのプリセットデッキの今の名前。持ち主のタグを持つイベントだけを当てる。登録していなければ空（有るかはライフサイクルで見る）。
// 削除した後も、手放した名前のまま返す
func EvolveCurrentName(presetDeckID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(presetDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			current = e.Name
		case *NameChangedEvent:
			current = e.Name
		case *DeletedEvent:
		default:
			return "", ErrInvalidPresetDeckNameState
		}
	}
	return current, nil
}

// 1 つの名前を今使っているプリセットデッキ。名前のタグを持つイベントだけを当てる。名前の重なりは確かめない（出させないのは Decide）
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := NameTag(name)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			user, used = e.PresetDeckID, true
		case *NameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、手放してすぐ同じプリセットデッキが使う
			if NameTag(e.PreviousName) == tag && used && user == e.PresetDeckID {
				used = false
			}
			if NameTag(e.Name) == tag {
				user, used = e.PresetDeckID, true
			}
		case *DeletedEvent:
			if used && user == e.PresetDeckID {
				used = false
			}
		default:
			return 0, false, ErrInvalidPresetDeckNameState
		}
	}
	return user, used, nil
}
