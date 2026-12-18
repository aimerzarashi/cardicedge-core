package board

import (
	"maps"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 入力は変えた後の全体で、イベントの差分は Decide が前の状態と比べて作る。
// Layout は作る時点でレイアウトの決まりと、大きさの範囲（NewWidth・NewHeight が受け取る SizeRange）を守っている
type ChangeLayoutCommand struct {
	BoardID             ID
	Layout              Layout
	ChangedByOperatorID operator.ID
}

// レイアウト・公開・使用不可はそれぞれのタグだけを読む（互いに衝突させず、互いの revision も古くしない）。
// 書くのはレイアウトのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る
func (c ChangeLayoutCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.BoardID), LayoutSpecTag(c.BoardID)}
}

func (c ChangeLayoutCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeLayoutState struct {
	Lifecycle Lifecycle
	Layout    Layout
}

func (c ChangeLayoutCommand) Evolve(events []domain.RecordedEvent) (ChangeLayoutState, error) {
	lifecycle, err := EvolveLifecycle(c.BoardID, events)
	if err != nil {
		return ChangeLayoutState{}, err
	}
	layout, layoutErr := evolveLayout(c.BoardID, events)
	return ChangeLayoutState{Lifecycle: lifecycle, Layout: layout}, layoutErr
}

// レイアウトのタグを持つイベントだけを当てて、今のレイアウトを作る。登録していなければ空のレイアウト（有るかはライフサイクルで見る）
func evolveLayout(boardID ID, events []domain.RecordedEvent) (Layout, error) {
	var layout Layout
	registered := false
	tag := LayoutSpecTag(boardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			// 範囲を確かめない（範囲を後で下げても、保存済みのボードを読み直せるように）
			layout, registered = EmptyLayout(Size{Width: e.Width, Height: e.Height}), true
		case *LayoutChangedEvent:
			// 空の Layout の map には書けないので、登録の前の差分は止める（壊れた記録）
			if !registered {
				return Layout{}, ErrInvalidBoardState
			}
			next, err := applyLayoutChange(layout, e)
			if err != nil {
				return Layout{}, err
			}
			layout = next
		default:
			return Layout{}, ErrInvalidBoardState
		}
	}
	return layout, nil
}

// 差分を当てた結果も NewLayout の決まりで確かめる。保存済みのイベントが決まりを破る状態を作るなら、黙って受け入れず止める
func applyLayoutChange(before Layout, e *LayoutChangedEvent) (Layout, error) {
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

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。公開できるかは、使うもの・選ぶものを
// 決めるときに確かめる。2026-12-12 オーナー。core#226）。変えても同じになる操作（同じレイアウト）は、イベントを作らない
// （画面の revision を古くしないため）
func (c ChangeLayoutCommand) Decide(state ChangeLayoutState, now time.Time) ([]domain.Event, error) {
	if _, err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	event := diffLayout(state.Layout, c.Layout)
	if event == nil {
		return nil, nil
	}
	event.EventMeta = domain.NewEventMeta(now)
	event.BoardID = c.BoardID
	event.ChangedByOperatorID = c.ChangedByOperatorID
	return []domain.Event{event}, nil
}

// 変わらなければ nil。マスの座標は map の順が決まらないため、Tiles・Connections・Pairs の並び（y → x、a → b）で比べて、
// 同じレイアウトの変更から同じイベントを作る。一覧は空でも nil にしない（payload の形を変更の中身によらずそろえるため）
func diffLayout(before, after Layout) *LayoutChangedEvent {
	event := &LayoutChangedEvent{
		Size: after.size, PlacedTiles: []Tile{}, RemovedTiles: []Position{}, ChangedTiles: []Tile{},
		Connected: []Connection{}, Disconnected: []Connection{}, Paired: []Pair{}, Unpaired: []Pair{},
	}
	for _, tile := range after.Tiles() {
		previous, ok := before.tiles[tile.Position]
		switch {
		case !ok:
			event.PlacedTiles = append(event.PlacedTiles, tile)
		case previous != tile:
			event.ChangedTiles = append(event.ChangedTiles, tile)
		}
	}
	for _, tile := range before.Tiles() {
		if _, ok := after.tiles[tile.Position]; !ok {
			event.RemovedTiles = append(event.RemovedTiles, tile.Position)
		}
	}
	for _, connection := range after.Connections() {
		if _, ok := before.connections[connection]; !ok {
			event.Connected = append(event.Connected, connection)
		}
	}
	for _, connection := range before.Connections() {
		if _, ok := after.connections[connection]; !ok {
			event.Disconnected = append(event.Disconnected, connection)
		}
	}
	for _, pair := range after.Pairs() {
		if _, ok := before.pairs[pair]; !ok {
			event.Paired = append(event.Paired, pair)
		}
	}
	for _, pair := range before.Pairs() {
		if _, ok := after.pairs[pair]; !ok {
			event.Unpaired = append(event.Unpaired, pair)
		}
	}
	if before.size == after.size &&
		len(event.PlacedTiles) == 0 && len(event.RemovedTiles) == 0 && len(event.ChangedTiles) == 0 &&
		len(event.Connected) == 0 && len(event.Disconnected) == 0 &&
		len(event.Paired) == 0 && len(event.Unpaired) == 0 {
		return nil
	}
	return event
}
