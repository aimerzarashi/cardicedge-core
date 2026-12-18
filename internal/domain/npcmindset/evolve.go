package npcmindset

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// ライフサイクルの状態。ほかのリソースの Evolve も、思考パターンが使えるかを読むのに使う（NPC のアバターに新しく割り当てる等）。
// 保存済みのイベントを信じて当てるだけで、並び（登録の前の公開・削除の後のイベント）は確かめない（壊れたイベントを出させないのは Decide。
// card.EvolveLifecycle と同じ）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ
func EvolveLifecycle(npcMindsetID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(npcMindsetID)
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
			return nil, ErrInvalidNPCMindsetState
		}
	}
	return lifecycle, nil
}

// まだ新しい形に移していないパッケージ（npcavatar）が使う。2 段目で移したら消す（core#229）
func EvolveLifecycleStatus(npcMindsetID ID, events []domain.RecordedEvent) (Status, bool, error) {
	lifecycle, err := EvolveLifecycle(npcMindsetID, events)
	if err != nil {
		return "", false, err
	}
	registered, ok := lifecycle.(Registered)
	return registered.Status, ok, nil
}

// 行動の種類ごとの重みのタグを持つイベントを順に当てて、今の重みを作る。登録していなければ空（有るかはライフサイクルで見る）。
// 重みの map は写して持つ（イベントの map と同じものを持つと、片方を書き換えたときにもう片方も変わるため）
func evolveActionWeights(npcMindsetID ID, events []domain.RecordedEvent) (ActionWeights, error) {
	var weights ActionWeights
	tag := ActionWeightsSpecTag(npcMindsetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			weights = maps.Clone(e.ActionWeights)
		case *ActionWeightsChangedEvent:
			weights = maps.Clone(e.ActionWeights)
		default:
			return nil, ErrInvalidNPCMindsetState
		}
	}
	return weights, nil
}

// 採点基準ごとの重みについて、evolveActionWeights と同じ
func evolveCriterionWeights(npcMindsetID ID, events []domain.RecordedEvent) (CriterionWeights, error) {
	var weights CriterionWeights
	tag := CriterionWeightsSpecTag(npcMindsetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			weights = maps.Clone(e.CriterionWeights)
		case *CriterionWeightsChangedEvent:
			weights = maps.Clone(e.CriterionWeights)
		default:
			return nil, ErrInvalidNPCMindsetState
		}
	}
	return weights, nil
}

// 1 つの思考パターンの今の名前。持ち主のタグを持つイベントだけを当てる。登録していなければ空（有るかはライフサイクルで見る）。
// 削除した後も、手放した名前のまま返す
func evolveCurrentName(npcMindsetID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(npcMindsetID)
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
			return "", ErrInvalidNPCMindsetNameState
		}
	}
	return current, nil
}

// 1 つの名前を今使っている思考パターン。名前のタグを持つイベントだけを当てる。名前の重なりは確かめない（出させないのは Decide）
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
			user, used = e.NPCMindsetID, true
		case *NameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、手放してすぐ同じ思考パターンが使う
			if NameTag(e.PreviousName) == tag && used && user == e.NPCMindsetID {
				used = false
			}
			if NameTag(e.Name) == tag {
				user, used = e.NPCMindsetID, true
			}
		case *DeletedEvent:
			if used && user == e.NPCMindsetID {
				used = false
			}
		default:
			return 0, false, ErrInvalidNPCMindsetNameState
		}
	}
	return user, used, nil
}
