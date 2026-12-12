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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 起きる場面と、黙って行を作らない理由は ErrGameRuleNotProjected と同じ
var ErrStudioRuleNotProjected = errors.New("repository: studio rules is not projected before its later events")

// イベントはルールを内部 ID で持つため、公開 ID への引き方を持つ
type StudioRuleWriter struct {
	identifier domain.Identifier[studiorule.ID]
}

func NewStudioRuleWriter(identifier domain.Identifier[studiorule.ID]) *StudioRuleWriter {
	return &StudioRuleWriter{identifier: identifier}
}

// 行が無ければ ErrStudioRuleNotProjected
func (w *StudioRuleWriter) Get(ctx context.Context, studioRuleID studiorule.ID) (readmodel.StudioRule, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.StudioRule{}, err
	}
	publicID, err := w.identifier.PublicID(ctx, studioRuleID)
	if err != nil {
		return readmodel.StudioRule{}, err
	}
	row, err := models.FindStudioRule(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.StudioRule{}, fmt.Errorf("%w: %s", ErrStudioRuleNotProjected, publicID)
	}
	if err != nil {
		return readmodel.StudioRule{}, err
	}
	return studioRuleFromRow(row)
}

// すべての列をイベントから作った値で書く
func (w *StudioRuleWriter) Upsert(ctx context.Context, state readmodel.StudioRule) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(state.Metadata)
	if err != nil {
		return err
	}
	row := &models.StudioRule{
		StudioRuleID:   state.StudioRuleID.String(),
		NormalizedName: state.NormalizedName,
		RegisteredAt:   state.RegisteredAt,
		UpdatedAt:      state.UpdatedAt,
		Metadata:       raw,
	}
	return row.Upsert(ctx, exec, true,
		[]string{models.StudioRuleColumns.StudioRuleID},
		boil.Whitelist(models.StudioRuleColumns.NormalizedName, models.StudioRuleColumns.RegisteredAt, models.StudioRuleColumns.UpdatedAt, models.StudioRuleColumns.Metadata),
		boil.Infer(),
	)
}

func studioRuleFromRow(row *models.StudioRule) (readmodel.StudioRule, error) {
	studioRuleID, err := uuid.Parse(row.StudioRuleID)
	if err != nil {
		return readmodel.StudioRule{}, err
	}
	var metadata readmodel.StudioRuleMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.StudioRule{}, err
	}
	return readmodel.StudioRule{
		StudioRuleID:   studioRuleID,
		NormalizedName: row.NormalizedName,
		RegisteredAt:   row.RegisteredAt,
		UpdatedAt:      row.UpdatedAt,
		Metadata:       metadata,
	}, nil
}
