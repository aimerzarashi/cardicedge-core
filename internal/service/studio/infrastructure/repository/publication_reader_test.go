package repository_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/aarondl/sqlboiler/v4/boil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

type insertableRow interface {
	Insert(ctx context.Context, exec boil.ContextExecutor, columns boil.Columns) error
}

func insertRows(t *testing.T, ctx context.Context, rows ...insertableRow) {
	t.Helper()
	exec, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	for _, row := range rows {
		require.NoError(t, row.Insert(ctx, exec, boil.Infer()))
	}
}

// 候補の一覧が使う項目だけの metadata
func candidateMetadata(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"name": name, "revision": 7})
	require.NoError(t, err)
	return raw
}

func candidateNames(candidates []query.PublishCandidate) []string {
	names := make([]string, len(candidates))
	for i, candidate := range candidates {
		names[i] = string(candidate.Kind) + ":" + candidate.Name
	}
	return names
}

// 参照される側の種類から並べ、同じ種類の中は名前の順にする
func TestPublicationReader_ListOrdersEveryKindByKindThenName(t *testing.T) {
	ctx := rdbtest.Tx(t)
	const available, unpublished = "available", "unpublished"
	insertRows(t, ctx,
		&models.StarterSet{StarterSetID: uuid.NewString(), SortName: "a", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "A")},
		&models.NPCAvatar{NPCAvatarID: uuid.NewString(), SortName: "a", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "A")},
		&models.NPCMindset{NPCMindsetID: uuid.NewString(), SortName: "a", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "A")},
		&models.Board{BoardID: uuid.NewString(), SortName: "a", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "A")},
		&models.NPCDeck{NPCDeckID: uuid.NewString(), SortName: "a", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "A")},
		&models.PresetDeck{PresetDeckID: uuid.NewString(), SortName: "a", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "A")},
		&models.Card{CardID: uuid.NewString(), CardType: 1, SortName: "b", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "B")},
		&models.Card{CardID: uuid.NewString(), CardType: 3, SortName: "a", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "A")},
	)

	candidates, err := repository.NewPublicationReader().List(ctx, query.ListPublishCandidatesCondition{})

	require.NoError(t, err)
	require.Equal(t, []string{
		"card:A", "card:B", "preset_deck:A", "npc_deck:A", "board:A", "npc_mindset:A", "npc_avatar:A", "starter_set:A",
	}, candidateNames(candidates))
}

func TestPublicationReader_ListFiltersByPublication(t *testing.T) {
	ctx := rdbtest.Tx(t)
	publishedID, changedID := uuid.New(), uuid.New()
	insertRows(t, ctx,
		&models.Card{CardID: publishedID.String(), CardType: 1, SortName: "a", Availability: "available", Publication: "published", Metadata: candidateMetadata(t, "A")},
		&models.Card{CardID: changedID.String(), CardType: 1, SortName: "b", Availability: "unavailable", Publication: "changed", Metadata: candidateMetadata(t, "B")},
		&models.Card{CardID: uuid.NewString(), CardType: 1, SortName: "c", Availability: "available", Publication: "unpublished", Metadata: candidateMetadata(t, "C")},
	)
	publishedAndChanged := query.ListPublishCandidatesCondition{
		Publications: []readmodel.Publication{readmodel.PublicationPublished, readmodel.PublicationChanged},
	}

	candidates, err := repository.NewPublicationReader().List(ctx, publishedAndChanged)

	require.NoError(t, err)
	require.Equal(t, []query.PublishCandidate{
		{
			Kind: query.MasterKindCard, ID: publishedID, Name: "A",
			Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationPublished, Revision: 7,
		},
		{
			Kind: query.MasterKindCard, ID: changedID, Name: "B",
			Availability: readmodel.AvailabilityUnavailable, Publication: readmodel.PublicationChanged, Revision: 7,
		},
	}, candidates)
}

// 名前の % と _ は、どの文字にも当たる記号でなく、その文字として探す
func TestPublicationReader_ListFiltersByKindAndName(t *testing.T) {
	ctx := rdbtest.Tx(t)
	const available, unpublished = "available", "unpublished"
	insertRows(t, ctx,
		&models.Card{CardID: uuid.NewString(), CardType: 1, SortName: "100%_fire", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "100%_Fire")},
		&models.Card{CardID: uuid.NewString(), CardType: 1, SortName: "100 fire", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "100 Fire")},
		&models.PresetDeck{PresetDeckID: uuid.NewString(), SortName: "100%_fire", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "100%_Fire")},
		&models.Board{BoardID: uuid.NewString(), SortName: "100%_fire", Availability: available, Publication: unpublished, Metadata: candidateMetadata(t, "100%_Fire")},
	)
	boardsAndPresetDecks := query.ListPublishCandidatesCondition{Kinds: []query.MasterKind{query.MasterKindBoard, query.MasterKindPresetDeck}}
	named := query.ListPublishCandidatesCondition{NameContains: "%_f"}
	namedCards := query.ListPublishCandidatesCondition{Kinds: []query.MasterKind{query.MasterKindCard}, NameContains: "%_f"}
	tests := []struct {
		name      string
		condition query.ListPublishCandidatesCondition
		want      []string
	}{
		{name: "kinds", condition: boardsAndPresetDecks, want: []string{"preset_deck:100%_Fire", "board:100%_Fire"}},
		{name: "name", condition: named, want: []string{"card:100%_Fire", "preset_deck:100%_Fire", "board:100%_Fire"}},
		{name: "kind_and_name", condition: namedCards, want: []string{"card:100%_Fire"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidates, err := repository.NewPublicationReader().List(ctx, tt.condition)

			require.NoError(t, err)
			require.Equal(t, tt.want, candidateNames(candidates))
		})
	}
}
