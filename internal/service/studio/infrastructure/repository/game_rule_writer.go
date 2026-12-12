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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、そのルールのほかのイベントを当てようとした。登録は同じ取引で先に保存し、同じ単位で id の順に当てるので、
// ふだんは起きない。起きたら、保存の順か単位の鍵の誤り（黙って行を作ると、登録の日時と公開 ID の無い行ができる）
var ErrGameRuleNotProjected = errors.New("repository: game rules is not projected before its later events")

// イベントはルールを内部 ID で持つため、公開 ID への引き方を持つ
type GameRuleWriter struct {
	identifier domain.Identifier[gamerule.ID]
}

func NewGameRuleWriter(identifier domain.Identifier[gamerule.ID]) *GameRuleWriter {
	return &GameRuleWriter{identifier: identifier}
}

// 行が無ければ ErrGameRuleNotProjected
func (w *GameRuleWriter) Get(ctx context.Context, gameRuleID gamerule.ID) (readmodel.GameRule, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.GameRule{}, err
	}
	publicID, err := w.identifier.PublicID(ctx, gameRuleID)
	if err != nil {
		return readmodel.GameRule{}, err
	}
	row, err := models.FindGameRule(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.GameRule{}, fmt.Errorf("%w: %s", ErrGameRuleNotProjected, publicID)
	}
	if err != nil {
		return readmodel.GameRule{}, err
	}
	return gameRuleFromRow(row)
}

// すべての列をイベントから作った値で書く
func (w *GameRuleWriter) Upsert(ctx context.Context, state readmodel.GameRule) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(state.Metadata)
	if err != nil {
		return err
	}
	row := &models.GameRule{
		GameRuleID:     state.GameRuleID.String(),
		NormalizedName: state.NormalizedName,
		RegisteredAt:   state.RegisteredAt,
		UpdatedAt:      state.UpdatedAt,
		Metadata:       raw,
	}
	return row.Upsert(ctx, exec, true,
		[]string{models.GameRuleColumns.GameRuleID},
		boil.Whitelist(models.GameRuleColumns.NormalizedName, models.GameRuleColumns.RegisteredAt, models.GameRuleColumns.UpdatedAt, models.GameRuleColumns.Metadata),
		boil.Infer(),
	)
}

func gameRuleFromRow(row *models.GameRule) (readmodel.GameRule, error) {
	gameRuleID, err := uuid.Parse(row.GameRuleID)
	if err != nil {
		return readmodel.GameRule{}, err
	}
	var metadata readmodel.GameRuleMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.GameRule{}, err
	}
	return readmodel.GameRule{
		GameRuleID:     gameRuleID,
		NormalizedName: row.NormalizedName,
		RegisteredAt:   row.RegisteredAt,
		UpdatedAt:      row.UpdatedAt,
		Metadata:       metadata,
	}, nil
}
