package query

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 公開 ID に当たるボードが read model に無い（無い・削除した・まだ投影されていない）
var ErrBoardNotFound = errors.New("query: board not found")

// presentation 層に read model の作りを見せず、表示に要る値だけを返す。マスは y → x、つながりと対は a → b の順。
// 一覧の要素にもマスとつながりを持たせる（最大 32×32 でも 1 ページ 100 件までなので、別に引き直す仕組みは作らない）
type Board struct {
	ID           uuid.UUID
	Name         string
	Availability readmodel.Availability
	Publication  readmodel.Publication
	Width        int
	Height       int
	// 置いてあるマスだけ（置いていない座標は含まない）
	Tiles        []readmodel.BoardTile
	Connections  []readmodel.BoardConnection
	Pairs        []readmodel.BoardPair
	DefaultRules readmodel.BoardDefaultRules
	TileCounts   readmodel.BoardTileCounts
	// 公開できない理由（空なら目安を満たす）。投影が計算して持つ値をそのまま返す
	PublishProblems []readmodel.BoardPublishProblem
	// 画面が変える操作に渡す値（readmodel.BoardMetadata.Revision）
	Revision     int64
	RegisteredAt time.Time
	UpdatedAt    time.Time
	// 操作したオペレーターの公開 ID。GraphQL にはまだ出さない（オペレーターの read model と、何を見せるかが決まっていないため）
	RegisteredBy uuid.UUID
	UpdatedBy    uuid.UUID
}

// ボードの幅・高さに選べる範囲（両端を含む）
type BoardSizeRange struct {
	Min int
	Max int
}

// Availabilities・Publications が nil なら絞り込まない。空のリストは入力の誤り（CardFilter と同じ）
type BoardFilter struct {
	NameContains   *string
	Availabilities []readmodel.Availability
	Publications   []readmodel.Publication
}

// 並び順（正規化した名前 → 公開 ID）の位置。項目名を 1 文字にする理由は CardListCursor と同じ
type BoardListCursor struct {
	SortName string    `json:"n"`
	BoardID  uuid.UUID `json:"i"`
}

func (c BoardListCursor) Validate() error {
	if c.SortName == "" || c.BoardID == uuid.Nil {
		return errors.New("sort name and board id are required")
	}
	return nil
}

// 読み出しの関数に渡す条件。値は application 層で確かめ・正規化した後のもの
type ListBoardsCondition struct {
	NameContains   string
	Availabilities []readmodel.Availability
	Publications   []readmodel.Publication
	After          *BoardListCursor
	Limit          int
}

type BoardListRow struct {
	Board  Board
	Cursor BoardListCursor
}

type ListBoardsFunc func(ctx context.Context, condition ListBoardsCondition) ([]BoardListRow, error)

// 無ければ ErrBoardNotFound
type GetBoardFunc func(ctx context.Context, id uuid.UUID) (Board, error)

// ボードのコマンドが確かめるのと同じ「デフォルト」のルールのボードの spec を読む（command.StudioRuleHandler.GetDefault）。
// read model の studio_rules から読まないのは、画面が見せる範囲とコマンドが確かめる範囲を、投影の遅れで食い違わせないため
type GetDefaultBoardSpecFunc func(ctx context.Context) (studiorule.BoardSpec, error)

type BoardHandler struct {
	listBoards          ListBoardsFunc
	getBoard            GetBoardFunc
	getDefaultBoardSpec GetDefaultBoardSpecFunc
}

func NewBoardHandler(listBoards ListBoardsFunc, getBoard GetBoardFunc, getDefaultBoardSpec GetDefaultBoardSpecFunc) *BoardHandler {
	return &BoardHandler{listBoards: listBoards, getBoard: getBoard, getDefaultBoardSpec: getDefaultBoardSpec}
}

// 入力の誤りは input.Errors（まとめて返す）。項目名は GraphQL の引数・入力の項目名
func (q *BoardHandler) List(ctx context.Context, filter BoardFilter, first *int, after *string) (pagination.Connection[Board], error) {
	invalid := input.Errors{}
	page, err := pagination.NewCondition[BoardListCursor](first, after)
	if errors.Is(err, pagination.ErrFirstOutOfRange) {
		invalid = append(invalid, &input.OutOfRange{Field: "first", Min: pagination.MinFirst, Max: pagination.MaxFirst})
	}
	if errors.Is(err, pagination.ErrInvalidCursor) {
		invalid = append(invalid, &input.InvalidFormat{Field: "after"})
	}
	if err != nil && len(invalid) == 0 {
		return pagination.Connection[Board]{}, err
	}
	nameContains, nameErr := normalizeNameContains(filter.NameContains, board.MaxNameLength)
	if nameErr != nil {
		invalid = append(invalid, nameErr)
	}
	if filter.Availabilities != nil && len(filter.Availabilities) == 0 {
		invalid = append(invalid, &input.Required{Field: "filter.availabilities"})
	}
	if filter.Publications != nil && len(filter.Publications) == 0 {
		invalid = append(invalid, &input.Required{Field: "filter.publications"})
	}
	if len(invalid) > 0 {
		return pagination.Connection[Board]{}, invalid
	}
	rows, err := q.listBoards(ctx, ListBoardsCondition{NameContains: nameContains, Availabilities: filter.Availabilities, Publications: filter.Publications,
		After: page.After, Limit: page.FetchLimit()})
	if err != nil {
		return pagination.Connection[Board]{}, err
	}
	rowConnection, err := pagination.BuildConnection(rows, page, func(row BoardListRow) BoardListCursor {
		return row.Cursor
	})
	if err != nil {
		return pagination.Connection[Board]{}, err
	}
	connection := pagination.Connection[Board]{Edges: make([]pagination.Edge[Board], 0, len(rowConnection.Edges)), PageInfo: rowConnection.PageInfo}
	for _, edge := range rowConnection.Edges {
		connection.Edges = append(connection.Edges, pagination.Edge[Board]{Node: edge.Node.Board, Cursor: edge.Cursor})
	}
	return connection, nil
}

// 無ければ ErrBoardNotFound
func (q *BoardHandler) Get(ctx context.Context, id uuid.UUID) (Board, error) {
	return q.getBoard(ctx, id)
}

// ボードによらない値なので、ボードの行には持たず、読むたびにルールから引く
func (q *BoardHandler) SizeRange(ctx context.Context) (BoardSizeRange, error) {
	spec, err := q.getDefaultBoardSpec(ctx)
	if err != nil {
		return BoardSizeRange{}, err
	}
	return BoardSizeRange{Min: spec.Size.MinSize.Int(), Max: spec.Size.MaxSize.Int()}, nil
}
