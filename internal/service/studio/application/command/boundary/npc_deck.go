package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
)

// NPC のデッキ 1 つの性能（カードの構成）の境界。枚数を変える操作が使う。登録されていない・削除したなら npcdeck.ErrNPCDeckNotFound
func NPCDeckSpec(npcDeckID npcdeck.ID) Boundary[npcdeck.NPCDeck] {
	return Boundary[npcdeck.NPCDeck]{
		tags: []domain.Tag{npcdeck.NPCDeckSpecTag(npcDeckID)},
		evolve: func(events []domain.RecordedEvent) (npcdeck.NPCDeck, error) {
			state, err := npcdeck.EvolveNPCDeck(npcdeck.NPCDeckSpecInitialState(npcDeckID), events)
			if err != nil {
				return npcdeck.NPCDeck{}, err
			}
			current, ok := state.(npcdeck.NPCDeck)
			if !ok {
				return npcdeck.NPCDeck{}, npcdeck.ErrNPCDeckNotFound
			}
			return current, nil
		},
		position: func(state npcdeck.NPCDeck) int64 { return state.Position },
	}
}

// NPC のデッキ 1 つのライフサイクルの状態の境界。公開・使用不可が使う。登録されていない・削除したなら npcdeck.ErrNPCDeckNotFound
func NPCDeckLifecycle(npcDeckID npcdeck.ID) Boundary[npcdeck.NPCDeckLifecycle] {
	return Boundary[npcdeck.NPCDeckLifecycle]{
		tags: []domain.Tag{npcdeck.NPCDeckLifecycleTag(npcDeckID)},
		evolve: func(events []domain.RecordedEvent) (npcdeck.NPCDeckLifecycle, error) {
			state, err := npcdeck.EvolveNPCDeckLifecycle(npcdeck.NPCDeckLifecycleInitialState(npcDeckID), events)
			if err != nil {
				return npcdeck.NPCDeckLifecycle{}, err
			}
			current, ok := state.(npcdeck.NPCDeckLifecycle)
			if !ok {
				return npcdeck.NPCDeckLifecycle{}, npcdeck.ErrNPCDeckNotFound
			}
			return current, nil
		},
		position: func(state npcdeck.NPCDeckLifecycle) int64 { return state.Position },
	}
}

// 名前の名簿の境界。名前を変える操作が使う。読み方と比べる位置は CardName と同じ
func NPCDeckName(npcDeckID npcdeck.ID, name npcdeck.Name) Boundary[npcdeck.NPCDeckNameState] {
	return Boundary[npcdeck.NPCDeckNameState]{
		tags: []domain.Tag{npcdeck.NPCDeckNameOwnerTag(npcDeckID), npcdeck.NPCDeckNameTag(name)},
		evolve: func(events []domain.RecordedEvent) (npcdeck.NPCDeckNameState, error) {
			return npcdeck.EvolveNPCDeckName(npcDeckID, name, events)
		},
		position: func(state npcdeck.NPCDeckNameState) int64 { return state.Position },
	}
}
