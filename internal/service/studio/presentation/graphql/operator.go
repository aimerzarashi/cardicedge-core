package graphql

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

func fromQueryOperator(operator query.Operator) *model.Operator {
	emails := make([]*model.OperatorEmail, 0, len(operator.Emails))
	for _, email := range operator.Emails {
		emails = append(emails, &model.OperatorEmail{Email: email.Email, RegisteredAt: email.RegisteredAt})
	}
	subjects := make([]*model.OperatorSubject, 0, len(operator.Subjects))
	for _, subject := range operator.Subjects {
		subjects = append(subjects, &model.OperatorSubject{
			Email: subject.Email, Issuer: subject.Issuer, Subject: subject.Subject, LinkedAt: subject.LinkedAt,
		})
	}
	return &model.Operator{
		ID: operator.ID, RegisteredAt: operator.RegisteredAt, UpdatedAt: operator.UpdatedAt, Emails: emails, Subjects: subjects,
	}
}

func toOperatorConnection(connection pagination.Connection[query.Operator]) *model.OperatorConnection {
	edges := make([]*model.OperatorEdge, 0, len(connection.Edges))
	for _, edge := range connection.Edges {
		edges = append(edges, &model.OperatorEdge{Cursor: edge.Cursor, Node: fromQueryOperator(edge.Node)})
	}
	pageInfo := &model.PageInfo{
		HasNextPage:     connection.PageInfo.HasNextPage,
		HasPreviousPage: connection.PageInfo.HasPreviousPage,
		StartCursor:     connection.PageInfo.StartCursor,
		EndCursor:       connection.PageInfo.EndCursor,
	}
	return &model.OperatorConnection{Edges: edges, PageInfo: pageInfo}
}
