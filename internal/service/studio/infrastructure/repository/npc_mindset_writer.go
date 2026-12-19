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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、その思考パターンのほかのイベントを当てようとした（ErrCardNotProjected と同じく、ふだんは起きない）
var ErrNPCMindsetNotProjected = errors.New("repository: npc mindset is not projected before its later events")

// イベントは思考パターンと操作したオペレーターを内部 ID で持ち、行は公開 ID で持つため、両方の引き方を持つ
type NPCMindsetWriter struct {
	npcMindsets domain.Identifier[npcmindset.ID]
	operators   domain.Identifier[operator.ID]
}

func NewNPCMindsetWriter(npcMindsets domain.Identifier[npcmindset.ID], operators domain.Identifier[operator.ID]) *NPCMindsetWriter {
	return &NPCMindsetWriter{npcMindsets: npcMindsets, operators: operators}
}

// 行が無ければ ErrNPCMindsetNotProjected
func (w *NPCMindsetWriter) Get(ctx context.Context, npcMindsetID npcmindset.ID) (readmodel.NPCMindset, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	publicID, err := w.npcMindsets.PublicID(ctx, npcMindsetID)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	row, err := models.FindNPCMindset(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.NPCMindset{}, fmt.Errorf("%w: %s", ErrNPCMindsetNotProjected, publicID)
	}
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	state, err := npcMindsetFromRow(row)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	registeredBy, err := w.operators.Resolve(ctx, state.Metadata.RegisteredBy)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	updatedBy, err := w.operators.Resolve(ctx, state.Metadata.UpdatedBy)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	state.RegisteredBy, state.UpdatedBy = registeredBy, updatedBy
	// metadata の人は書くときに入れる値なので、Evolve が作る状態と同じく空にして返す（古い公開 ID を持ち回らないため）
	state.Metadata.RegisteredBy, state.Metadata.UpdatedBy = uuid.Nil, uuid.Nil
	return state, nil
}

// すべての列をイベントから作った値で書く
func (w *NPCMindsetWriter) Upsert(ctx context.Context, state readmodel.NPCMindset) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	registeredBy, err := w.operators.PublicID(ctx, state.RegisteredBy)
	if err != nil {
		return err
	}
	updatedBy, err := w.operators.PublicID(ctx, state.UpdatedBy)
	if err != nil {
		return err
	}
	metadata := state.Metadata
	metadata.RegisteredBy, metadata.UpdatedBy = registeredBy, updatedBy
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	row := &models.NPCMindset{NPCMindsetID: state.NPCMindsetID.String(), SortName: state.SortName, Availability: string(state.Availability), Publication: string(state.Publication), Metadata: raw}
	return row.Upsert(ctx, exec, true,
		[]string{models.NPCMindsetColumns.NPCMindsetID},
		boil.Whitelist(models.NPCMindsetColumns.SortName, models.NPCMindsetColumns.Availability, models.NPCMindsetColumns.Publication, models.NPCMindsetColumns.Metadata),
		boil.Infer(),
	)
}

// 行が無くてもエラーにしない（削除のイベントをもう一度当てても同じ結果になるように）
func (w *NPCMindsetWriter) Delete(ctx context.Context, state readmodel.NPCMindset) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	if _, err := models.NPCMindsets(models.NPCMindsetWhere.NPCMindsetID.EQ(state.NPCMindsetID.String())).DeleteAll(ctx, exec); err != nil {
		return err
	}
	return nil
}

// 人は公開 ID のまま metadata に入っている（内部 ID への引き直しは Get がする）
func npcMindsetFromRow(row *models.NPCMindset) (readmodel.NPCMindset, error) {
	npcMindsetID, err := uuid.Parse(row.NPCMindsetID)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return readmodel.NPCMindset{}, err
	}
	var metadata readmodel.NPCMindsetMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.NPCMindset{}, fmt.Errorf("npc_mindsets.metadata of %s: %w", row.NPCMindsetID, err)
	}
	return readmodel.NPCMindset{NPCMindsetID: npcMindsetID, SortName: row.SortName, Availability: availability, Publication: publication, Metadata: metadata}, nil
}
