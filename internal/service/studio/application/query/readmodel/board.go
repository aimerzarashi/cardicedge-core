package readmodel

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// boards.status の値。domain の board.Status を使わない理由は CardStatus と同じ
type BoardStatus string

const (
	BoardStatusDraft     BoardStatus = "draft"
	BoardStatusPublished BoardStatus = "published"
	BoardStatusRetired   BoardStatus = "retired"
)

// DB の status など、外から来た値を状態にする
func NewBoardStatus(value string) (BoardStatus, error) {
	status := BoardStatus(value)
	switch status {
	case BoardStatusDraft, BoardStatusPublished, BoardStatusRetired:
		return status, nil
	default:
		return "", fmt.Errorf("readmodel: unknown board status: %q", value)
	}
}

// 値は domain の board.TileKind と同じ。domain の型を使わない理由は BoardStatus と同じ
type BoardTileKind string

const (
	BoardTileKindLand         BoardTileKind = "land"
	BoardTileKindBase         BoardTileKind = "base"
	BoardTileKindCheckpoint   BoardTileKind = "checkpoint"
	BoardTileKindWarp         BoardTileKind = "warp"
	BoardTileKindBridge       BoardTileKind = "bridge"
	BoardTileKindSanctuary    BoardTileKind = "sanctuary"
	BoardTileKindShrine       BoardTileKind = "shrine"
	BoardTileKindProphecyShop BoardTileKind = "prophecy_shop"
	BoardTileKindCardShop     BoardTileKind = "card_shop"
)

// 土地の属性。値は domain の element.Land と同じ
type BoardTileElement string

const (
	BoardTileElementFire    BoardTileElement = "fire"
	BoardTileElementEarth   BoardTileElement = "earth"
	BoardTileElementWater   BoardTileElement = "water"
	BoardTileElementWind    BoardTileElement = "wind"
	BoardTileElementNeutral BoardTileElement = "neutral"
	BoardTileElementMulti   BoardTileElement = "multi"
)

type BoardDefaultRules struct {
	TargetMagic          int `json:"target_magic"`
	StartingMagic        int `json:"starting_magic"`
	LapBonus             int `json:"lap_bonus"`
	CheckpointBonus      int `json:"checkpoint_bonus"`
	RoundLimit           int `json:"round_limit"`
	DiceMin              int `json:"dice_min"`
	DiceMax              int `json:"dice_max"`
	BaseLandValue        int `json:"base_land_value"`
	LapBonusPerTerritory int `json:"lap_bonus_per_territory"`
}

func toBoardDefaultRules(rules board.DefaultRules) BoardDefaultRules {
	return BoardDefaultRules{
		TargetMagic: rules.TargetMagic, StartingMagic: rules.StartingMagic, LapBonus: rules.LapBonus, CheckpointBonus: rules.CheckpointBonus,
		RoundLimit: rules.RoundLimit, DiceMin: rules.DiceMin, DiceMax: rules.DiceMax, BaseLandValue: rules.BaseLandValue,
		LapBonusPerTerritory: rules.LapBonusPerTerritory,
	}
}

// 種類ごとと属性ごとのマスの数。属性は土地だけが持つので、属性の数の和が土地の数になる。
// studio は core が返した一覧を画面で絞り込まない決まりなので、画面が使う数は投影のときに数えて持つ
type BoardTileCounts struct {
	Land         int `json:"land"`
	Base         int `json:"base"`
	Checkpoint   int `json:"checkpoint"`
	Fire         int `json:"fire"`
	Earth        int `json:"earth"`
	Water        int `json:"water"`
	Wind         int `json:"wind"`
	Neutral      int `json:"neutral"`
	Multi        int `json:"multi"`
	Warp         int `json:"warp"`
	Bridge       int `json:"bridge"`
	Sanctuary    int `json:"sanctuary"`
	Shrine       int `json:"shrine"`
	ProphecyShop int `json:"prophecy_shop"`
	CardShop     int `json:"card_shop"`
}

