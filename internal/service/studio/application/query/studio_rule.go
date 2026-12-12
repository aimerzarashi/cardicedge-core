package query

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 起きる場面は ErrGameRuleNotFound と同じ
var ErrStudioRuleNotFound = errors.New("query: studio rule not found")

// presentation 層に read model の作りを見せず、表示に要る値だけを返す
type StudioRule struct {
	ID        uuid.UUID
	Name      string
	Revision  int64
	BoardSpec readmodel.StudioRuleBoardSpecMetadata
}

type StudioRuleListRow struct {
	StudioRule StudioRule
	Cursor     RuleListCursor
}

type ListStudioRulesFunc func(ctx context.Context, condition ListRulesCondition) ([]StudioRuleListRow, error)

// 無ければ ErrStudioRuleNotFound
type GetStudioRuleFunc func(ctx context.Context, id uuid.UUID) (StudioRule, error)

type StudioRuleHandler struct {
	list ListStudioRulesFunc
	get  GetStudioRuleFunc
}

func NewStudioRuleHandler(list ListStudioRulesFunc, get GetStudioRuleFunc) *StudioRuleHandler {
	return &StudioRuleHandler{list: list, get: get}
}

// 入力の誤りは GameRuleHandler.List と同じ
func (q *StudioRuleHandler) List(ctx context.Context, first *int, after *string) (pagination.Connection[StudioRule], error) {
	return listRules(first, after, func(condition ListRulesCondition) ([]StudioRuleListRow, error) {
		return q.list(ctx, condition)
	}, func(row StudioRuleListRow) (StudioRule, RuleListCursor) {
		return row.StudioRule, row.Cursor
	})
}

// 無ければ ErrStudioRuleNotFound
func (q *StudioRuleHandler) Get(ctx context.Context, id uuid.UUID) (StudioRule, error) {
	return q.get(ctx, id)
}
