package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

type StudioRuleReader struct{}

func NewStudioRuleReader() *StudioRuleReader {
	return &StudioRuleReader{}
}

// 並べ方と続きの取り方は GameRuleReader.List と同じ
func (r *StudioRuleReader) List(ctx context.Context, condition query.ListRulesCondition) ([]query.StudioRuleListRow, error) {
	rows, err := listRuleRows(ctx, "studio_rules", "studio_rule_id", condition)
	if err != nil {
		return nil, err
	}
	result := make([]query.StudioRuleListRow, 0, len(rows))
	for _, row := range rows {
		studioRule, err := studioRuleFromMetadata(row.id, row.metadata)
		if err != nil {
			return nil, err
		}
		cursor := query.RuleListCursor{SortName: row.sortName, RuleID: row.id}
		result = append(result, query.StudioRuleListRow{StudioRule: studioRule, Cursor: cursor})
	}
	return result, nil
}

// 無ければ query.ErrStudioRuleNotFound
func (r *StudioRuleReader) Get(ctx context.Context, id uuid.UUID) (query.StudioRule, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.StudioRule{}, err
	}
	row, err := models.FindStudioRule(ctx, exec, id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.StudioRule{}, query.ErrStudioRuleNotFound
	}
	if err != nil {
		return query.StudioRule{}, err
	}
	return studioRuleFromMetadata(id, row.Metadata)
}

func studioRuleFromMetadata(id uuid.UUID, raw []byte) (query.StudioRule, error) {
	metadata, err := unmarshalRuleMetadata[readmodel.StudioRuleMetadata]("studio_rules", id, raw)
	if err != nil {
		return query.StudioRule{}, err
	}
	return query.StudioRule{ID: id, Name: metadata.Name, Revision: metadata.Revision, BoardSpec: metadata.BoardSpec}, nil
}