func countBoardTiles(tiles []BoardTile) BoardTileCounts {
	var counts BoardTileCounts
	kinds := map[BoardTileKind]*int{
		BoardTileKindLand: &counts.Land, BoardTileKindBase: &counts.Base, BoardTileKindCheckpoint: &counts.Checkpoint,
		BoardTileKindWarp: &counts.Warp, BoardTileKindBridge: &counts.Bridge, BoardTileKindSanctuary: &counts.Sanctuary,
		BoardTileKindShrine: &counts.Shrine, BoardTileKindProphecyShop: &counts.ProphecyShop, BoardTileKindCardShop: &counts.CardShop,
	}
	elements := map[BoardTileElement]*int{
		BoardTileElementFire: &counts.Fire, BoardTileElementEarth: &counts.Earth, BoardTileElementWater: &counts.Water,
		BoardTileElementWind: &counts.Wind, BoardTileElementNeutral: &counts.Neutral, BoardTileElementMulti: &counts.Multi,
	}
	for _, tile := range tiles {
		if count, ok := kinds[tile.Kind]; ok {
			*count++
		}
		if count, ok := elements[tile.Element]; ok {
			*count++
		}
	}
	return counts
}

// 種類は domain の board.PublishProblemKind の値と同じ
type BoardPublishProblemKind string

const (
	BoardPublishProblemBaseCount        BoardPublishProblemKind = "base_count"
	BoardPublishProblemNoCheckpoint     BoardPublishProblemKind = "no_checkpoint"
	BoardPublishProblemUnreachableTiles BoardPublishProblemKind = "unreachable_tiles"
	BoardPublishProblemUnpairedTiles    BoardPublishProblemKind = "unpaired_tiles"
)

// Positions は関わるマスの座標で、無い理由でも空の並び（JSON を [] にする）
type BoardPublishProblem struct {
	Kind      BoardPublishProblemKind `json:"kind"`
	Positions []BoardPosition         `json:"positions"`
}

type BoardPosition struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func NewBoardPosition(x, y int) BoardPosition {
	return BoardPosition{X: x, Y: y}
}

// 並べ方は domain の board.Position.Compare と同じ y → x
func (p BoardPosition) compare(other BoardPosition) int {
	return cmp.Or(cmp.Compare(p.Y, other.Y), cmp.Compare(p.X, other.X))
}

func toBoardPosition(pos board.Position) BoardPosition {
	return BoardPosition{X: pos.X.Int(), Y: pos.Y.Int()}
}

// 判定を domain の board.CheckReadiness に任せるため、domain の座標に戻す
func (p BoardPosition) toDomain() board.Position {
	x, xErr := board.NewX(p.X)
	y, yErr := board.NewY(p.Y)
	if xErr != nil || yErr != nil {
		// 座標は検査済みのイベントから作った値なので、ここに来るのはコードの誤り。黙って直さずに止める
		panic(fmt.Sprintf("readmodel: board position %v: %v %v", p, xErr, yErr))
	}
	return board.Position{X: x, Y: y}
}

// Element は土地のときだけ値があり、そうでなければ省く
type BoardTile struct {
	X       int              `json:"x"`
	Y       int              `json:"y"`
	Kind    BoardTileKind    `json:"kind"`
	Element BoardTileElement `json:"element,omitempty"`
}

func (t BoardTile) position() BoardPosition {
	return BoardPosition{X: t.X, Y: t.Y}
}

func toBoardTile(tile board.Tile) BoardTile {
	return BoardTile{
		X: tile.Position.X.Int(), Y: tile.Position.Y.Int(), Kind: BoardTileKind(tile.Kind), Element: BoardTileElement(tile.Element),
	}
}

// A は並べ方の小さい方（domain の board.Connection が A にそろえた値をそのまま写す）
type BoardConnection struct {
	A BoardPosition `json:"a"`
	B BoardPosition `json:"b"`
}

func (c BoardConnection) compare(other BoardConnection) int {
	return cmp.Or(c.A.compare(other.A), c.B.compare(other.B))
}

// A は並べ方の小さい方（domain の board.Pair と同じ）
type BoardPair struct {
	A BoardPosition `json:"a"`
	B BoardPosition `json:"b"`
}

func (p BoardPair) compare(other BoardPair) int {
	return cmp.Or(p.A.compare(other.A), p.B.compare(other.B))
}

