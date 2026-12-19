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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、そのボードのほかのイベントを当てようとした（ErrCardNotProjected と同じく、ふだんは起きない）
var ErrBoardNotProjected = errors.New("repository: board is not projected before its later events")

// イベントはボードと操作したオペレーターを内部 ID で持ち、行は公開 ID で持つため、両方の引き方を持つ
type BoardWriter struct {
	boards    domain.Identifier[board.ID]
	operators domain.Identifier[operator.ID]
}

func NewBoardWriter(boards domain.Identifier[board.ID], operators domain.Identifier[operator.ID]) *BoardWriter {
	return &BoardWriter{boards: boards, operators: operators}
}

// 行が無ければ ErrBoardNotProjected
func (w *BoardWriter) Get(ctx context.Context, boardID board.ID) (readmodel.Board, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.Board{}, err
	}
	publicID, err := w.boards.PublicID(ctx, boardID)
	if err != nil {
		return readmodel.Board{}, err
	}
	row, err := models.FindBoard(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.Board{}, fmt.Errorf("%w: %s", ErrBoardNotProjected, publicID)
	}
	if err != nil {
		return readmodel.Board{}, err
	}
	state, err := boardFromRow(row)
	if err != nil {
		return readmodel.Board{}, err
	}
	registeredBy, err := w.operators.Resolve(ctx, state.Metadata.RegisteredBy)
	if err != nil {
		return readmodel.Board{}, err
	}
	updatedBy, err := w.operators.Resolve(ctx, state.Metadata.UpdatedBy)
	if err != nil {
		return readmodel.Board{}, err
	}
	state.RegisteredBy, state.UpdatedBy = registeredBy, updatedBy
	// metadata の人は書くときに入れる値なので、Evolve が作る状態と同じく空にして返す（古い公開 ID を持ち回らないため）
	state.Metadata.RegisteredBy, state.Metadata.UpdatedBy = uuid.Nil, uuid.Nil
	return state, nil
}

// すべての列をイベントから作った値で書く
func (w *BoardWriter) Upsert(ctx context.Context, state readmodel.Board) error {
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
	row := &models.Board{BoardID: state.BoardID.String(), SortName: state.SortName, Availability: string(state.Availability), Publication: string(state.Publication), Metadata: raw}
	return row.Upsert(ctx, exec, true,
		[]string{models.BoardColumns.BoardID},
		boil.Whitelist(models.BoardColumns.SortName, models.BoardColumns.Availability, models.BoardColumns.Publication, models.BoardColumns.Metadata),
		boil.Infer(),
	)
}

// 行が無くてもエラーにしない（削除のイベントをもう一度当てても同じ結果になるように）
func (w *BoardWriter) Delete(ctx context.Context, state readmodel.Board) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	if _, err := models.Boards(models.BoardWhere.BoardID.EQ(state.BoardID.String())).DeleteAll(ctx, exec); err != nil {
		return err
	}
	return nil
}

// 人は公開 ID のまま metadata に入っている（内部 ID への引き直しは Get がする）
func boardFromRow(row *models.Board) (readmodel.Board, error) {
	boardID, err := uuid.Parse(row.BoardID)
	if err != nil {
		return readmodel.Board{}, err
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return readmodel.Board{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return readmodel.Board{}, err
	}
	var metadata readmodel.BoardMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.Board{}, fmt.Errorf("boards.metadata of %s: %w", row.BoardID, err)
	}
	return readmodel.Board{BoardID: boardID, SortName: row.SortName, Availability: availability, Publication: publication, Metadata: metadata}, nil
}
