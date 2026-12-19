package query

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// presentation 層に read model の作りを見せず、表示に要る値だけを返す。presentation 層が Type で Creature・Item・Spell の型に振り分ける
type Card struct {
	ID           uuid.UUID
	Type         readmodel.CardType
	Name         string
	Availability readmodel.Availability
	Publication  readmodel.Publication
	Cost         int
	// 希少度（readmodel.CardMetadata.Rarity の値）
	Rarity string
	// クリーチャーだけの性能（クリーチャー以外は nil）
	Creature *readmodel.CreatureMetadata
	// アイテムだけの性能（アイテム以外は nil）
	Item *readmodel.ItemMetadata
	// スペルだけの性能（スペル以外は nil）
	Spell *readmodel.SpellMetadata
	// 画面が変える操作の入力に渡す値。カードのタグが付いた最後のイベントの位置
	Revision     int64
	RegisteredAt time.Time
	UpdatedAt    time.Time
	// 操作したオペレーターの公開 ID。GraphQL にはまだ出さない（オペレーターの read model と、何を見せるかが決まっていないため）
	RegisteredBy uuid.UUID
	UpdatedBy    uuid.UUID
}

// クリーチャーが持てる効果の種類（effect.Kind の値。選べる効果の表は card に 1 つだけ置き、画面に書き写さないため。core#178）
func CreatureAllowedEffectKinds() []string {
	kinds := card.CreatureAllowedEffectKinds()
	values := make([]string, len(kinds))
	for i, kind := range kinds {
		values[i] = kind.String()
	}
	return values
}

// その分類のアイテムが持てる効果の種類（effect.Kind の値。選べる効果の表は card に 1 つだけ置き、画面に書き写さないため。core#177）。
// 知らない分類は read model の不整合なので誤りにする
func ItemAllowedEffectKinds(category string) ([]string, error) {
	value, err := card.NewItemCategory(category)
	if err != nil {
		return nil, err
	}
	kinds := card.ItemAllowedEffectKinds(value)
	values := make([]string, len(kinds))
	for i, kind := range kinds {
		values[i] = kind.String()
	}
	return values, nil
}

// カードの一覧と同じ並び（種類 → 正規化した名前 → 公開 ID）で比べる。read model を読まずに並べる場面
// （デッキのカード）でも、一覧と同じ順にするため（並べ方の決まりを presentation 層・studio に書き写さない）
func CompareCards(a, b Card) int {
	return cmp.Or(
		cmp.Compare(a.Type, b.Type),
		strings.Compare(domain.NormalizeName(a.Name), domain.NormalizeName(b.Name)),
		strings.Compare(a.ID.String(), b.ID.String()),
	)
}

// Types・Availabilities・Publications が nil なら絞り込まない。空のリストは入力の誤り（何も選ばないのは、0 件を返すより選び忘れと考える）
type CardFilter struct {
	NameContains   *string
	Types          []readmodel.CardType
	Availabilities []readmodel.Availability
	Publications   []readmodel.Publication
}

// 並び順（種類 → 正規化した名前 → 公開 ID）の位置。項目名を 1 文字にするのは、URL に載ったときに短くするため
type CardListCursor struct {
	CardType readmodel.CardType `json:"t"`
	SortName string             `json:"n"`
	CardID   uuid.UUID          `json:"i"`
}

func (c CardListCursor) Validate() error {
	if c.CardType < readmodel.CardTypeCreature || c.CardType > readmodel.CardTypeSpell {
		return errors.New("card type is out of range")
	}
	if c.SortName == "" || c.CardID == uuid.Nil {
		return errors.New("sort name and card id are required")
	}
	return nil
}

// 読み出しの関数に渡す条件。値は application 層で確かめ・正規化した後のもの（LIKE の記号のエスケープは SQL の都合なので読み出しの関数がする）
type ListCardsCondition struct {
	Types          []readmodel.CardType
	Availabilities []readmodel.Availability
	Publications   []readmodel.Publication
	NameContains   string
	After          *CardListCursor
	Limit          int
}

type CardListRow struct {
	Card   Card
	Cursor CardListCursor
}

