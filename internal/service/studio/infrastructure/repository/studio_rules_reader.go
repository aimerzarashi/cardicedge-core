package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/aarondl/sqlboiler/v4/queries/qm"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

type StudioRulesReader struct{}

func NewStudioRulesReader() *StudioRulesReader {
	return &StudioRulesReader{}
}

// 無ければ query.ErrStudioRulesNotProjected。名前の一意は書く側の名簿が守るので、1 件だけを読む
func (r *StudioRulesReader) GetByName(ctx context.Context, normalizedName string) (query.StudioRules, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.StudioRules{}, err
	}
	row, err := models.StudioRules(models.StudioRuleWhere.NormalizedName.EQ(normalizedName), qm.Limit(1)).One(ctx, exec)
	if errors.Is(err, sql.ErrNoRows) {
		return query.StudioRules{}, fmt.Errorf("%w: %s", query.ErrStudioRulesNotProjected, normalizedName)
	}
	if err != nil {
		return query.StudioRules{}, err
	}
	state, err := studioRulesFromRow(row)
	if err != nil {
		return query.StudioRules{}, err
	}
	return query.StudioRules{ID: state.StudioRulesID, Name: state.Metadata.Name, Rules: state.Metadata.Rules}, nil
}
