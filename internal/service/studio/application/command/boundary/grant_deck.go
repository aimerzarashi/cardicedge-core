package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

// 配布デッキ 1 つの性能（カードの構成）の境界。枚数を変える操作が使う。登録されていない・削除したなら grantdeck.ErrGrantDeckNotFound
func GrantDeckSpec(grantDeckID grantdeck.ID) Boundary[grantdeck.GrantDeck] {
	return Boundary[grantdeck.GrantDeck]{
		tags: []domain.Tag{grantdeck.GrantDeckSpecTag(grantDeckID)},
		evolve: func(events []domain.RecordedEvent) (grantdeck.GrantDeck, error) {
			state, err := grantdeck.EvolveGrantDeck(grantdeck.GrantDeckSpecInitialState(grantDeckID), events)
			if err != nil {
				return grantdeck.GrantDeck{}, err
			}
			current, ok := state.(grantdeck.GrantDeck)
			if !ok {
				return grantdeck.GrantDeck{}, grantdeck.ErrGrantDeckNotFound
			}
			return current, nil
		},
		position: func(state grantdeck.GrantDeck) int64 { return state.Position },
	}
}

// 配布デッキ 1 つのライフサイクルの状態の境界。公開・使用不可が使う。登録されていない・削除したなら grantdeck.ErrGrantDeckNotFound
func GrantDeckLifecycle(grantDeckID grantdeck.ID) Boundary[grantdeck.GrantDeckLifecycle] {
	return Boundary[grantdeck.GrantDeckLifecycle]{
		tags: []domain.Tag{grantdeck.GrantDeckLifecycleTag(grantDeckID)},
		evolve: func(events []domain.RecordedEvent) (grantdeck.GrantDeckLifecycle, error) {
			state, err := grantdeck.EvolveGrantDeckLifecycle(grantdeck.GrantDeckLifecycleInitialState(grantDeckID), events)
			if err != nil {
				return grantdeck.GrantDeckLifecycle{}, err
			}
			current, ok := state.(grantdeck.GrantDeckLifecycle)
			if !ok {
				return grantdeck.GrantDeckLifecycle{}, grantdeck.ErrGrantDeckNotFound
			}
			return current, nil
		},
		position: func(state grantdeck.GrantDeckLifecycle) int64 { return state.Position },
	}
}

// 名前の名簿の境界。名前を変える操作が使う。読み方と比べる位置は CardName と同じ
func GrantDeckName(grantDeckID grantdeck.ID, name grantdeck.Name) Boundary[grantdeck.GrantDeckNameState] {
	return Boundary[grantdeck.GrantDeckNameState]{
		tags: []domain.Tag{grantdeck.GrantDeckNameOwnerTag(grantDeckID), grantdeck.GrantDeckNameTag(name)},
		evolve: func(events []domain.RecordedEvent) (grantdeck.GrantDeckNameState, error) {
			return grantdeck.EvolveGrantDeckName(grantDeckID, name, events)
		},
		position: func(state grantdeck.GrantDeckNameState) int64 { return state.Position },
	}
}
