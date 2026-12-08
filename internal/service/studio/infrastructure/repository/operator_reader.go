package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

// operators を読む（一覧・1 件）。並び順は索引 idx_operators_updated_at_operator_id と同じにし、続きは行の比べ方で取る
// （行の比べ方は sqlboiler の条件の部品に無く、SQL の断片を書くだけになるため SQL を直接書く）
type OperatorReader struct{}

func NewOperatorReader() *OperatorReader {
	return &OperatorReader{}
}

func (r *OperatorReader) List(ctx context.Context, condition query.ListOperatorsCondition) ([]query.Operator, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	statement := `SELECT operator_id, registered_at, updated_at, metadata FROM operators WHERE updated_at <= $1`
	args := []any{condition.AsOf}
	if condition.After != nil {
		statement += ` AND (updated_at, operator_id) < ($2, $3)`
		args = append(args, condition.After.UpdatedAt, condition.After.OperatorID)
	}
	args = append(args, condition.Limit)
	statement += fmt.Sprintf(` ORDER BY updated_at DESC, operator_id DESC LIMIT $%d`, len(args))

	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []query.Operator{}
	for rows.Next() {
		var row models.Operator
		if err := rows.Scan(&row.OperatorID, &row.RegisteredAt, &row.UpdatedAt, &row.Metadata); err != nil {
			return nil, err
		}
		operator, err := toQueryOperator(&row)
		if err != nil {
			return nil, err
		}
		result = append(result, operator)
	}
	return result, rows.Err()
}

// 無ければ query.ErrOperatorNotProjected
func (r *OperatorReader) Get(ctx context.Context, operatorID uuid.UUID) (query.Operator, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.Operator{}, err
	}
	row, err := models.FindOperator(ctx, exec, operatorID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.Operator{}, fmt.Errorf("%w: %s", query.ErrOperatorNotProjected, operatorID)
	}
	if err != nil {
		return query.Operator{}, err
	}
	return toQueryOperator(row)
}

func toQueryOperator(row *models.Operator) (query.Operator, error) {
	state, err := operatorFromRow(row)
	if err != nil {
		return query.Operator{}, err
	}
	return query.Operator{
		ID:           state.OperatorID,
		RegisteredAt: state.RegisteredAt,
		UpdatedAt:    state.UpdatedAt,
		Emails:       state.Metadata.Emails,
		Subjects:     state.Metadata.Subjects,
	}, nil
}
