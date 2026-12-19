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

// starter_sets を読む（一覧と詳細）
type StarterSetReader struct{}

func NewStarterSetReader() *StarterSetReader {
	return &StarterSetReader{}
}

// 並び順は索引（sort_name, starter_set_id）と同じにし、続きは行の比べ方で取る。SQL を直接書く理由は CardReader.List と同じ
func (r *StarterSetReader) List(ctx context.Context, condition query.ListStarterSetsCondition) ([]query.StarterSetListRow, error) {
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
		where = append(where, fmt.Sprintf("(sort_name, starter_set_id) > (%s, %s)", arg(condition.After.SortName), arg(condition.After.StarterSetID)))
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
	statement := "SELECT starter_set_id, sort_name, availability, publication, metadata FROM starter_sets"
	if len(where) > 0 {
		statement += " WHERE " + strings.Join(where, " AND ")
	}
	statement += " ORDER BY sort_name, starter_set_id LIMIT " + arg(condition.Limit)

	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []query.StarterSetListRow
	for rows.Next() {
		var row models.StarterSet
		if err := rows.Scan(&row.StarterSetID, &row.SortName, &row.Availability, &row.Publication, &row.Metadata); err != nil {
			return nil, err
		}
		starterSet, err := toStarterSet(&row)
		if err != nil {
			return nil, err
		}
		cursor := query.StarterSetListCursor{SortName: row.SortName, StarterSetID: starterSet.ID}
		result = append(result, query.StarterSetListRow{StarterSet: starterSet, Cursor: cursor})
	}
	return result, rows.Err()
}

// 無ければ query.ErrStarterSetNotFound
func (r *StarterSetReader) Get(ctx context.Context, id uuid.UUID) (query.StarterSet, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.StarterSet{}, err
	}
	row, err := models.FindStarterSet(ctx, exec, id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.StarterSet{}, query.ErrStarterSetNotFound
	}
	if err != nil {
		return query.StarterSet{}, err
	}
	return toStarterSet(row)
}

// 使用可否と公開の状態は列から読む（絞り込みに使う値と表示する値を同じにするため）。割り当ての一覧が無い行は空にせず誤りにする
func toStarterSet(row *models.StarterSet) (query.StarterSet, error) {
	var metadata readmodel.StarterSetMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return query.StarterSet{}, fmt.Errorf("starter_sets.metadata of %s: %w", row.StarterSetID, err)
	}
	if metadata.UnlockPresetDecks == nil || metadata.UnlockBoards == nil || metadata.UnlockNPCAvatars == nil {
		return query.StarterSet{}, fmt.Errorf("starter_sets.metadata of %s: no grant decks, unlock boards or unlock npc avatars", row.StarterSetID)
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return query.StarterSet{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return query.StarterSet{}, err
	}
	return query.StarterSet{
		ID: metadata.ID, Name: metadata.Name, Availability: availability, Publication: publication,
		UnlockPresetDecks: metadata.UnlockPresetDecks, UnlockBoards: metadata.UnlockBoards, UnlockNPCAvatars: metadata.UnlockNPCAvatars,
		Revision: metadata.Revision, RegisteredAt: metadata.RegisteredAt, UpdatedAt: metadata.UpdatedAt,
		RegisteredBy: metadata.RegisteredBy, UpdatedBy: metadata.UpdatedBy,
	}, nil
}
