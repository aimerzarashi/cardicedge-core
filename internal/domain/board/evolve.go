package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// ライフサイクルの状態。ほかのリソースの Evolve も、ボードがあるかを読むのに使う（スターターセットに新しく割り当てる等）。
// 保存済みのイベントを信じて当てるだけで、並び（削除の後のイベント）は確かめない（壊れたイベントを出させないのは Decide。
// card.EvolveLifecycle と同じ）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ
func EvolveLifecycle(boardID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(boardID)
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
			return nil, ErrInvalidBoardState
		}
	}
	return lifecycle, nil
}

// 使用可否。登録していなければ使用不可（有るかはライフサイクルで見る）。参照する側の判断も読む
func EvolveAvailability(boardID ID, events []domain.RecordedEvent) (master.Availability, error) {
	availability := master.AvailabilityUnavailable
	tag := AvailabilityTag(boardID)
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
			return "", ErrInvalidBoardState
		}
	}
	return availability, nil
}

// 公開したことがあるか。参照する側の判断も読む
func EvolvePublished(boardID ID, events []domain.RecordedEvent) (bool, error) {
	published := false
	tag := PublicationTag(boardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *PublishedEvent:
			published = true
		default:
			return false, ErrInvalidBoardState
		}
	}
	return published, nil
}

// 参照する側の公開が読むタグ（EvolvePublishReference が使う）
func PublishReferenceTags(boardID ID) []domain.Tag {
	return []domain.Tag{LifecycleTag(boardID), AvailabilityTag(boardID), PublicationTag(boardID)}
}

func EvolvePublishReference(boardID ID, events []domain.RecordedEvent) (master.PublishReference, error) {
	lifecycle, err := EvolveLifecycle(boardID, events)
	if err != nil {
		return master.PublishReference{}, err
	}
	availability, availabilityErr := EvolveAvailability(boardID, events)
	if availabilityErr != nil {
		return master.PublishReference{}, availabilityErr
	}
	published, publishedErr := EvolvePublished(boardID, events)
	_, registered := lifecycle.(Registered)
	return master.PublishReference{
		Available: registered && availability == master.AvailabilityAvailable,
		Published: published,
	}, publishedErr
}

// 1 つのボードの今の名前。持ち主のタグを持つイベントだけを当てる。登録していなければ空（有るかはライフサイクルで見る）。
// 削除した後も、手放した名前のまま返す
func EvolveCurrentName(boardID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(boardID)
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
			return "", ErrInvalidBoardNameState
		}
	}
	return current, nil
}

// 1 つの名前を今使っているボード。名前のタグを持つイベントだけを当てる。名前の重なりは確かめない（出させないのは Decide）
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
			user, used = e.BoardID, true
		case *NameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、手放してすぐ同じボードが使う
			if NameTag(e.PreviousName) == tag && used && user == e.BoardID {
				used = false
			}
			if NameTag(e.Name) == tag {
				user, used = e.BoardID, true
			}
		case *DeletedEvent:
			if used && user == e.BoardID {
				used = false
			}
		default:
			return 0, false, ErrInvalidBoardNameState
		}
	}
	return user, used, nil
}
