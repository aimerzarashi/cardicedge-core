package graphql

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

func fromQueryNPCAvatar(npcAvatar query.NPCAvatar) (*model.NpcAvatar, error) {
	availability, err := fromAvailability(npcAvatar.Availability)
	if err != nil {
		return nil, err
	}
	publication, err := fromPublication(npcAvatar.Publication)
	if err != nil {
		return nil, err
	}
	return &model.NpcAvatar{
		ID: npcAvatar.ID, Name: npcAvatar.Name, Availability: availability, Publication: publication, Revision: npcAvatar.Revision,
		RegisteredAt: npcAvatar.RegisteredAt, UpdatedAt: npcAvatar.UpdatedAt, DeckIDs: npcAvatar.Decks, MindsetIDs: npcAvatar.Mindsets,
	}, nil
}

func toNPCAvatarConnection(connection pagination.Connection[query.NPCAvatar]) (*model.NpcAvatarConnection, error) {
	edges := make([]*model.NpcAvatarEdge, 0, len(connection.Edges))
	for _, edge := range connection.Edges {
		node, err := fromQueryNPCAvatar(edge.Node)
		if err != nil {
			return nil, err
		}
		edges = append(edges, &model.NpcAvatarEdge{Cursor: edge.Cursor, Node: node})
	}
	return &model.NpcAvatarConnection{Edges: edges, PageInfo: toPageInfo(connection.PageInfo)}, nil
}

func toNPCAvatarFilter(filter *model.NpcAvatarFilter) (query.NPCAvatarFilter, error) {
	if filter == nil {
		return query.NPCAvatarFilter{}, nil
	}
	availabilities, err := toAvailabilities(filter.Availabilities)
	if err != nil {
		return query.NPCAvatarFilter{}, err
	}
	publications, err := toPublications(filter.Publications)
	if err != nil {
		return query.NPCAvatarFilter{}, err
	}
	return query.NPCAvatarFilter{NameContains: filter.NameContains, Availabilities: availabilities, Publications: publications}, nil
}
