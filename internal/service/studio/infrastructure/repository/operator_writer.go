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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、そのオペレーターのほかのイベントを当てようとした。登録は同じ取引で先に保存し、同じ単位で id の順に当てるので、
// ふだんは起きない。起きたら、保存の順か単位の鍵の誤り（黙って行を作ると、登録の日時と公開 ID の無い行ができる）
var ErrOperatorNotProjected = errors.New("repository: operator is not projected before its later events")

// イベントはオペレーターを内部 ID で持つため、公開 ID への引き方を持つ
type OperatorWriter struct {
	identifier domain.Identifier[operator.ID]
}

func NewOperatorWriter(identifier domain.Identifier[operator.ID]) *OperatorWriter {
	return &OperatorWriter{identifier: identifier}
}

// 行が無ければ ErrOperatorNotProjected
func (w *OperatorWriter) Get(ctx context.Context, operatorID operator.ID) (readmodel.Operator, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.Operator{}, err
	}
	publicID, err := w.identifier.PublicID(ctx, operatorID)
	if err != nil {
		return readmodel.Operator{}, err
	}
	row, err := models.FindOperator(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.Operator{}, fmt.Errorf("%w: %s", ErrOperatorNotProjected, publicID)
	}
	if err != nil {
		return readmodel.Operator{}, err
	}
	return operatorFromRow(row)
}

// すべての列をイベントから作った値で書く
func (w *OperatorWriter) Upsert(ctx context.Context, state readmodel.Operator) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(state.Metadata)
	if err != nil {
		return err
	}
	row := &models.Operator{
		OperatorID:   state.OperatorID.String(),
		RegisteredAt: state.RegisteredAt,
		UpdatedAt:    state.UpdatedAt,
		Metadata:     raw,
	}
	return row.Upsert(ctx, exec, true,
		[]string{models.OperatorColumns.OperatorID},
		boil.Whitelist(models.OperatorColumns.RegisteredAt, models.OperatorColumns.UpdatedAt, models.OperatorColumns.Metadata),
		boil.Infer(),
	)
}

func operatorFromRow(row *models.Operator) (readmodel.Operator, error) {
	operatorID, err := uuid.Parse(row.OperatorID)
	if err != nil {
		return readmodel.Operator{}, err
	}
	var metadata readmodel.OperatorMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.Operator{}, err
	}
	return readmodel.Operator{
		OperatorID:   operatorID,
		RegisteredAt: row.RegisteredAt,
		UpdatedAt:    row.UpdatedAt,
		Metadata:     metadata,
	}, nil
}