// boards の 1 行。個別の列（SortName・Status）は並べ替え・絞り込み用、Metadata は表示用
type Board struct {
	BoardID  uuid.UUID
	SortName string
	Status   BoardStatus
	Metadata BoardMetadata
	// イベントはオペレーターを内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	RegisteredBy operator.ID
	UpdatedBy    operator.ID
	// ボードが削除された。DB には持たず、投影が行を消すかを決めるのに使う
	Deleted bool
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）。マスは y → x、つながりと対は a → b の順
type BoardMetadata struct {
	ID     uuid.UUID   `json:"id"`
	Name   string      `json:"name"`
	Status BoardStatus `json:"status"`
	// 画面が変える操作に渡す値。ボードのタグか、そのボードの名前の名簿のイベントの最後の位置（domain_events.id）。
	// コマンドは操作ごとに違うタグを読んで比べるので、どのイベントでも進める
	Revision     int64             `json:"revision"`
	Width        int               `json:"width"`
	Height       int               `json:"height"`
	Tiles        []BoardTile       `json:"tiles"`
	Connections  []BoardConnection `json:"connections"`
	Pairs        []BoardPair       `json:"pairs"`
	DefaultRules BoardDefaultRules `json:"default_rules"`
	TileCounts   BoardTileCounts   `json:"tile_counts"`
	// 公開できない理由（空なら目安を満たす）。レイアウトが変わるたびに投影が計算し直し、読むときは計算しない。
	// 公開の操作では確かめないので、公開中・使用不可のボードにも理由がありうる
	PublishProblems []BoardPublishProblem `json:"publish_problems"`
	RegisteredAt    time.Time             `json:"registered_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
	// 投影では空のまま。書くときに repository が RegisteredBy・UpdatedBy から公開 ID を入れる
	RegisteredBy uuid.UUID `json:"registered_by"`
	UpdatedBy    uuid.UUID `json:"updated_by"`
}

// ボードのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る。position はイベントの位置
func (state Board) Evolve(position int64, event domain.Event) Board {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *board.BoardRegisteredEvent:
		state = registeredBoard(e, position, occurredAt)
	case *board.BoardNameRegisteredEvent:
		// 名前は登録と同じ保存で書くので、日時も人も登録のものと同じ。revision は進める（名前の変更のコマンドが名簿の位置と比べるため）
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state.Metadata.Revision = position
	case *board.BoardNameChangedEvent:
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *board.BoardLayoutChangedEvent:
		state = state.layoutChanged(e).changed(position, occurredAt, e.ChangedByOperatorID)
	case *board.BoardDefaultRulesChangedEvent:
		state.Metadata.DefaultRules = toBoardDefaultRules(e.DefaultRules)
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *board.BoardPublishedEvent:
		state = state.changeStatus(BoardStatusPublished, position, occurredAt, e.PublishedByOperatorID)
	case *board.BoardRetiredEvent:
		state = state.changeStatus(BoardStatusRetired, position, occurredAt, e.RetiredByOperatorID)
	case *board.BoardDeletedEvent:
		state.Deleted = true
	}
	return state
}

// 名前は名簿のイベントで入る（登録のイベントは名前を持たない）
func registeredBoard(e *board.BoardRegisteredEvent, position int64, occurredAt time.Time) Board {
	return Board{
		BoardID: e.PublicID,
		Status:  BoardStatusDraft,
		Metadata: BoardMetadata{
			ID: e.PublicID, Status: BoardStatusDraft, Revision: position, Width: e.Width.Int(), Height: e.Height.Int(),
			Tiles: []BoardTile{}, Connections: []BoardConnection{}, Pairs: []BoardPair{},
			DefaultRules: toBoardDefaultRules(e.DefaultRules), PublishProblems: publishProblems(nil, nil, nil),
			RegisteredAt: occurredAt, UpdatedAt: occurredAt,
		},
		RegisteredBy: e.RegisteredByOperatorID,
		UpdatedBy:    e.RegisteredByOperatorID,
	}
}

// 今の並びを集合にして差分を当て、並べ直す。行から読み直した状態にも当てられるよう、作業用の集合は状態に持たない
func (state Board) layoutChanged(e *board.BoardLayoutChangedEvent) Board {
	tiles := make(map[BoardPosition]BoardTile, len(state.Metadata.Tiles))
	for _, tile := range state.Metadata.Tiles {
		tiles[tile.position()] = tile
	}
	connections := make(map[BoardConnection]struct{}, len(state.Metadata.Connections))
	for _, connection := range state.Metadata.Connections {
		connections[connection] = struct{}{}
	}
	pairs := make(map[BoardPair]struct{}, len(state.Metadata.Pairs))
	for _, pair := range state.Metadata.Pairs {
		pairs[pair] = struct{}{}
	}
	for _, pos := range e.RemovedTiles {
		delete(tiles, toBoardPosition(pos))
	}
	for _, tile := range slices.Concat(e.PlacedTiles, e.ChangedTiles) {
		tiles[toBoardPosition(tile.Position)] = toBoardTile(tile)
	}
	for _, connection := range e.Disconnected {
		delete(connections, BoardConnection{A: toBoardPosition(connection.A), B: toBoardPosition(connection.B)})
	}
	for _, connection := range e.Connected {
		connections[BoardConnection{A: toBoardPosition(connection.A), B: toBoardPosition(connection.B)}] = struct{}{}
	}
	for _, pair := range e.Unpaired {
		delete(pairs, BoardPair{A: toBoardPosition(pair.A), B: toBoardPosition(pair.B)})
	}
	for _, pair := range e.Paired {
		pairs[BoardPair{A: toBoardPosition(pair.A), B: toBoardPosition(pair.B)}] = struct{}{}
	}

	state.Metadata.Width = e.Size.Width.Int()
	state.Metadata.Height = e.Size.Height.Int()
	// 空でも nil にせず、JSON を [] にする（SortedFunc は空の集合から nil を返す）
	state.Metadata.Tiles = slices.AppendSeq(make([]BoardTile, 0, len(tiles)), maps.Values(tiles))
	slices.SortFunc(state.Metadata.Tiles, func(a, b BoardTile) int {
		return a.position().compare(b.position())
	})
	state.Metadata.Connections = slices.AppendSeq(make([]BoardConnection, 0, len(connections)), maps.Keys(connections))
	slices.SortFunc(state.Metadata.Connections, BoardConnection.compare)
	state.Metadata.Pairs = slices.AppendSeq(make([]BoardPair, 0, len(pairs)), maps.Keys(pairs))
	slices.SortFunc(state.Metadata.Pairs, BoardPair.compare)
	state.Metadata.TileCounts = countBoardTiles(state.Metadata.Tiles)
	state.Metadata.PublishProblems = publishProblems(state.Metadata.Tiles, state.Metadata.Connections, state.Metadata.Pairs)
	return state
}

// 判定は domain の board.CheckReadiness の 1 か所。理由の順は domain の Problems のまま。空でも nil にせず、JSON を [] にする
func publishProblems(tiles []BoardTile, connections []BoardConnection, pairs []BoardPair) []BoardPublishProblem {
	domainTiles := make([]board.Tile, len(tiles))
	for i, tile := range tiles {
		kind, err := board.NewTileKind(string(tile.Kind))
		if err != nil {
			// 種類は検査済みのイベントから作った値なので、ここに来るのはコードの誤り（toDomain と同じく止める）
			panic(fmt.Sprintf("readmodel: board tile at %v: %v", tile.position(), err))
		}
		domainTiles[i] = board.Tile{Position: tile.position().toDomain(), Kind: kind}
	}
	domainConnections := make([]board.Connection, len(connections))
	for i, connection := range connections {
		domainConnections[i] = board.NewConnection(connection.A.toDomain(), connection.B.toDomain())
	}
	domainPairs := make([]board.Pair, len(pairs))
	for i, pair := range pairs {
		domainPairs[i] = board.NewPair(pair.A.toDomain(), pair.B.toDomain())
	}
	problems := board.CheckReadiness(domainTiles, domainConnections, domainPairs).Problems()
	result := make([]BoardPublishProblem, len(problems))
	for i, problem := range problems {
		positions := make([]BoardPosition, len(problem.Positions))
		for j, pos := range problem.Positions {
			positions[j] = toBoardPosition(pos)
		}
		result[i] = BoardPublishProblem{Kind: BoardPublishProblemKind(problem.Kind), Positions: positions}
	}
	return result
}

func (state Board) changeStatus(status BoardStatus, position int64, occurredAt time.Time, by operator.ID) Board {
	state.Status = status
	state.Metadata.Status = status
	return state.changed(position, occurredAt, by)
}

// 変えた操作の位置・日時・人を残す
func (state Board) changed(position int64, occurredAt time.Time, by operator.ID) Board {
	state.Metadata.Revision = position
	state.Metadata.UpdatedAt = occurredAt
	state.UpdatedBy = by
	return state
}
