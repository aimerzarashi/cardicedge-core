package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// boards を読む（一覧と詳細）
type BoardReader struct{}

func NewBoardReader() *BoardReader {
	return &BoardReader{}
}

// 並び順は索引（sort_name, board_id）と同じにし、続きは行の比べ方で取る。SQL を直接書く理由は CardReader.List と同じ
func (r *BoardReader) List(ctx context.Context, condition query.ListBoardsCondition) ([]query.BoardListRow, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	var where []string
	var args []any
	arg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if condition.After != nil {
		where = append(where, fmt.Sprintf("(sort_name, board_id) > (%s, %s)", arg(condition.After.SortName), arg(condition.After.BoardID)))
	}
	if len(condition.Availabilities) > 0 {
		where = append(where, fmt.Sprintf("availability = ANY(%s)", arg(pq.Array(condition.Availabilities))))
	}
	if len(condition.Publications) > 0 {
		where = append(where, fmt.Sprintf("publication = ANY(%s)", arg(pq.Array(condition.Publications))))
	}
	if condition.NameContains != "" {
		where = append(where, fmt.Sprintf(`sort_name LIKE '%%' || %s || '%%' ESCAPE '\'`, arg(likeEscaper.Replace(condition.NameContains))))
	}
	statement := "SELECT board_id, sort_name, availability, publication, metadata FROM boards"
	if len(where) > 0 {
		statement += " WHERE " + strings.Join(where, " AND ")
	}
	statement += " ORDER BY sort_name, board_id LIMIT " + arg(condition.Limit)

	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []query.BoardListRow
	for rows.Next() {
		var row models.Board
		if err := rows.Scan(&row.BoardID, &row.SortName, &row.Availability, &row.Publication, &row.Metadata); err != nil {
			return nil, err
		}
		board, err := toBoard(&row)
		if err != nil {
			return nil, err
		}
		cursor := query.BoardListCursor{SortName: row.SortName, BoardID: board.ID}
		result = append(result, query.BoardListRow{Board: board, Cursor: cursor})
	}
	return result, rows.Err()
}

// 無ければ query.ErrBoardNotFound
func (r *BoardReader) Get(ctx context.Context, id uuid.UUID) (query.Board, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.Board{}, err
	}
	row, err := models.FindBoard(ctx, exec, id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.Board{}, query.ErrBoardNotFound
	}
	if err != nil {
		return query.Board{}, err
	}
	return toBoard(row)
}

// 使用可否と公開の状態は列から読む（絞り込みに使う値と表示する値を同じにするため）
func toBoard(row *models.Board) (query.Board, error) {
	var metadata readmodel.BoardMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return query.Board{}, fmt.Errorf("boards.metadata of %s: %w", row.BoardID, err)
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return query.Board{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return query.Board{}, err
	}
	return query.Board{
		ID: metadata.ID, Name: metadata.Name, Availability: availability, Publication: publication, Width: metadata.Width, Height: metadata.Height,
		Tiles: metadata.Tiles, Connections: metadata.Connections, Pairs: metadata.Pairs,
		DefaultRules: metadata.DefaultRules, TileCounts: metadata.TileCounts, PublishProblems: metadata.PublishProblems,
		Revision: metadata.Revision, RegisteredAt: metadata.RegisteredAt, UpdatedAt: metadata.UpdatedAt,
		RegisteredBy: metadata.RegisteredBy, UpdatedBy: metadata.UpdatedBy,
	}, nil
}
