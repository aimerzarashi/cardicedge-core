package graphql

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

func fromQueryStarterSet(starterSet query.StarterSet) (*model.StarterSet, error) {
	availability, err := fromAvailability(starterSet.Availability)
	if err != nil {
		return nil, err
	}
	publication, err := fromPublication(starterSet.Publication)
	if err != nil {
		return nil, err
	}
	return &model.StarterSet{
		ID: starterSet.ID, Name: starterSet.Name, Availability: availability, Publication: publication, Revision: starterSet.Revision,
		RegisteredAt: starterSet.RegisteredAt, UpdatedAt: starterSet.UpdatedAt,
		UnlockPresetDeckIDs: starterSet.UnlockPresetDecks, UnlockBoardIDs: starterSet.UnlockBoards, UnlockNPCAvatarIDs: starterSet.UnlockNPCAvatars,
	}, nil
}

func toStarterSetConnection(connection pagination.Connection[query.StarterSet]) (*model.StarterSetConnection, error) {
	edges := make([]*model.StarterSetEdge, 0, len(connection.Edges))
	for _, edge := range connection.Edges {
		node, err := fromQueryStarterSet(edge.Node)
		if err != nil {
			return nil, err
		}
		edges = append(edges, &model.StarterSetEdge{Cursor: edge.Cursor, Node: node})
	}
	return &model.StarterSetConnection{Edges: edges, PageInfo: toPageInfo(connection.PageInfo)}, nil
}

func toStarterSetFilter(filter *model.StarterSetFilter) (query.StarterSetFilter, error) {
	if filter == nil {
		return query.StarterSetFilter{}, nil
	}
	availabilities, err := toAvailabilities(filter.Availabilities)
	if err != nil {
		return query.StarterSetFilter{}, err
	}
	publications, err := toPublications(filter.Publications)
	if err != nil {
		return query.StarterSetFilter{}, err
	}
	return query.StarterSetFilter{NameContains: filter.NameContains, Availabilities: availabilities, Publications: publications}, nil
}
