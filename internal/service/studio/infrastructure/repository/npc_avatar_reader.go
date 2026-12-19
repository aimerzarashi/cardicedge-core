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

// npc_avatars を読む（一覧と詳細）
type NPCAvatarReader struct{}

func NewNPCAvatarReader() *NPCAvatarReader {
	return &NPCAvatarReader{}
}

// 並び順は索引（sort_name, npc_avatar_id）と同じにし、続きは行の比べ方で取る。SQL を直接書く理由は CardReader.List と同じ
func (r *NPCAvatarReader) List(ctx context.Context, condition query.ListNPCAvatarsCondition) ([]query.NPCAvatarListRow, error) {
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
		where = append(where, fmt.Sprintf("(sort_name, npc_avatar_id) > (%s, %s)", arg(condition.After.SortName), arg(condition.After.NPCAvatarID)))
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
	statement := "SELECT npc_avatar_id, sort_name, availability, publication, metadata FROM npc_avatars"
	if len(where) > 0 {
		statement += " WHERE " + strings.Join(where, " AND ")
	}
	statement += " ORDER BY sort_name, npc_avatar_id LIMIT " + arg(condition.Limit)

	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []query.NPCAvatarListRow
	for rows.Next() {
		var row models.NPCAvatar
		if err := rows.Scan(&row.NPCAvatarID, &row.SortName, &row.Availability, &row.Publication, &row.Metadata); err != nil {
			return nil, err
		}
		npcAvatar, err := toNPCAvatar(&row)
		if err != nil {
			return nil, err
		}
		cursor := query.NPCAvatarListCursor{SortName: row.SortName, NPCAvatarID: npcAvatar.ID}
		result = append(result, query.NPCAvatarListRow{NPCAvatar: npcAvatar, Cursor: cursor})
	}
	return result, rows.Err()
}

// 無ければ query.ErrNPCAvatarNotFound
func (r *NPCAvatarReader) Get(ctx context.Context, id uuid.UUID) (query.NPCAvatar, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.NPCAvatar{}, err
	}
	row, err := models.FindNPCAvatar(ctx, exec, id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.NPCAvatar{}, query.ErrNPCAvatarNotFound
	}
	if err != nil {
		return query.NPCAvatar{}, err
	}
	return toNPCAvatar(row)
}

// 使用可否と公開の状態は列から読む（絞り込みに使う値と表示する値を同じにするため）。割り当ての一覧が無い行は空にせず誤りにする
func toNPCAvatar(row *models.NPCAvatar) (query.NPCAvatar, error) {
	var metadata readmodel.NPCAvatarMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return query.NPCAvatar{}, fmt.Errorf("npc_avatars.metadata of %s: %w", row.NPCAvatarID, err)
	}
	if metadata.Decks == nil || metadata.Mindsets == nil {
		return query.NPCAvatar{}, fmt.Errorf("npc_avatars.metadata of %s: no decks or mindsets", row.NPCAvatarID)
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return query.NPCAvatar{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return query.NPCAvatar{}, err
	}
	return query.NPCAvatar{
		ID: metadata.ID, Name: metadata.Name, Availability: availability, Publication: publication, Decks: metadata.Decks, Mindsets: metadata.Mindsets,
		Revision: metadata.Revision, RegisteredAt: metadata.RegisteredAt, UpdatedAt: metadata.UpdatedAt,
		RegisteredBy: metadata.RegisteredBy, UpdatedBy: metadata.UpdatedBy,
	}, nil
}
