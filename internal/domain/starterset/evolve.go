package starterset

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// ライフサイクルの状態。保存済みのイベントを信じて当てるだけで、並び（登録の前の公開・削除の後のイベント）は確かめない
// （壊れたイベントを出させないのは Decide）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ。
// このスターターセットのライフサイクルのタグを持つイベントだけを当てる（公開の枠のタグで読むと、ほかのスターターセットの公開・使用不可も並ぶため）
func EvolveLifecycle(starterSetID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(starterSetID)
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
			return nil, ErrInvalidStarterSetState
		}
	}
	return lifecycle, nil
}

// 1 つのスターターセットの今の名前。持ち主のタグを持つイベントだけを当てる。登録していなければ空（有るかはライフサイクルで見る）。
// 削除した後も、手放した名前のまま返す
func evolveCurrentName(starterSetID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(starterSetID)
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
		case *NameRegisteredEvent:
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

// 公開の枠のタグを持つイベントを順に当てて、今公開中のスターターセットを作る（すべてのスターターセットの公開・使用不可が並ぶ）。
// 公開の枠のタグに来るのは公開・使用不可だけなので、公開中のセットの公開・公開していないセットの使用不可が並ぶのは壊れた記録
// （公開中にもう一度公開するときはイベントを作らない）
func evolvePublished(events []domain.RecordedEvent) ([]ID, error) {
	var published []ID
	tag := PublicationTag()
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *PublishedEvent:
			if slices.Contains(published, e.StarterSetID) {
				return nil, ErrInvalidStarterSetPublicationState
			}
			published = append(slices.Clone(published), e.StarterSetID)
		case *RetiredEvent:
			if !slices.Contains(published, e.StarterSetID) {
				return nil, ErrInvalidStarterSetPublicationState
			}
			published = slices.DeleteFunc(slices.Clone(published), func(id ID) bool { return id == e.StarterSetID })
		default:
			return nil, ErrInvalidStarterSetPublicationState
		}
	}
	return published, nil
}
