package graphql

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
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

func toDeckFilter(
	nameContains *string, availabilityValues []model.Availability, publicationValues []model.Publication,
) (query.DeckFilter, error) {
	availabilities, err := toAvailabilities(availabilityValues)
	if err != nil {
		return query.DeckFilter{}, err
	}
	publications, err := toPublications(publicationValues)
	if err != nil {
		return query.DeckFilter{}, err
	}
	return query.DeckFilter{NameContains: nameContains, Availabilities: availabilities, Publications: publications}, nil
}

func fromQueryPresetDeck(deck query.Deck) (*model.PresetDeck, error) {
	availability, err := fromAvailability(deck.Availability)
	if err != nil {
		return nil, err
	}
	publication, err := fromPublication(deck.Publication)
	if err != nil {
		return nil, err
	}
	return &model.PresetDeck{
		ID: deck.ID, Name: deck.Name, Availability: availability, Publication: publication, TotalCount: deck.TotalCount, Revision: deck.Revision,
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
	return toDeckFilter(filter.NameContains, filter.Availabilities, filter.Publications)
}

func fromQueryNpcDeck(deck query.Deck) (*model.NpcDeck, error) {
	availability, err := fromAvailability(deck.Availability)
	if err != nil {
		return nil, err
	}
	publication, err := fromPublication(deck.Publication)
	if err != nil {
		return nil, err
	}
	return &model.NpcDeck{
		ID: deck.ID, Name: deck.Name, Availability: availability, Publication: publication, TotalCount: deck.TotalCount, Revision: deck.Revision,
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
	return toDeckFilter(filter.NameContains, filter.Availabilities, filter.Publications)
}
