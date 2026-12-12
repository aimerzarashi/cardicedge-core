package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

type GameRuleReader struct{}

func NewGameRuleReader() *GameRuleReader {
	return &GameRuleReader{}
}

// 並び順は正規化した名前 → 公開 ID で、続きは行の比べ方で取る。SQL を直接書く理由は CardReader.List と同じ
func (r *GameRuleReader) List(ctx context.Context, condition query.ListRulesCondition) ([]query.GameRuleListRow, error) {
	rows, err := listRuleRows(ctx, "game_rules", "game_rule_id", condition)
	if err != nil {
		return nil, err
	}
	result := make([]query.GameRuleListRow, 0, len(rows))
	for _, row := range rows {
		gameRule, err := gameRuleFromMetadata(row.id, row.metadata)
		if err != nil {
			return nil, err
		}
		cursor := query.RuleListCursor{SortName: row.sortName, RuleID: row.id}
		result = append(result, query.GameRuleListRow{GameRule: gameRule, Cursor: cursor})
	}
	return result, nil
}

// 無ければ query.ErrGameRuleNotFound
func (r *GameRuleReader) Get(ctx context.Context, id uuid.UUID) (query.GameRule, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.GameRule{}, err
	}
	row, err := models.FindGameRule(ctx, exec, id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.GameRule{}, query.ErrGameRuleNotFound
	}
	if err != nil {
		return query.GameRule{}, err
	}
	return gameRuleFromMetadata(id, row.Metadata)
}

func gameRuleFromMetadata(id uuid.UUID, raw []byte) (query.GameRule, error) {
	metadata, err := unmarshalRuleMetadata[readmodel.GameRuleMetadata]("game_rules", id, raw)
	if err != nil {
		return query.GameRule{}, err
	}
	return query.GameRule{ID: id, Name: metadata.Name, Revision: metadata.Revision, PlayerSpec: metadata.PlayerSpec, MatchSpec: metadata.MatchSpec}, nil
}

// game_rules・studio_rules の一覧の 1 行（鍵・並べる名前・表示の値）
type ruleRow struct {
	id       uuid.UUID
	sortName string
	metadata []byte
}

// 表と鍵の列の名前はこのパッケージの定数だけを渡す（SQL に組み込むため）
func listRuleRows(ctx context.Context, table, idColumn string, condition query.ListRulesCondition) ([]ruleRow, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	statement := fmt.Sprintf("SELECT %s, normalized_name, metadata FROM %s", idColumn, table)
	var args []any
	if condition.After != nil {
		args = append(args, condition.After.SortName, condition.After.RuleID)
		statement += fmt.Sprintf(" WHERE (normalized_name, %s) > ($1, $2)", idColumn)
	}
	args = append(args, condition.Limit)
	statement += fmt.Sprintf(" ORDER BY normalized_name, %s LIMIT $%d", idColumn, len(args))
	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ruleRow
	for rows.Next() {
		var row ruleRow
		if err := rows.Scan(&row.id, &row.sortName, &row.metadata); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func unmarshalRuleMetadata[M any](table string, id uuid.UUID, raw []byte) (M, error) {
	var metadata M
	if err := json.Unmarshal(raw, &metadata); err != nil {
		return metadata, fmt.Errorf("%s.metadata of %s: %w", table, id, err)
	}
	return metadata, nil
}
