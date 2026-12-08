package graphql

import (
	"context"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

// 実装は query.OperatorHandler
type OperatorReader interface {
	Me(ctx context.Context) (query.Operator, error)
	List(ctx context.Context, first *int, after *string) (pagination.Connection[query.Operator], error)
}

// DCB での作り直しの途中（core#220）。操作は Step ごとに足し、まだの resolver は gqlgen の雛形（panic）のまま
type Resolver struct {
	operators OperatorReader
}

func NewResolver(operators OperatorReader) *Resolver {
	return &Resolver{operators: operators}
}
