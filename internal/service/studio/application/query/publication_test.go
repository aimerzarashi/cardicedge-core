package query_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

func TestPublicationHandler_CandidatesPassesNormalizedCondition(t *testing.T) {
	var got query.ListPublishCandidatesCondition
	handler := query.NewPublicationHandler(func(_ context.Context, condition query.ListPublishCandidatesCondition) ([]query.PublishCandidate, error) {
		got = condition
		return nil, nil
	})

	_, err := handler.Candidates(t.Context(), query.PublishCandidateFilter{NameContains: ptr(" ＦＩＲＥ "), Kinds: []query.MasterKind{query.MasterKindCard}})

	require.NoError(t, err)
	require.Equal(t, query.ListPublishCandidatesCondition{NameContains: "fire", Kinds: []query.MasterKind{query.MasterKindCard}}, got)
}

func TestPublicationHandler_CandidatesReturnsEveryInvalidFilterWithoutReading(t *testing.T) {
	handler := query.NewPublicationHandler(func(context.Context, query.ListPublishCandidatesCondition) ([]query.PublishCandidate, error) {
		require.Fail(t, "must not read")
		return nil, nil
	})

	_, err := handler.Candidates(t.Context(), query.PublishCandidateFilter{NameContains: ptr(strings.Repeat("あ", 51)), Kinds: []query.MasterKind{}})

	require.Equal(t, input.Errors{&input.TooLong{Field: "filter.nameContains", Max: 50}, &input.Required{Field: "filter.kinds"}}, err)
}
