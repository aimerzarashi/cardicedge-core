package board

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 変えても同じになる操作（同じレイアウト・同じ既定のルール・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

// 登録は、ボードの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）
func DecideBoardRegister(
	state BoardRegisterState, cmd BoardRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidBoardState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	width, err := NewWidth(cmd.Rules.Clamp(DefaultSize), cmd.Rules)
	if err != nil {
		return nil, err
	}
	height, err := NewHeight(cmd.Rules.Clamp(DefaultSize), cmd.Rules)
	if err != nil {
		return nil, err
	}
	return []domain.Event{
		&BoardRegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			BoardID:                cmd.BoardID,
			PublicID:               cmd.PublicID,
			Width:                  width,
			Height:                 height,
			DefaultRules:           InitialDefaultRules(),
			RegisteredByOperatorID: cmd.RegisteredByOperatorID,
		},
		&BoardNameRegisteredEvent{
			EventMeta: domain.NewEventMeta(now),
			Name:      cmd.Name,
			BoardID:   cmd.BoardID,
		},
	}, nil
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。公開できるかは、使うもの・選ぶものを
// 決めるときに確かめる。2026-12-12 オーナー。core#226）
func DecideBoardChangeLayout(
	state BoardChangeLayoutState, cmd BoardChangeLayoutCommand, now time.Time,
) ([]domain.Event, error) {
	event := diffLayout(state.Layout, cmd.Layout)
	if event == nil {
		return nil, nil
	}
	event.EventMeta = domain.NewEventMeta(now)
	event.BoardID = cmd.BoardID
	event.ChangedByOperatorID = cmd.ChangedByOperatorID
	return []domain.Event{event}, nil
}

// 状態を見ない理由は DecideBoardChangeLayout と同じ
func DecideBoardChangeDefaultRules(
	state BoardChangeDefaultRulesState, cmd BoardChangeDefaultRulesCommand, now time.Time,
) ([]domain.Event, error) {
	if state.DefaultRules == cmd.DefaultRules {
		return nil, nil
	}
	event := &BoardDefaultRulesChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		BoardID:             cmd.BoardID,
		DefaultRules:        cmd.DefaultRules,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 公開・使用不可はレイアウトを見ない（拠点・チェックポイント等の条件は、使うとき・選ぶときに確かめる。2026-12-12 オーナー。core#226）
func DecideBoardPublish(
	state BoardPublishState, cmd BoardPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &BoardPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		BoardID:               cmd.BoardID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideBoardRetire(
	state BoardRetireState, cmd BoardRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &BoardRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		BoardID:             cmd.BoardID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものはスターターセット・部屋から使われうるため）。名前も手放す
func DecideBoardDelete(
	state BoardDeleteState, cmd BoardDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &BoardDeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		BoardID:             cmd.BoardID,
		Name:                state.Name,
		DeletedByOperatorID: cmd.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 変わらなければ nil。マスの座標は map の順が決まらないため、Tiles・Connections・Pairs の並び（y → x、a → b）で比べて、
// 同じレイアウトの変更から同じイベントを作る。一覧は空でも nil にしない（payload の形を変更の中身によらずそろえるため）
func diffLayout(before, after Layout) *BoardLayoutChangedEvent {
	event := &BoardLayoutChangedEvent{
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
