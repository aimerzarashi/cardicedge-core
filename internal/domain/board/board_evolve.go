package board

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// レイアウトのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかの面・リソースのイベントも並ぶため）
func EvolveBoardLayout(initial BoardState, events []domain.RecordedEvent) (BoardState, error) {
	return evolve(initial, events, boardLayoutSpecTagType, evolveBoardLayout)
}

// EvolveBoardLayout と同じ形で、既定のルールのタグを持つイベントだけを当てる
func EvolveBoardDefaultRules(initial BoardState, events []domain.RecordedEvent) (BoardState, error) {
	return evolve(initial, events, boardDefaultRulesSpecTagType, evolveBoardDefaultRules)
}

// EvolveBoardLayout と同じ形で、ライフサイクルの状態のタグを持つイベントだけを当てる
func EvolveBoardLifecycle(initial BoardState, events []domain.RecordedEvent) (BoardState, error) {
	return evolve(initial, events, boardLifecycleTagType, evolveBoardLifecycle)
}

func evolve(
	initial BoardState, events []domain.RecordedEvent, tagType domain.TagType, apply func(BoardState, domain.Event) (BoardState, error),
) (BoardState, error) {
	state := initial
	versions := initial.GetVersions()
	position := positionOf(initial)
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, tagType) {
			continue
		}
		next, err := apply(state, recorded.Event)
		if err != nil {
			return nil, err
		}
		state = next
		versions = versions.Refresh(recorded.Tags)
		position = recorded.Position
	}
	switch s := state.(type) {
	case UnregisteredBoard:
		s.Versions = versions
		return s, nil
	case BoardLayout:
		s.Versions, s.Position = versions, position
		return s, nil
	case BoardDefaultRules:
		s.Versions, s.Position = versions, position
		return s, nil
	case BoardLifecycle:
		s.Versions, s.Position = versions, position
		return s, nil
	case DeletedBoard:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidBoardState
	}
}

func positionOf(state BoardState) int64 {
	switch s := state.(type) {
	case BoardLayout:
		return s.Position
	case BoardDefaultRules:
		return s.Position
	case BoardLifecycle:
		return s.Position
	case DeletedBoard:
		return s.Position
	default:
		return 0
	}
}

func evolveBoardLayout(state BoardState, event domain.Event) (BoardState, error) {
	switch e := event.(type) {
	case *BoardRegisteredEvent:
		if _, ok := state.(UnregisteredBoard); !ok {
			return nil, ErrInvalidBoardState
		}
		// 範囲を確かめない（範囲を後で下げても、保存済みのボードを読み直せるように）
		size := Size{Width: e.Width, Height: e.Height}
		return BoardLayout{ID: e.BoardID, PublicID: e.PublicID, Layout: EmptyLayout(size)}, nil
	case *BoardLayoutChangedEvent:
		board, ok := state.(BoardLayout)
		if !ok {
			return nil, ErrInvalidBoardState
		}
		layout, err := applyLayoutChange(board.Layout, e)
		if err != nil {
			return nil, err
		}
		board.Layout = layout
		return board, nil
	case *BoardDeletedEvent:
		board, ok := state.(BoardLayout)
		if !ok {
			return nil, ErrInvalidBoardState
		}
		return DeletedBoard{ID: board.ID}, nil
	default:
		return nil, ErrInvalidBoardState
	}
}

func evolveBoardDefaultRules(state BoardState, event domain.Event) (BoardState, error) {
	switch e := event.(type) {
	case *BoardRegisteredEvent:
		if _, ok := state.(UnregisteredBoard); !ok {
			return nil, ErrInvalidBoardState
		}
		return BoardDefaultRules{ID: e.BoardID, DefaultRules: e.DefaultRules}, nil
	case *BoardDefaultRulesChangedEvent:
		board, ok := state.(BoardDefaultRules)
		if !ok {
			return nil, ErrInvalidBoardState
		}
		board.DefaultRules = e.DefaultRules
		return board, nil
	case *BoardDeletedEvent:
		board, ok := state.(BoardDefaultRules)
		if !ok {
			return nil, ErrInvalidBoardState
		}
		return DeletedBoard{ID: board.ID}, nil
	default:
		return nil, ErrInvalidBoardState
	}
}

func evolveBoardLifecycle(state BoardState, event domain.Event) (BoardState, error) {
	switch e := event.(type) {
	case *BoardRegisteredEvent:
		if _, ok := state.(UnregisteredBoard); !ok {
			return nil, ErrInvalidBoardState
		}
		return BoardLifecycle{ID: e.BoardID, Status: StatusDraft}, nil
	case *BoardPublishedEvent:
		board, ok := state.(BoardLifecycle)
		if !ok {
			return nil, ErrInvalidBoardState
		}
		status, _, err := board.Status.Publish()
		if err != nil {
			return nil, err
		}
		board.Status = status
		return board, nil
	case *BoardRetiredEvent:
		board, ok := state.(BoardLifecycle)
		if !ok {
			return nil, ErrInvalidBoardState
		}
		status, _, err := board.Status.Retire()
		if err != nil {
			return nil, err
		}
		board.Status = status
		return board, nil
	case *BoardDeletedEvent:
		board, ok := state.(BoardLifecycle)
		if !ok {
			return nil, ErrInvalidBoardState
		}
		return DeletedBoard{ID: board.ID}, nil
	default:
		return nil, ErrInvalidBoardState
	}
}

// 差分を当てた結果も NewLayout の決まりで確かめる。保存済みのイベントが決まりを破る状態を作るなら、黙って受け入れず止める
func applyLayoutChange(before Layout, e *BoardLayoutChangedEvent) (Layout, error) {
	tiles := maps.Clone(before.tiles)
	connections := maps.Clone(before.connections)
	pairs := maps.Clone(before.pairs)
	for _, pos := range e.RemovedTiles {
		delete(tiles, pos)
	}
	for _, tile := range e.PlacedTiles {
		tiles[tile.Position] = tile
	}
	for _, tile := range e.ChangedTiles {
		tiles[tile.Position] = tile
	}
	for _, connection := range e.Disconnected {
		delete(connections, connection)
	}
	for _, connection := range e.Connected {
		connections[connection] = struct{}{}
	}
	for _, pair := range e.Unpaired {
		delete(pairs, pair)
	}
	for _, pair := range e.Paired {
		pairs[pair] = struct{}{}
	}
	return NewLayout(e.Size, tilesOf(tiles), connectionsOf(connections), pairsOf(pairs))
}

func tilesOf(tiles map[Position]Tile) []Tile {
	result := make([]Tile, 0, len(tiles))
	for _, tile := range tiles {
		result = append(result, tile)
	}
	return result
}

func connectionsOf(connections map[Connection]struct{}) []Connection {
	result := make([]Connection, 0, len(connections))
	for connection := range connections {
		result = append(result, connection)
	}
	return result
}

func pairsOf(pairs map[Pair]struct{}) []Pair {
	result := make([]Pair, 0, len(pairs))
	for pair := range pairs {
		result = append(result, pair)
	}
	return result
}
