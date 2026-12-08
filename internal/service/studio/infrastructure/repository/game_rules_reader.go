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

type GameRulesReader struct{}

func NewGameRulesReader() *GameRulesReader {
	return &GameRulesReader{}
}

// 無ければ query.ErrGameRulesNotProjected。名前の一意は書く側の名簿が守るので、1 件だけを読む
func (r *GameRulesReader) GetByName(ctx context.Context, normalizedName string) (query.GameRules, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.GameRules{}, err
	}
	row, err := models.GameRules(models.GameRuleWhere.NormalizedName.EQ(normalizedName), qm.Limit(1)).One(ctx, exec)
	if errors.Is(err, sql.ErrNoRows) {
		return query.GameRules{}, fmt.Errorf("%w: %s", query.ErrGameRulesNotProjected, normalizedName)
	}
	if err != nil {
		return query.GameRules{}, err
	}
	state, err := gameRulesFromRow(row)
	if err != nil {
		return query.GameRules{}, err
	}
	return query.GameRules{ID: state.GameRulesID, Name: state.Metadata.Name, Rules: state.Metadata.Rules}, nil
}
