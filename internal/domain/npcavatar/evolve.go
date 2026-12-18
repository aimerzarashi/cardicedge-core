package npcavatar

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// ライフサイクルの状態。ほかのパッケージの Evolve も、NPC のアバターが使えるかを読むのに使う（スターターセットに新しく割り当てる等）。
// 保存済みのイベントを信じて当てるだけで、並び（登録の前の公開・削除の後のイベント）は確かめない（壊れたイベントを出させないのは Decide。
// grantdeck.EvolveLifecycle と同じ）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ
func EvolveLifecycle(npcAvatarID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(npcAvatarID)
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
			return nil, ErrInvalidNPCAvatarState
		}
	}
	return lifecycle, nil
}

// 使うデッキのタグを持つイベントを順に当てて、今の一覧を作る。登録していなければ空（有るかはライフサイクルで見る）。
// 一覧は写して持つ（イベントのスライスと同じ配列を持つと、片方を書き換えたときにもう片方も変わるため）
func evolveDecks(npcAvatarID ID, events []domain.RecordedEvent) ([]npcdeck.ID, error) {
	var assigned []npcdeck.ID
	tag := DecksSpecTag(npcAvatarID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			assigned = nil
		case *DecksUnassignedEvent:
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id npcdeck.ID) bool { return slices.Contains(e.NPCDeckIDs, id) },
			)
		case *DecksAssignedEvent:
			assigned = append(slices.Clone(assigned), e.NPCDeckIDs...)
		default:
			return nil, ErrInvalidNPCAvatarState
		}
	}
	return assigned, nil
}

// 使う思考パターンのタグを持つイベントを順に当てる。持ち方は evolveDecks と同じ
func evolveMindsets(npcAvatarID ID, events []domain.RecordedEvent) ([]npcmindset.ID, error) {
	var assigned []npcmindset.ID
	tag := MindsetsSpecTag(npcAvatarID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			assigned = nil
		case *MindsetsUnassignedEvent:
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id npcmindset.ID) bool { return slices.Contains(e.NPCMindsetIDs, id) },
			)
		case *MindsetsAssignedEvent:
			assigned = append(slices.Clone(assigned), e.NPCMindsetIDs...)
		default:
			return nil, ErrInvalidNPCAvatarState
		}
	}
	return assigned, nil
}

// 1 つの NPC のアバターの今の名前。持ち主のタグを持つイベントだけを当てる。登録していなければ空（有るかはライフサイクルで見る）。
// 削除した後も、手放した名前のまま返す
func evolveCurrentName(npcAvatarID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(npcAvatarID)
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
			return "", ErrInvalidNPCAvatarNameState
		}
	}
	return current, nil
}

// 1 つの名前を今使っている NPC のアバター。名前のタグを持つイベントだけを当てる。名前の重なりは確かめない（出させないのは Decide）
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
			user, used = e.NPCAvatarID, true
		case *NameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、手放してすぐ同じ NPC のアバターが使う
			if NameTag(e.PreviousName) == tag && used && user == e.NPCAvatarID {
				used = false
			}
			if NameTag(e.Name) == tag {
				user, used = e.NPCAvatarID, true
			}
		case *DeletedEvent:
			if used && user == e.NPCAvatarID {
				used = false
			}
		default:
			return 0, false, ErrInvalidNPCAvatarNameState
		}
	}
	return user, used, nil
}
