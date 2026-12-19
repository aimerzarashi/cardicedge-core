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

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// preset_decks・npc_decks を読む（一覧と詳細）
type DeckReader struct {
	table deckTable
	// 行が無いときに返す、デッキの種類ごとの「見つからない」
	notFound error
}

func NewPresetDeckReader() *DeckReader {
	return &DeckReader{table: presetDeckTable, notFound: query.ErrPresetDeckNotFound}
}

func NewNPCDeckReader() *DeckReader {
	return &DeckReader{table: npcDeckTable, notFound: query.ErrNPCDeckNotFound}
}

// 並び順は索引（sort_name, 鍵）と同じにし、続きは行の比べ方で取る。SQL を直接書く理由は CardReader.List と同じ
func (r *DeckReader) List(ctx context.Context, condition query.ListDecksCondition) ([]query.DeckListRow, error) {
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
		where = append(where, fmt.Sprintf("(sort_name, %s) > (%s, %s)", r.table.idColumn, arg(condition.After.SortName), arg(condition.After.DeckID)))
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
	statement := fmt.Sprintf("SELECT %s, sort_name, availability, publication, total_count, metadata FROM %s", r.table.idColumn, r.table.name)
	if len(where) > 0 {
		statement += " WHERE " + strings.Join(where, " AND ")
	}
	statement += fmt.Sprintf(" ORDER BY sort_name, %s LIMIT %s", r.table.idColumn, arg(condition.Limit))

	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []query.DeckListRow
	for rows.Next() {
		var row deckRow
		if err := rows.Scan(&row.DeckID, &row.SortName, &row.Availability, &row.Publication, &row.TotalCount, &row.Metadata); err != nil {
			return nil, err
		}
		deck, err := r.toDeck(row)
		if err != nil {
			return nil, err
		}
		cursor := query.DeckListCursor{SortName: row.SortName, DeckID: deck.ID}
		result = append(result, query.DeckListRow{Deck: deck, Cursor: cursor})
	}
	return result, rows.Err()
}

func (r *DeckReader) Get(ctx context.Context, id uuid.UUID) (query.Deck, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return query.Deck{}, err
	}
	row, err := r.table.find(ctx, exec, id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return query.Deck{}, r.notFound
	}
	if err != nil {
		return query.Deck{}, err
	}
	return r.toDeck(row)
}

// 使用可否と公開の状態は列から読む（絞り込みに使う値と表示する値を同じにするため）
func (r *DeckReader) toDeck(row deckRow) (query.Deck, error) {
	var metadata readmodel.DeckMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return query.Deck{}, fmt.Errorf("%s.metadata of %s: %w", r.table.name, row.DeckID, err)
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return query.Deck{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return query.Deck{}, err
	}
	cards := make([]query.DeckCard, len(metadata.Cards))
	for i, entry := range metadata.Cards {
		cards[i] = query.DeckCard{CardID: entry.CardID, Count: entry.Count}
	}
	return query.Deck{
		ID: metadata.ID, Name: metadata.Name, Availability: availability, Publication: publication, Cards: cards, TotalCount: row.TotalCount,
		Revision: metadata.Revision, RegisteredAt: metadata.RegisteredAt, UpdatedAt: metadata.UpdatedAt,
		RegisteredBy: metadata.RegisteredBy, UpdatedBy: metadata.UpdatedBy,
	}, nil
}
