package graphql

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

func toCardCountInputs(cards []*model.DeckCardCountInput) []command.CardCountInput {
	inputs := make([]command.CardCountInput, 0, len(cards))
	for _, card := range cards {
		inputs = append(inputs, command.CardCountInput{CardID: card.CardID, Count: card.Count})
	}
	return inputs
}

func toDeckCardCounts(cards []query.DeckCard) []model.DeckCardCount {
	counts := make([]model.DeckCardCount, 0, len(cards))
	for _, card := range cards {
		counts = append(counts, model.DeckCardCount{CardID: card.CardID, Count: card.Count})
	}
	return counts
}

// カードはローダーでまとめて引いてから、カードの一覧と同じ並びにする（並べるにはカード名・種類が要り、
// read model はそれを持たないため。core#24）。一覧の各デッキからの呼び出しは、ローダーが 1 回の読み出しに束ねる
func loadDeckCards(ctx context.Context, counts []model.DeckCardCount) ([]*model.DeckCard, error) {
	ids := make([]uuid.UUID, 0, len(counts))
	for _, count := range counts {
		ids = append(ids, count.CardID)
	}
	cards, err := cardLoader(ctx).LoadAll(ctx, ids)
	if err != nil {
		return nil, err
	}
	type loaded struct {
		card  query.Card
		count int
	}
	loadedCards := make([]loaded, 0, len(cards))
	for i, card := range cards {
		loadedCards = append(loadedCards, loaded{card: card, count: counts[i].Count})
	}
	slices.SortFunc(loadedCards, func(a, b loaded) int {
		return query.CompareCards(a.card, b.card)
	})
	result := make([]*model.DeckCard, 0, len(loadedCards))
	for _, l := range loadedCards {
		card, err := toCard(l.card)
		if err != nil {
			return nil, err
		}
		result = append(result, &model.DeckCard{Card: card, Count: l.count})
	}
	return result, nil
}

func toPageInfo(pageInfo pagination.PageInfo) *model.PageInfo {
	return &model.PageInfo{
		HasNextPage:     pageInfo.HasNextPage,
		HasPreviousPage: pageInfo.HasPreviousPage,
		StartCursor:     pageInfo.StartCursor,
		EndCursor:       pageInfo.EndCursor,
	}
}

// statuses の null（絞り込まない）と空のリスト（入力の誤り）は、application 層が見分けるため区別して渡す。
// プリセットデッキと NPC のデッキで enum の型が違うので、値ごとの写し方を受け取る
func toDeckFilter[S any](nameContains *string, statuses []S, toStatus func(S) (readmodel.DeckStatus, error)) (query.DeckFilter, error) {
	var converted []readmodel.DeckStatus
	if statuses != nil {
		converted = make([]readmodel.DeckStatus, 0, len(statuses))
		for _, status := range statuses {
			value, err := toStatus(status)
			if err != nil {
				return query.DeckFilter{}, err
			}
			converted = append(converted, value)
		}
	}
	return query.DeckFilter{NameContains: nameContains, Statuses: converted}, nil
}

func fromQueryPresetDeck(deck query.Deck) (*model.PresetDeck, error) {
	status, err := fromPresetDeckStatus(deck.Status)
	if err != nil {
		return nil, err
	}
	return &model.PresetDeck{
		ID: deck.ID, Name: deck.Name, Status: status, TotalCount: deck.TotalCount, Revision: deck.Revision,
		RegisteredAt: deck.RegisteredAt, UpdatedAt: deck.UpdatedAt, CardCounts: toDeckCardCounts(deck.Cards),
	}, nil
}

func toPresetDeckConnection(connection pagination.Connection[query.Deck]) (*model.PresetDeckConnection, error) {
	edges := make([]*model.PresetDeckEdge, 0, len(connection.Edges))
	for _, edge := range connection.Edges {
		node, err := fromQueryPresetDeck(edge.Node)
		if err != nil {
			return nil, err
		}
		edges = append(edges, &model.PresetDeckEdge{Cursor: edge.Cursor, Node: node})
	}
	return &model.PresetDeckConnection{Edges: edges, PageInfo: toPageInfo(connection.PageInfo)}, nil
}

