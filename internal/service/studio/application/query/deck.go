package query

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 公開 ID に当たるプリセットデッキが read model に無い（無い・削除した・まだ投影されていない）
var ErrPresetDeckNotFound = errors.New("query: preset deck not found")

// 公開 ID に当たる NPC のデッキが read model に無い（ErrPresetDeckNotFound と同じ）
var ErrNPCDeckNotFound = errors.New("query: npc deck not found")

// プリセットデッキと NPC のデッキで共通。presentation 層に read model の作りを見せず、表示に要る値だけを返す
type Deck struct {
	ID           uuid.UUID
	Name         string
	Availability readmodel.Availability
	Publication  readmodel.Publication
	// 公開 ID の順。カード名・種類は持たない（presentation 層が CardHandler.Get で引く）
	Cards      []DeckCard
	TotalCount int
	// 画面が変える操作に渡す値（readmodel.DeckMetadata.Revision）
	Revision     int64
	RegisteredAt time.Time
	UpdatedAt    time.Time
	// 操作したオペレーターの公開 ID。GraphQL にはまだ出さない（オペレーターの read model と、何を見せるかが決まっていないため）
	RegisteredBy uuid.UUID
	UpdatedBy    uuid.UUID
}

type DeckCard struct {
	CardID uuid.UUID
	Count  int
}

// Availabilities・Publications が nil なら絞り込まない。空のリストは入力の誤り（CardFilter と同じ）
type DeckFilter struct {
	NameContains   *string
	Availabilities []readmodel.Availability
	Publications   []readmodel.Publication
}

// 並び順（正規化した名前 → 公開 ID）の位置。項目名を 1 文字にする理由は CardListCursor と同じ
type DeckListCursor struct {
	SortName string    `json:"n"`
	DeckID   uuid.UUID `json:"i"`
}

func (c DeckListCursor) Validate() error {
	if c.SortName == "" || c.DeckID == uuid.Nil {
		return errors.New("sort name and deck id are required")
	}
	return nil
}

// 読み出しの関数に渡す条件。値は application 層で確かめ・正規化した後のもの
type ListDecksCondition struct {
	NameContains   string
	Availabilities []readmodel.Availability
	Publications   []readmodel.Publication
	After          *DeckListCursor
	Limit          int
}

type DeckListRow struct {
	Deck   Deck
	Cursor DeckListCursor
}

type ListDecksFunc func(ctx context.Context, condition ListDecksCondition) ([]DeckListRow, error)

// 無ければ、デッキの種類ごとの「見つからない」（ErrPresetDeckNotFound・ErrNPCDeckNotFound）
type GetDeckFunc func(ctx context.Context, id uuid.UUID) (Deck, error)

type PresetDeckHandler struct {
	listDecks ListDecksFunc
	getDeck   GetDeckFunc
}

func NewPresetDeckHandler(listDecks ListDecksFunc, getDeck GetDeckFunc) *PresetDeckHandler {
	return &PresetDeckHandler{listDecks: listDecks, getDeck: getDeck}
}

// 入力の誤りは input.Errors（まとめて返す）。項目名は GraphQL の引数・入力の項目名
func (q *PresetDeckHandler) List(ctx context.Context, filter DeckFilter, first *int, after *string) (pagination.Connection[Deck], error) {
	return listDecks(ctx, q.listDecks, presetdeck.MaxNameLength, filter, first, after)
}

// 無ければ ErrPresetDeckNotFound
func (q *PresetDeckHandler) Get(ctx context.Context, id uuid.UUID) (Deck, error) {
	return q.getDeck(ctx, id)
}

type NPCDeckHandler struct {
	listDecks ListDecksFunc
	getDeck   GetDeckFunc
}

func NewNPCDeckHandler(listDecks ListDecksFunc, getDeck GetDeckFunc) *NPCDeckHandler {
	return &NPCDeckHandler{listDecks: listDecks, getDeck: getDeck}
}

// 入力の誤りは PresetDeckHandler.List と同じ
func (q *NPCDeckHandler) List(ctx context.Context, filter DeckFilter, first *int, after *string) (pagination.Connection[Deck], error) {
	return listDecks(ctx, q.listDecks, npcdeck.MaxNameLength, filter, first, after)
}

// 無ければ ErrNPCDeckNotFound
func (q *NPCDeckHandler) Get(ctx context.Context, id uuid.UUID) (Deck, error) {
	return q.getDeck(ctx, id)
}

func listDecks(
	ctx context.Context, list ListDecksFunc, maxNameLength int, filter DeckFilter, first *int, after *string,
) (pagination.Connection[Deck], error) {
	invalid := input.Errors{}
	page, err := pagination.NewCondition[DeckListCursor](first, after)
	if errors.Is(err, pagination.ErrFirstOutOfRange) {
		invalid = append(invalid, &input.OutOfRange{Field: "first", Min: pagination.MinFirst, Max: pagination.MaxFirst})
	}
	if errors.Is(err, pagination.ErrInvalidCursor) {
		invalid = append(invalid, &input.InvalidFormat{Field: "after"})
	}
	if err != nil && len(invalid) == 0 {
		return pagination.Connection[Deck]{}, err
	}
	nameContains, nameErr := normalizeNameContains(filter.NameContains, maxNameLength)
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
		return pagination.Connection[Deck]{}, invalid
	}
	rows, err := list(ctx, ListDecksCondition{NameContains: nameContains, Availabilities: filter.Availabilities, Publications: filter.Publications,
		After: page.After, Limit: page.FetchLimit()})
	if err != nil {
		return pagination.Connection[Deck]{}, err
	}
	rowConnection, err := pagination.BuildConnection(rows, page, func(row DeckListRow) DeckListCursor {
		return row.Cursor
	})
	if err != nil {
		return pagination.Connection[Deck]{}, err
	}
	connection := pagination.Connection[Deck]{Edges: make([]pagination.Edge[Deck], 0, len(rowConnection.Edges)), PageInfo: rowConnection.PageInfo}
	for _, edge := range rowConnection.Edges {
		connection.Edges = append(connection.Edges, pagination.Edge[Deck]{Node: edge.Node.Deck, Cursor: edge.Cursor})
	}
	return connection, nil
}
