package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// NPC のアバター 1 つの使うデッキの境界。使うデッキを変える操作が使う。登録されていない・削除したなら npcavatar.ErrNPCAvatarNotFound
func NPCAvatarDecks(npcAvatarID npcavatar.ID) Boundary[npcavatar.NPCAvatarDecks] {
	return Boundary[npcavatar.NPCAvatarDecks]{
		tags: []domain.Tag{npcavatar.NPCAvatarDecksSpecTag(npcAvatarID)},
		evolve: func(events []domain.RecordedEvent) (npcavatar.NPCAvatarDecks, error) {
			state, err := npcavatar.EvolveNPCAvatarDecks(npcavatar.NPCAvatarDecksInitialState(npcAvatarID), events)
			if err != nil {
				return npcavatar.NPCAvatarDecks{}, err
			}
			current, ok := state.(npcavatar.NPCAvatarDecks)
			if !ok {
				return npcavatar.NPCAvatarDecks{}, npcavatar.ErrNPCAvatarNotFound
			}
			return current, nil
		},
		position: func(state npcavatar.NPCAvatarDecks) int64 { return state.Position },
	}
}

// NPC のアバター 1 つの使う思考パターンの境界。使う思考パターンを変える操作が使う。登録されていない・削除したなら npcavatar.ErrNPCAvatarNotFound
func NPCAvatarMindsets(npcAvatarID npcavatar.ID) Boundary[npcavatar.NPCAvatarMindsets] {
	return Boundary[npcavatar.NPCAvatarMindsets]{
		tags: []domain.Tag{npcavatar.NPCAvatarMindsetsSpecTag(npcAvatarID)},
		evolve: func(events []domain.RecordedEvent) (npcavatar.NPCAvatarMindsets, error) {
			state, err := npcavatar.EvolveNPCAvatarMindsets(npcavatar.NPCAvatarMindsetsInitialState(npcAvatarID), events)
			if err != nil {
				return npcavatar.NPCAvatarMindsets{}, err
			}
			current, ok := state.(npcavatar.NPCAvatarMindsets)
			if !ok {
				return npcavatar.NPCAvatarMindsets{}, npcavatar.ErrNPCAvatarNotFound
			}
			return current, nil
		},
		position: func(state npcavatar.NPCAvatarMindsets) int64 { return state.Position },
	}
}

// NPC のアバター 1 つのライフサイクルの状態の境界。公開・使用不可が使う。登録されていない・削除したなら npcavatar.ErrNPCAvatarNotFound
func NPCAvatarLifecycle(npcAvatarID npcavatar.ID) Boundary[npcavatar.NPCAvatarLifecycle] {
	return Boundary[npcavatar.NPCAvatarLifecycle]{
		tags: []domain.Tag{npcavatar.NPCAvatarLifecycleTag(npcAvatarID)},
		evolve: func(events []domain.RecordedEvent) (npcavatar.NPCAvatarLifecycle, error) {
			state, err := npcavatar.EvolveNPCAvatarLifecycle(npcavatar.NPCAvatarLifecycleInitialState(npcAvatarID), events)
			if err != nil {
				return npcavatar.NPCAvatarLifecycle{}, err
			}
			current, ok := state.(npcavatar.NPCAvatarLifecycle)
			if !ok {
				return npcavatar.NPCAvatarLifecycle{}, npcavatar.ErrNPCAvatarNotFound
			}
			return current, nil
		},
		position: func(state npcavatar.NPCAvatarLifecycle) int64 { return state.Position },
	}
}

// 名前の名簿の境界。名前を変える操作が使う。読み方と比べる位置は CardName と同じ
func NPCAvatarName(npcAvatarID npcavatar.ID, name npcavatar.Name) Boundary[npcavatar.NPCAvatarNameState] {
	return Boundary[npcavatar.NPCAvatarNameState]{
		tags: []domain.Tag{npcavatar.NPCAvatarNameOwnerTag(npcAvatarID), npcavatar.NPCAvatarNameTag(name)},
		evolve: func(events []domain.RecordedEvent) (npcavatar.NPCAvatarNameState, error) {
			return npcavatar.EvolveNPCAvatarName(npcAvatarID, name, events)
		},
		position: func(state npcavatar.NPCAvatarNameState) int64 { return state.Position },
	}
}