type ListCardsFunc func(ctx context.Context, condition ListCardsCondition) ([]CardListRow, error)

// 公開 ID でまとめて引く。無いカードは結果に含めない
type GetCardsFunc func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Card, error)

type CardHandler struct {
	listCards ListCardsFunc
	getCards  GetCardsFunc
}

func NewCardHandler(listCards ListCardsFunc, getCards GetCardsFunc) *CardHandler {
	return &CardHandler{listCards: listCards, getCards: getCards}
}

// 無いカードは結果に含めない
func (q *CardHandler) Get(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Card, error) {
	return q.getCards(ctx, ids)
}

// 入力の誤りは input.Errors。項目名は GraphQL の引数・入力の項目名（入れ子は filter.nameContains のように . でつなぐ）
func (q *CardHandler) List(ctx context.Context, filter CardFilter, first *int, after *string) (pagination.Connection[Card], error) {
	condition, err := q.condition(filter, first, after)
	if err != nil {
		return pagination.Connection[Card]{}, err
	}
	rows, err := q.listCards(ctx, condition.list)
	if err != nil {
		return pagination.Connection[Card]{}, err
	}
	rowConnection, err := pagination.BuildConnection(rows, condition.page, func(row CardListRow) CardListCursor {
		return row.Cursor
	})
	if err != nil {
		return pagination.Connection[Card]{}, err
	}
	connection := pagination.Connection[Card]{Edges: make([]pagination.Edge[Card], 0, len(rowConnection.Edges)), PageInfo: rowConnection.PageInfo}
	for _, edge := range rowConnection.Edges {
		connection.Edges = append(connection.Edges, pagination.Edge[Card]{Node: edge.Node.Card, Cursor: edge.Cursor})
	}
	return connection, nil
}

type cardListCondition struct {
	page pagination.Condition[CardListCursor]
	list ListCardsCondition
}

// 誤りは最初の 1 つで止めず、まとめて返す
func (q *CardHandler) condition(filter CardFilter, first *int, after *string) (cardListCondition, error) {
	invalid := input.Errors{}
	page, err := pagination.NewCondition[CardListCursor](first, after)
	if errors.Is(err, pagination.ErrFirstOutOfRange) {
		invalid = append(invalid, &input.OutOfRange{Field: "first", Min: pagination.MinFirst, Max: pagination.MaxFirst})
	}
	if errors.Is(err, pagination.ErrInvalidCursor) {
		invalid = append(invalid, &input.InvalidFormat{Field: "after"})
	}
	if err != nil && len(invalid) == 0 {
		return cardListCondition{}, err
	}
	nameContains, nameErr := normalizeNameContains(filter.NameContains, card.MaxNameLength)
	if nameErr != nil {
		invalid = append(invalid, nameErr)
	}
	if filter.Types != nil && len(filter.Types) == 0 {
		invalid = append(invalid, &input.Required{Field: "filter.types"})
	}
	if filter.Availabilities != nil && len(filter.Availabilities) == 0 {
		invalid = append(invalid, &input.Required{Field: "filter.availabilities"})
	}
	if filter.Publications != nil && len(filter.Publications) == 0 {
		invalid = append(invalid, &input.Required{Field: "filter.publications"})
	}
	if len(invalid) > 0 {
		return cardListCondition{}, invalid
	}
	list := ListCardsCondition{Types: filter.Types, Availabilities: filter.Availabilities, Publications: filter.Publications,
		NameContains: nameContains, After: page.After, Limit: page.FetchLimit()}
	return cardListCondition{page: page, list: list}, nil
}

// 名前と同じく、長さは正規化する前の値で数え、比べるのは重複の判定と同じ正規化をした値（domain.NormalizeName）。
// 上限（探す対象の名前の長さの上限）を超える値で探しても必ず 0 件になるため、入力の誤りにする
func normalizeNameContains(value *string, maxLength int) (string, input.Error) {
	if value == nil {
		return "", nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return "", &input.Required{Field: "filter.nameContains"}
	}
	if utf8.RuneCountInString(trimmed) > maxLength {
		return "", &input.TooLong{Field: "filter.nameContains", Max: maxLength}
	}
	return domain.NormalizeName(trimmed), nil
}
