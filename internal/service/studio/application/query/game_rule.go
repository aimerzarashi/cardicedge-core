package query

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 公開 ID に当たるルールが read model に無い（無い・まだ投影されていない）
var ErrGameRuleNotFound = errors.New("query: game rule not found")

// presentation 層に read model の作りを見せず、表示に要る値だけを返す
type GameRule struct {
	ID         uuid.UUID
	Name       string
	Revision   int64
	PlayerSpec readmodel.GameRulePlayerSpecMetadata
	MatchSpec  readmodel.GameRuleMatchSpecMetadata
}

// 並び順（正規化した名前 → 公開 ID）の位置。項目名を 1 文字にする理由は CardListCursor と同じ
type RuleListCursor struct {
	SortName string    `json:"n"`
	RuleID   uuid.UUID `json:"i"`
}

func (c RuleListCursor) Validate() error {
	if c.SortName == "" || c.RuleID == uuid.Nil {
		return errors.New("sort name and rule id are required")
	}
	return nil
}

// 読み出しの関数に渡す条件。ルールは数が少ないので絞り込みは持たない
type ListRulesCondition struct {
	After *RuleListCursor
	Limit int
}

type GameRuleListRow struct {
	GameRule GameRule
	Cursor   RuleListCursor
}

type ListGameRulesFunc func(ctx context.Context, condition ListRulesCondition) ([]GameRuleListRow, error)

// 無ければ ErrGameRuleNotFound
type GetGameRuleFunc func(ctx context.Context, id uuid.UUID) (GameRule, error)

type GameRuleHandler struct {
	list ListGameRulesFunc
	get  GetGameRuleFunc
}

func NewGameRuleHandler(list ListGameRulesFunc, get GetGameRuleFunc) *GameRuleHandler {
	return &GameRuleHandler{list: list, get: get}
}

// 入力の誤りは input.Errors（まとめて返す）。項目名は GraphQL の引数名
func (q *GameRuleHandler) List(ctx context.Context, first *int, after *string) (pagination.Connection[GameRule], error) {
	return listRules(first, after, func(condition ListRulesCondition) ([]GameRuleListRow, error) {
		return q.list(ctx, condition)
	}, func(row GameRuleListRow) (GameRule, RuleListCursor) {
		return row.GameRule, row.Cursor
	})
}

// 無ければ ErrGameRuleNotFound
func (q *GameRuleHandler) Get(ctx context.Context, id uuid.UUID) (GameRule, error) {
	return q.get(ctx, id)
}

// game_rules・studio_rules で共通のページ分け
func listRules[R, T any](
	first *int, after *string,
	list func(condition ListRulesCondition) ([]R, error), split func(row R) (T, RuleListCursor),
) (pagination.Connection[T], error) {
	page, err := pagination.NewCondition[RuleListCursor](first, after)
	switch {
	case errors.Is(err, pagination.ErrFirstOutOfRange):
		return pagination.Connection[T]{}, input.Errors{&input.OutOfRange{Field: "first", Min: pagination.MinFirst, Max: pagination.MaxFirst}}
	case errors.Is(err, pagination.ErrInvalidCursor):
		return pagination.Connection[T]{}, input.Errors{&input.InvalidFormat{Field: "after"}}
	case err != nil:
		return pagination.Connection[T]{}, err
	}
	rows, err := list(ListRulesCondition{After: page.After, Limit: page.FetchLimit()})
	if err != nil {
		return pagination.Connection[T]{}, err
	}
	rowConnection, err := pagination.BuildConnection(rows, page, func(row R) RuleListCursor {
		_, cursor := split(row)
		return cursor
	})
	if err != nil {
		return pagination.Connection[T]{}, err
	}
	connection := pagination.Connection[T]{Edges: make([]pagination.Edge[T], 0, len(rowConnection.Edges)), PageInfo: rowConnection.PageInfo}
	for _, edge := range rowConnection.Edges {
		node, _ := split(edge.Node)
		connection.Edges = append(connection.Edges, pagination.Edge[T]{Node: node, Cursor: edge.Cursor})
	}
	return connection, nil
}
