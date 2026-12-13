package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// スターターセット 1 つの配るデッキの境界。配るデッキを変える操作が使う。登録されていない・削除したなら starterset.ErrStarterSetNotFound
func StarterSetGrantDecks(starterSetID starterset.ID) Boundary[starterset.StarterSetGrantDecks] {
	return Boundary[starterset.StarterSetGrantDecks]{
		tags: []domain.Tag{starterset.StarterSetGrantDecksSpecTag(starterSetID)},
		evolve: func(events []domain.RecordedEvent) (starterset.StarterSetGrantDecks, error) {
			state, err := starterset.EvolveStarterSetGrantDecks(starterset.StarterSetGrantDecksInitialState(starterSetID), events)
			if err != nil {
				return starterset.StarterSetGrantDecks{}, err
			}
			current, ok := state.(starterset.StarterSetGrantDecks)
			if !ok {
				return starterset.StarterSetGrantDecks{}, starterset.ErrStarterSetNotFound
			}
			return current, nil
		},
		position: func(state starterset.StarterSetGrantDecks) int64 { return state.Position },
	}
}

// スターターセット 1 つの解放するボードの境界。解放するボードを変える操作が使う。登録されていない・削除したなら starterset.ErrStarterSetNotFound
func StarterSetUnlockBoards(starterSetID starterset.ID) Boundary[starterset.StarterSetUnlockBoards] {
	return Boundary[starterset.StarterSetUnlockBoards]{
		tags: []domain.Tag{starterset.StarterSetUnlockBoardsSpecTag(starterSetID)},
		evolve: func(events []domain.RecordedEvent) (starterset.StarterSetUnlockBoards, error) {
			state, err := starterset.EvolveStarterSetUnlockBoards(starterset.StarterSetUnlockBoardsInitialState(starterSetID), events)
			if err != nil {
				return starterset.StarterSetUnlockBoards{}, err
			}
			current, ok := state.(starterset.StarterSetUnlockBoards)
			if !ok {
				return starterset.StarterSetUnlockBoards{}, starterset.ErrStarterSetNotFound
			}
			return current, nil
		},
		position: func(state starterset.StarterSetUnlockBoards) int64 { return state.Position },
	}
}

// スターターセット 1 つの解放する NPC のアバターの境界。解放する NPC のアバターを変える操作が使う。登録されていない・削除したなら starterset.ErrStarterSetNotFound
func StarterSetUnlockNPCAvatars(starterSetID starterset.ID) Boundary[starterset.StarterSetUnlockNPCAvatars] {
	return Boundary[starterset.StarterSetUnlockNPCAvatars]{
		tags: []domain.Tag{starterset.StarterSetUnlockNPCAvatarsSpecTag(starterSetID)},
		evolve: func(events []domain.RecordedEvent) (starterset.StarterSetUnlockNPCAvatars, error) {
			state, err := starterset.EvolveStarterSetUnlockNPCAvatars(starterset.StarterSetUnlockNPCAvatarsInitialState(starterSetID), events)
			if err != nil {
				return starterset.StarterSetUnlockNPCAvatars{}, err
			}
			current, ok := state.(starterset.StarterSetUnlockNPCAvatars)
			if !ok {
				return starterset.StarterSetUnlockNPCAvatars{}, starterset.ErrStarterSetNotFound
			}
			return current, nil
		},
		position: func(state starterset.StarterSetUnlockNPCAvatars) int64 { return state.Position },
	}
}

// 公開・使用不可が読む 2 つの境界（このスターターセットのライフサイクルの状態と、すべてのスターターセットの公開の枠）
type StarterSetPublishingState struct {
	Lifecycle   starterset.StarterSetLifecycle
	Publication starterset.StarterSetPublicationState
	versions    domain.Versions
}

func (s StarterSetPublishingState) GetVersions() domain.Versions {
	return s.versions
}

// 公開・使用不可の境界。登録されていない・削除したなら starterset.ErrStarterSetNotFound。
// 比べる位置はこのスターターセットのライフサイクルの状態だけ（公開の枠はほかのスターターセットの公開・使用不可でも進むので、比べると
// 画面が見ていないほかのセットの操作で断ってしまうため。公開の枠は保存の衝突の条件で守る）
func StarterSetPublishing(starterSetID starterset.ID) Boundary[StarterSetPublishingState] {
	return Boundary[StarterSetPublishingState]{
		tags: []domain.Tag{starterset.StarterSetLifecycleTag(starterSetID), starterset.StarterSetPublicationTag()},
		evolve: func(events []domain.RecordedEvent) (StarterSetPublishingState, error) {
			state, err := starterset.EvolveStarterSetLifecycle(starterset.StarterSetLifecycleInitialState(starterSetID), events)
			if err != nil {
				return StarterSetPublishingState{}, err
			}
			lifecycle, ok := state.(starterset.StarterSetLifecycle)
			if !ok {
				return StarterSetPublishingState{}, starterset.ErrStarterSetNotFound
			}
			publication, err := starterset.EvolveStarterSetPublication(events)
			if err != nil {
				return StarterSetPublishingState{}, err
			}
			versions, err := domain.MergeVersions(lifecycle, publication)
			if err != nil {
				return StarterSetPublishingState{}, err
			}
			return StarterSetPublishingState{Lifecycle: lifecycle, Publication: publication, versions: versions}, nil
		},
		position: func(state StarterSetPublishingState) int64 { return state.Lifecycle.Position },
	}
}

// 名前の名簿の境界。名前を変える操作が使う。読み方と比べる位置は CardName と同じ
func StarterSetName(starterSetID starterset.ID, name starterset.Name) Boundary[starterset.StarterSetNameState] {
	return Boundary[starterset.StarterSetNameState]{
		tags: []domain.Tag{starterset.StarterSetNameOwnerTag(starterSetID), starterset.StarterSetNameTag(name)},
		evolve: func(events []domain.RecordedEvent) (starterset.StarterSetNameState, error) {
			return starterset.EvolveStarterSetName(starterSetID, name, events)
		},
		position: func(state starterset.StarterSetNameState) int64 { return state.Position },
	}
}
