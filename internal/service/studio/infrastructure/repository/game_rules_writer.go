package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/aarondl/sqlboiler/v4/boil"
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、そのルールのほかのイベントを当てようとした。登録は同じ取引で先に保存し、同じ単位で id の順に当てるので、
// ふだんは起きない。起きたら、保存の順か単位の鍵の誤り（黙って行を作ると、登録の日時と公開 ID の無い行ができる）
var ErrGameRulesNotProjected = errors.New("repository: game rules is not projected before its later events")

// イベントはルールを内部 ID で持つため、公開 ID への引き方を持つ
type GameRulesWriter struct {
	identifier domain.Identifier[gamerules.ID]
}

func NewGameRulesWriter(identifier domain.Identifier[gamerules.ID]) *GameRulesWriter {
	return &GameRulesWriter{identifier: identifier}
}

// 行が無ければ ErrGameRulesNotProjected
func (w *GameRulesWriter) Get(ctx context.Context, gameRulesID gamerules.ID) (readmodel.GameRules, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.GameRules{}, err
	}
	publicID, err := w.identifier.PublicID(ctx, gameRulesID)
	if err != nil {
		return readmodel.GameRules{}, err
	}
	row, err := models.FindGameRule(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.GameRules{}, fmt.Errorf("%w: %s", ErrGameRulesNotProjected, publicID)
	}
	if err != nil {
		return readmodel.GameRules{}, err
	}
	return gameRulesFromRow(row)
}

// すべての列をイベントから作った値で書く
func (w *GameRulesWriter) Upsert(ctx context.Context, state readmodel.GameRules) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(state.Metadata)
	if err != nil {
		return err
	}
	row := &models.GameRule{
		GameRulesID:    state.GameRulesID.String(),
		NormalizedName: state.NormalizedName,
		RegisteredAt:   state.RegisteredAt,
		UpdatedAt:      state.UpdatedAt,
		Metadata:       raw,
	}
	return row.Upsert(ctx, exec, true,
		[]string{models.GameRuleColumns.GameRulesID},
		boil.Whitelist(models.GameRuleColumns.NormalizedName, models.GameRuleColumns.RegisteredAt, models.GameRuleColumns.UpdatedAt, models.GameRuleColumns.Metadata),
		boil.Infer(),
	)
}

func gameRulesFromRow(row *models.GameRule) (readmodel.GameRules, error) {
	gameRulesID, err := uuid.Parse(row.GameRulesID)
	if err != nil {
		return readmodel.GameRules{}, err
	}
	var metadata readmodel.GameRulesMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.GameRules{}, err
	}
	return readmodel.GameRules{
		GameRulesID:    gameRulesID,
		NormalizedName: row.NormalizedName,
		RegisteredAt:   row.RegisteredAt,
		UpdatedAt:      row.UpdatedAt,
		Metadata:       metadata,
	}, nil
}
