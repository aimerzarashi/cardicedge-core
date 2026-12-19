package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// ライフサイクルの状態。保存済みのイベントを信じて当てるだけで、並び（削除の後のイベント）は確かめない
// （壊れたイベントを出させないのは Decide）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ。
func EvolveLifecycle(starterSetID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(starterSetID)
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
			return nil, ErrInvalidStarterSetState
		}
	}
	return lifecycle, nil
}

// 使用可否。登録していなければ使用不可（有るかはライフサイクルで見る）。参照する側の判断も読む
func EvolveAvailability(starterSetID ID, events []domain.RecordedEvent) (master.Availability, error) {
	availability := master.AvailabilityUnavailable
	tag := AvailabilityTag(starterSetID)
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
			return "", ErrInvalidStarterSetState
		}
	}
	return availability, nil
}

// 公開したことがあるか。参照する側の判断も読む
func EvolvePublished(starterSetID ID, events []domain.RecordedEvent) (bool, error) {
	published := false
	tag := PublicationTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *PublishedEvent:
			published = true
		default:
			return false, ErrInvalidStarterSetState
		}
	}
	return published, nil
}

// 1 つのスターターセットの今の名前。持ち主のタグを持つイベントだけを当てる。登録していなければ空（有るかはライフサイクルで見る）。
// 削除した後も、手放した名前のまま返す
func EvolveCurrentName(starterSetID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(starterSetID)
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
			return "", ErrInvalidStarterSetNameState
		}
	}
	return current, nil
}

// 1 つの名前を今使っているスターターセット。名前のタグを持つイベントだけを当てる。名前の重なりは確かめない（出させないのは Decide）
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
			user, used = e.StarterSetID, true
		case *NameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、手放してすぐ同じスターターセットが使う
			if NameTag(e.PreviousName) == tag && used && user == e.StarterSetID {
				used = false
			}
			if NameTag(e.Name) == tag {
				user, used = e.StarterSetID, true
			}
		case *DeletedEvent:
			if used && user == e.StarterSetID {
				used = false
			}
		default:
			return 0, false, ErrInvalidStarterSetNameState
		}
	}
	return user, used, nil
}
