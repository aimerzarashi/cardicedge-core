package board

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今のレイアウト・既定のルール・状態・名前を組み立て、
// 判断に要る値だけを State に写す

func EvolveBoardRegister(boardID ID, name Name, events []domain.RecordedEvent) (BoardRegisterState, error) {
	_, registered, err := evolveLayout(boardID, events)
	if err != nil {
		return BoardRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っているボードは見ない
	_, used, err := evolveNameUse(name, events)
	if err != nil {
		return BoardRegisterState{}, err
	}
	return BoardRegisterState{Registered: registered, NameUsed: used}, nil
}

func EvolveBoardChangeLayout(boardID ID, events []domain.RecordedEvent) (BoardChangeLayoutState, error) {
	layout, exists, err := evolveLayout(boardID, events)
	if err != nil {
		return BoardChangeLayoutState{}, err
	}
	if !exists {
		return BoardChangeLayoutState{}, ErrBoardNotFound
	}
	return BoardChangeLayoutState{Layout: layout}, nil
}

func EvolveBoardChangeDefaultRules(boardID ID, events []domain.RecordedEvent) (BoardChangeDefaultRulesState, error) {
	defaultRules, exists, err := evolveDefaultRules(boardID, events)
	if err != nil {
		return BoardChangeDefaultRulesState{}, err
	}
	if !exists {
		return BoardChangeDefaultRulesState{}, ErrBoardNotFound
	}
	return BoardChangeDefaultRulesState{DefaultRules: defaultRules}, nil
}

func EvolveBoardPublish(boardID ID, events []domain.RecordedEvent) (BoardPublishState, error) {
	status, err := existingStatus(boardID, events)
	return BoardPublishState{Status: status}, err
}

func EvolveBoardRetire(boardID ID, events []domain.RecordedEvent) (BoardRetireState, error) {
	status, err := existingStatus(boardID, events)
	return BoardRetireState{Status: status}, err
}

func EvolveBoardDelete(boardID ID, events []domain.RecordedEvent) (BoardDeleteState, error) {
	status, err := existingStatus(boardID, events)
	if err != nil {
		return BoardDeleteState{}, err
	}
	current, registered, err := evolveCurrentName(boardID, events)
	if err != nil {
		return BoardDeleteState{}, err
	}
	// 登録はボードと名前を 1 回で保存するので、ボードがあれば名前もある
	if !registered {
		return BoardDeleteState{}, ErrInvalidBoardNameState
	}
	return BoardDeleteState{Status: status, Name: current}, nil
}

// ライフサイクルの状態。ほかのリソースの判断も、ボードが使えるかを読むのに使う（スターターセットに新しく割り当てる等）。
// 登録していない・削除したなら exists が false
func EvolveBoardLifecycleStatus(boardID ID, events []domain.RecordedEvent) (Status, bool, error) {
	var status Status
	registered, deleted := false, false
	tag := BoardLifecycleTag(boardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidBoardState
		}
		switch recorded.Event.(type) {
		case *BoardRegisteredEvent:
			if registered {
				return "", false, ErrInvalidBoardState
			}
			status, registered = StatusDraft, true
		case *BoardPublishedEvent:
			if !registered {
				return "", false, ErrInvalidBoardState
			}
			next, _, err := status.Publish()
			if err != nil {
				return "", false, err
			}
			status = next
		case *BoardRetiredEvent:
			if !registered {
				return "", false, ErrInvalidBoardState
			}
			next, _, err := status.Retire()
			if err != nil {
				return "", false, err
			}
			status = next
		case *BoardDeletedEvent:
			if !registered {
				return "", false, ErrInvalidBoardState
			}
			deleted = true
		default:
			return "", false, ErrInvalidBoardState
		}
	}
	return status, registered && !deleted, nil
}

func existingStatus(boardID ID, events []domain.RecordedEvent) (Status, error) {
	status, exists, err := EvolveBoardLifecycleStatus(boardID, events)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrBoardNotFound
	}
	return status, nil
}

// レイアウトのタグを持つイベントだけを当てて、今のレイアウトを作る。登録していない・削除したなら exists が false
func evolveLayout(boardID ID, events []domain.RecordedEvent) (Layout, bool, error) {
	var layout Layout
	registered, deleted := false, false
	tag := BoardLayoutSpecTag(boardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return Layout{}, false, ErrInvalidBoardState
		}
		switch e := recorded.Event.(type) {
		case *BoardRegisteredEvent:
			if registered {
				return Layout{}, false, ErrInvalidBoardState
			}
			// 範囲を確かめない（範囲を後で下げても、保存済みのボードを読み直せるように）
			layout, registered = EmptyLayout(Size{Width: e.Width, Height: e.Height}), true
		case *BoardLayoutChangedEvent:
			if !registered {
				return Layout{}, false, ErrInvalidBoardState
			}
			next, err := applyLayoutChange(layout, e)
			if err != nil {
				return Layout{}, false, err
			}
			layout = next
		case *BoardDeletedEvent:
			if !registered {
				return Layout{}, false, ErrInvalidBoardState
			}
			deleted = true
		default:
			return Layout{}, false, ErrInvalidBoardState
		}
	}
	return layout, registered && !deleted, nil
}

// 既定のルールのタグを持つイベントだけを当てて、今の既定のルールを作る。登録していない・削除したなら exists が false
func evolveDefaultRules(boardID ID, events []domain.RecordedEvent) (DefaultRules, bool, error) {
	var defaultRules DefaultRules
	registered, deleted := false, false
	tag := BoardDefaultRulesSpecTag(boardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return DefaultRules{}, false, ErrInvalidBoardState
		}
		switch e := recorded.Event.(type) {
		case *BoardRegisteredEvent:
			if registered {
				return DefaultRules{}, false, ErrInvalidBoardState
			}
			defaultRules, registered = e.DefaultRules, true
		case *BoardDefaultRulesChangedEvent:
			if !registered {
				return DefaultRules{}, false, ErrInvalidBoardState
			}
			defaultRules = e.DefaultRules
		case *BoardDeletedEvent:
			if !registered {
				return DefaultRules{}, false, ErrInvalidBoardState
			}
			deleted = true
		default:
			return DefaultRules{}, false, ErrInvalidBoardState
		}
	}
	return defaultRules, registered && !deleted, nil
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
