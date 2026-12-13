package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
)

// ボード 1 つのレイアウトの境界。レイアウトを変える操作が使う。登録されていない・削除したなら board.ErrBoardNotFound
func BoardLayout(boardID board.ID) Boundary[board.BoardLayout] {
	return Boundary[board.BoardLayout]{
		tags: []domain.Tag{board.BoardLayoutSpecTag(boardID)},
		evolve: func(events []domain.RecordedEvent) (board.BoardLayout, error) {
			state, err := board.EvolveBoardLayout(board.BoardLayoutInitialState(boardID), events)
			if err != nil {
				return board.BoardLayout{}, err
			}
			current, ok := state.(board.BoardLayout)
			if !ok {
				return board.BoardLayout{}, board.ErrBoardNotFound
			}
			return current, nil
		},
		position: func(state board.BoardLayout) int64 { return state.Position },
	}
}

// ボード 1 つの既定のルールの境界。既定のルールを変える操作が使う。登録されていない・削除したなら board.ErrBoardNotFound
func BoardDefaultRules(boardID board.ID) Boundary[board.BoardDefaultRules] {
	return Boundary[board.BoardDefaultRules]{
		tags: []domain.Tag{board.BoardDefaultRulesSpecTag(boardID)},
		evolve: func(events []domain.RecordedEvent) (board.BoardDefaultRules, error) {
			state, err := board.EvolveBoardDefaultRules(board.BoardDefaultRulesInitialState(boardID), events)
			if err != nil {
				return board.BoardDefaultRules{}, err
			}
			current, ok := state.(board.BoardDefaultRules)
			if !ok {
				return board.BoardDefaultRules{}, board.ErrBoardNotFound
			}
			return current, nil
		},
		position: func(state board.BoardDefaultRules) int64 { return state.Position },
	}
}

// ボード 1 つのライフサイクルの状態の境界。公開・使用不可が使う。登録されていない・削除したなら board.ErrBoardNotFound
func BoardLifecycle(boardID board.ID) Boundary[board.BoardLifecycle] {
	return Boundary[board.BoardLifecycle]{
		tags: []domain.Tag{board.BoardLifecycleTag(boardID)},
		evolve: func(events []domain.RecordedEvent) (board.BoardLifecycle, error) {
			state, err := board.EvolveBoardLifecycle(board.BoardLifecycleInitialState(boardID), events)
			if err != nil {
				return board.BoardLifecycle{}, err
			}
			current, ok := state.(board.BoardLifecycle)
			if !ok {
				return board.BoardLifecycle{}, board.ErrBoardNotFound
			}
			return current, nil
		},
		position: func(state board.BoardLifecycle) int64 { return state.Position },
	}
}

// 名前の名簿の境界。名前を変える操作が使う。読み方と比べる位置は CardName と同じ
func BoardName(boardID board.ID, name board.Name) Boundary[board.BoardNameState] {
	return Boundary[board.BoardNameState]{
		tags: []domain.Tag{board.BoardNameOwnerTag(boardID), board.BoardNameTag(name)},
		evolve: func(events []domain.RecordedEvent) (board.BoardNameState, error) {
			return board.EvolveBoardName(boardID, name, events)
		},
		position: func(state board.BoardNameState) int64 { return state.Position },
	}
}
