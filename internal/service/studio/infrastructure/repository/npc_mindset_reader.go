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

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// npc_mindsets を読む（一覧と詳細）
type NPCMindsetReader struct{}

func NewNPCMindsetReader() *NPCMindsetReader {
	return &NPCMindsetReader{}
}

// 並び順は索引（sort_name, npc_mindset_id）と同じにし、続きは行の比べ方で取る。SQL を直接書く理由は CardReader.List と同じ
func (r *NPCMindsetReader) List(ctx context.Context, condition query.ListNPCMindsetsCondition) ([]query.NPCMindsetListRow, error) {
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
		where = append(where, fmt.Sprintf("(sort_name, npc_mindset_id) > (%s, %s)", arg(condition.After.SortName), arg(condition.After.NPCMindsetID)))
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
	statement := "SELECT npc_mindset_id, sort_name, availability, publication, metadata FROM npc_mindsets"
	if len(where) > 0 {
		statement += " WHERE " + strings.Join(where, " AND ")
	}
	statement += " ORDER BY sort_name, npc_mindset_id LIMIT " + arg(condition.Limit)

	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []query.NPCMindsetListRow
	for rows.Next() {
		var row models.NPCMindset
		if err := rows.Scan(&row.NPCMindsetID, &row.SortName, &row.Availability, &row.Publication, &row.Metadata); err != nil {
			return nil, err
		}
		npcMindset, err := toNPCMindset(&row)
		if err != nil {
			return nil, err
		}
		cursor := query.NPCMindsetListCursor{SortName: row.SortName, NPCMindsetID: npcMindset.ID}
		result = append(result, query.NPCMindsetListRow{NPCMindset: npcMindset, Cursor: cursor})
	}
	return result, rows.Err()
}

// 無ければ query.ErrNPCMindsetNotFound
func (r *NPCMindsetReader) Get(ctx context.Context, id uuid.UUID) (query.NPCMindset, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.NPCMindset{}, err
	}
	row, err := models.FindNPCMindset(ctx, exec, id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.NPCMindset{}, query.ErrNPCMindsetNotFound
	}
	if err != nil {
		return query.NPCMindset{}, err
	}
	return toNPCMindset(row)
}

// 使用可否と公開の状態は列から読む（絞り込みに使う値と表示する値を同じにするため）
func toNPCMindset(row *models.NPCMindset) (query.NPCMindset, error) {
	var metadata readmodel.NPCMindsetMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return query.NPCMindset{}, fmt.Errorf("npc_mindsets.metadata of %s: %w", row.NPCMindsetID, err)
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return query.NPCMindset{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return query.NPCMindset{}, err
	}
	// 並びは種類・基準の定義の順（map の順は不定なので固定する）。metadata に無い種類・基準は 0 にせず誤りにする
	actionWeights := make([]query.NPCMindsetActionWeight, 0, len(matchaction.Actions()))
	for _, action := range matchaction.Actions() {
		weight, ok := metadata.ActionWeights[action]
		if !ok {
			return query.NPCMindset{}, fmt.Errorf("npc_mindsets.metadata of %s: no weight of action %q", row.NPCMindsetID, action)
		}
		actionWeights = append(actionWeights, query.NPCMindsetActionWeight{Action: string(action), Weight: weight})
	}
	criterionWeights := make([]query.NPCMindsetCriterionWeight, 0, len(npcmindset.Criteria()))
	for _, criterion := range npcmindset.Criteria() {
		weight, ok := metadata.CriterionWeights[criterion]
		if !ok {
			return query.NPCMindset{}, fmt.Errorf("npc_mindsets.metadata of %s: no weight of criterion %q", row.NPCMindsetID, criterion)
		}
		criterionWeights = append(criterionWeights, query.NPCMindsetCriterionWeight{Criterion: string(criterion), Weight: weight})
	}
	return query.NPCMindset{
		ID: metadata.ID, Name: metadata.Name, Availability: availability, Publication: publication, ActionWeights: actionWeights, CriterionWeights: criterionWeights,
		Revision: metadata.Revision, RegisteredAt: metadata.RegisteredAt, UpdatedAt: metadata.UpdatedAt,
		RegisteredBy: metadata.RegisteredBy, UpdatedBy: metadata.UpdatedBy,
	}, nil
}