func toPresetDeckFilter(filter *model.PresetDeckFilter) (query.DeckFilter, error) {
	if filter == nil {
		return query.DeckFilter{}, nil
	}
	return toDeckFilter(filter.NameContains, filter.Statuses, toPresetDeckStatus)
}

// enum の値と状態の対応を明示する（toCardStatus と同じ）
func toPresetDeckStatus(status model.PresetDeckStatus) (readmodel.DeckStatus, error) {
	switch status {
	case model.PresetDeckStatusDraft:
		return readmodel.DeckStatusDraft, nil
	case model.PresetDeckStatusPublished:
		return readmodel.DeckStatusPublished, nil
	case model.PresetDeckStatusRetired:
		return readmodel.DeckStatusRetired, nil
	default:
		return "", fmt.Errorf("graphql: unknown grant deck status: %s", status)
	}
}

func fromPresetDeckStatus(status readmodel.DeckStatus) (model.PresetDeckStatus, error) {
	switch status {
	case readmodel.DeckStatusDraft:
		return model.PresetDeckStatusDraft, nil
	case readmodel.DeckStatusPublished:
		return model.PresetDeckStatusPublished, nil
	case readmodel.DeckStatusRetired:
		return model.PresetDeckStatusRetired, nil
	default:
		return "", fmt.Errorf("graphql: unknown grant deck status: %q", status)
	}
}

func fromQueryNpcDeck(deck query.Deck) (*model.NpcDeck, error) {
	status, err := fromNpcDeckStatus(deck.Status)
	if err != nil {
		return nil, err
	}
	return &model.NpcDeck{
		ID: deck.ID, Name: deck.Name, Status: status, TotalCount: deck.TotalCount, Revision: deck.Revision,
		RegisteredAt: deck.RegisteredAt, UpdatedAt: deck.UpdatedAt, CardCounts: toDeckCardCounts(deck.Cards),
	}, nil
}

func toNpcDeckConnection(connection pagination.Connection[query.Deck]) (*model.NpcDeckConnection, error) {
	edges := make([]*model.NpcDeckEdge, 0, len(connection.Edges))
	for _, edge := range connection.Edges {
		node, err := fromQueryNpcDeck(edge.Node)
		if err != nil {
			return nil, err
		}
		edges = append(edges, &model.NpcDeckEdge{Cursor: edge.Cursor, Node: node})
	}
	return &model.NpcDeckConnection{Edges: edges, PageInfo: toPageInfo(connection.PageInfo)}, nil
}

func toNpcDeckFilter(filter *model.NpcDeckFilter) (query.DeckFilter, error) {
	if filter == nil {
		return query.DeckFilter{}, nil
	}
	return toDeckFilter(filter.NameContains, filter.Statuses, toNpcDeckStatus)
}

func toNpcDeckStatus(status model.NpcDeckStatus) (readmodel.DeckStatus, error) {
	switch status {
	case model.NpcDeckStatusDraft:
		return readmodel.DeckStatusDraft, nil
	case model.NpcDeckStatusPublished:
		return readmodel.DeckStatusPublished, nil
	case model.NpcDeckStatusRetired:
		return readmodel.DeckStatusRetired, nil
	default:
		return "", fmt.Errorf("graphql: unknown npc deck status: %s", status)
	}
}

func fromNpcDeckStatus(status readmodel.DeckStatus) (model.NpcDeckStatus, error) {
	switch status {
	case readmodel.DeckStatusDraft:
		return model.NpcDeckStatusDraft, nil
	case readmodel.DeckStatusPublished:
		return model.NpcDeckStatusPublished, nil
	case readmodel.DeckStatusRetired:
		return model.NpcDeckStatusRetired, nil
	default:
		return "", fmt.Errorf("graphql: unknown npc deck status: %q", status)
	}
}
