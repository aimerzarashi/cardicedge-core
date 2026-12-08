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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 起きる場面と、黙って行を作らない理由は ErrGameRulesNotProjected と同じ
var ErrStudioRulesNotProjected = errors.New("repository: studio rules is not projected before its later events")

// イベントはルールを内部 ID で持つため、公開 ID への引き方を持つ
type StudioRulesWriter struct {
	identifier domain.Identifier[studiorules.ID]
}

func NewStudioRulesWriter(identifier domain.Identifier[studiorules.ID]) *StudioRulesWriter {
	return &StudioRulesWriter{identifier: identifier}
}

// 行が無ければ ErrStudioRulesNotProjected
func (w *StudioRulesWriter) Get(ctx context.Context, studioRulesID studiorules.ID) (readmodel.StudioRules, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.StudioRules{}, err
	}
	publicID, err := w.identifier.PublicID(ctx, studioRulesID)
	if err != nil {
		return readmodel.StudioRules{}, err
	}
	row, err := models.FindStudioRule(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.StudioRules{}, fmt.Errorf("%w: %s", ErrStudioRulesNotProjected, publicID)
	}
	if err != nil {
		return readmodel.StudioRules{}, err
	}
	return studioRulesFromRow(row)
}

// すべての列をイベントから作った値で書く
func (w *StudioRulesWriter) Upsert(ctx context.Context, state readmodel.StudioRules) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(state.Metadata)
	if err != nil {
		return err
	}
	row := &models.StudioRule{
		StudioRulesID:  state.StudioRulesID.String(),
		NormalizedName: state.NormalizedName,
		RegisteredAt:   state.RegisteredAt,
		UpdatedAt:      state.UpdatedAt,
		Metadata:       raw,
	}
	return row.Upsert(ctx, exec, true,
		[]string{models.StudioRuleColumns.StudioRulesID},
		boil.Whitelist(models.StudioRuleColumns.NormalizedName, models.StudioRuleColumns.RegisteredAt, models.StudioRuleColumns.UpdatedAt, models.StudioRuleColumns.Metadata),
		boil.Infer(),
	)
}

func studioRulesFromRow(row *models.StudioRule) (readmodel.StudioRules, error) {
	studioRulesID, err := uuid.Parse(row.StudioRulesID)
	if err != nil {
		return readmodel.StudioRules{}, err
	}
	var metadata readmodel.StudioRulesMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.StudioRules{}, err
	}
	return readmodel.StudioRules{
		StudioRulesID:  studioRulesID,
		NormalizedName: row.NormalizedName,
		RegisteredAt:   row.RegisteredAt,
		UpdatedAt:      row.UpdatedAt,
		Metadata:       metadata,
	}, nil
}
