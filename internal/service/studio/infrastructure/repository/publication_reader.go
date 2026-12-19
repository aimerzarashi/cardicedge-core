package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/lib/pq"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 公開の候補を、7 種類のマスタの表から読む。専用の表を作らないのは、要る値がどの表にもそろっていて、
// 表を増やすと投影の遅れが 2 か所になり、同じマスタの詳細と一覧で公開の状態が食い違いうるため
type PublicationReader struct{}

func NewPublicationReader() *PublicationReader {
	return &PublicationReader{}
}

const publishCandidatesStatement = `
SELECT kind, master_id, metadata->>'name', availability, publication, (metadata->>'revision')::bigint
FROM (
  SELECT 1 AS kind_order, 'card' AS kind, card_id AS master_id, sort_name, availability, publication, metadata FROM cards
  UNION ALL
  SELECT 2, 'preset_deck', preset_deck_id, sort_name, availability, publication, metadata FROM preset_decks
  UNION ALL
  SELECT 3, 'npc_deck', npc_deck_id, sort_name, availability, publication, metadata FROM npc_decks
  UNION ALL
  SELECT 4, 'board', board_id, sort_name, availability, publication, metadata FROM boards
  UNION ALL
  SELECT 5, 'npc_mindset', npc_mindset_id, sort_name, availability, publication, metadata FROM npc_mindsets
  UNION ALL
  SELECT 6, 'npc_avatar', npc_avatar_id, sort_name, availability, publication, metadata FROM npc_avatars
  UNION ALL
  SELECT 7, 'starter_set', starter_set_id, sort_name, availability, publication, metadata FROM starter_sets
) AS masters`

func (r *PublicationReader) List(ctx context.Context, condition query.ListPublishCandidatesCondition) ([]query.PublishCandidate, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	var where []string
	var args []any
	if len(condition.Kinds) > 0 {
		args = append(args, pq.Array(condition.Kinds))
		where = append(where, fmt.Sprintf("kind = ANY($%d)", len(args)))
	}
	if len(condition.Publications) > 0 {
		args = append(args, pq.Array(condition.Publications))
		where = append(where, fmt.Sprintf("publication = ANY($%d)", len(args)))
	}
	if condition.NameContains != "" {
		args = append(args, likeEscaper.Replace(condition.NameContains))
		where = append(where, fmt.Sprintf(`sort_name LIKE '%%' || $%d || '%%' ESCAPE '\'`, len(args)))
	}
	statement := publishCandidatesStatement
	if len(where) > 0 {
		statement += " WHERE " + strings.Join(where, " AND ")
	}
	statement += " ORDER BY kind_order, sort_name, master_id"
	rows, err := exec.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var candidates []query.PublishCandidate
	for rows.Next() {
		var candidate query.PublishCandidate
		var availabilityValue, publicationValue string
		if err := rows.Scan(
			&candidate.Kind, &candidate.ID, &candidate.Name, &availabilityValue, &publicationValue, &candidate.Revision,
		); err != nil {
			return nil, err
		}
		availability, err := readmodel.NewAvailability(availabilityValue)
		if err != nil {
			return nil, err
		}
		publication, err := readmodel.NewPublication(publicationValue)
		if err != nil {
			return nil, err
		}
		candidate.Availability, candidate.Publication = availability, publication
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}
