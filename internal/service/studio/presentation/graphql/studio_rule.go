package graphql

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

func fromQueryStudioRule(studioRule query.StudioRule) *model.StudioRule {
	return &model.StudioRule{
		ID:        studioRule.ID,
		Name:      studioRule.Name,
		Revision:  studioRule.Revision,
		BoardSpec: &model.StudioRuleBoardSpec{MinSize: studioRule.BoardSpec.MinSize, MaxSize: studioRule.BoardSpec.MaxSize},
	}
}

func toStudioRuleConnection(connection pagination.Connection[query.StudioRule]) *model.StudioRuleConnection {
	edges := make([]*model.StudioRuleEdge, 0, len(connection.Edges))
	for _, edge := range connection.Edges {
		edges = append(edges, &model.StudioRuleEdge{Cursor: edge.Cursor, Node: fromQueryStudioRule(edge.Node)})
	}
	return &model.StudioRuleConnection{Edges: edges, PageInfo: toPageInfo(connection.PageInfo)}
}
