package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

// preset_decks と npc_decks は同じ書き方・読み方なので、表ごとの違いだけを持たせて同じテストを流す
type deckFixture struct {
	ctx   context.Context
	table string
	cards domain.Identifier[card.ID]
	// デッキの ID を発行し、内部 ID で行を読む関数を返す（内部 ID の型が表ごとに違うため）
	issue                func(t *testing.T) (uuid.UUID, func() (readmodel.Deck, error))
	upsert               func(context.Context, readmodel.Deck) error
	delete               func(context.Context, readmodel.Deck) error
	reader               *repository.DeckReader
	notFound             error
	registeredBy         operator.ID
	registeredByPublicID uuid.UUID
}

func deckFixtures() map[string]func(t *testing.T) deckFixture {
	return map[string]func(t *testing.T) deckFixture{
		"preset_decks": func(t *testing.T) deckFixture {
			f, registry, operators := newDeckFixtureBase(t, "preset_decks")
			decks := identifier.New(registry, presetdeck.NewID)
			writer := repository.NewPresetDeckWriter(decks, f.cards, operators)
			f.issue = func(t *testing.T) (uuid.UUID, func() (readmodel.Deck, error)) {
				t.Helper()
				deckID, publicID, err := decks.Issue(f.ctx)
				require.NoError(t, err)
				return publicID, func() (readmodel.Deck, error) {
					return writer.Get(f.ctx, deckID)
				}
			}
			f.upsert, f.delete = writer.Upsert, writer.Delete
			f.reader, f.notFound = repository.NewPresetDeckReader(), query.ErrPresetDeckNotFound
			return f
		},
		"npc_decks": func(t *testing.T) deckFixture {
			f, registry, operators := newDeckFixtureBase(t, "npc_decks")
			decks := identifier.New(registry, npcdeck.NewID)
			writer := repository.NewNPCDeckWriter(decks, f.cards, operators)
			f.issue = func(t *testing.T) (uuid.UUID, func() (readmodel.Deck, error)) {
				t.Helper()
				deckID, publicID, err := decks.Issue(f.ctx)
				require.NoError(t, err)
				return publicID, func() (readmodel.Deck, error) {
					return writer.Get(f.ctx, deckID)
				}
			}
			f.upsert, f.delete = writer.Upsert, writer.Delete
			f.reader, f.notFound = repository.NewNPCDeckReader(), query.ErrNPCDeckNotFound
			return f
		},
	}
}

func newDeckFixtureBase(t *testing.T, table string) (deckFixture, *domaindef.Registry, domain.Identifier[operator.ID]) {
	t.Helper()
	ctx := rdbtest.Tx(t)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	operators := identifier.New(registry, operator.NewID)
	registeredBy, registeredByPublicID, err := operators.Issue(ctx)
	require.NoError(t, err)
	return deckFixture{
		ctx: ctx, table: table, cards: identifier.New(registry, card.NewID),
		registeredBy: registeredBy, registeredByPublicID: registeredByPublicID,
	}, registry, operators
}

// 公開 ID だけの空の使用可・未公開の行（内部 ID で読み直さないもの）
func (f deckFixture) deck(sortName, name string) readmodel.Deck {
	id := uuid.New()
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	metadata := readmodel.DeckMetadata{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 1, RegisteredAt: at, UpdatedAt: at}
	return readmodel.Deck{
		DeckID: id, SortName: sortName, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Metadata: metadata,
		RegisteredBy: f.registeredBy, UpdatedBy: f.registeredBy, Cards: map[card.ID]int{},
	}
}

func (f deckFixture) put(t *testing.T, sortName, name string, publication readmodel.Publication) readmodel.Deck {
	t.Helper()
	state := f.deck(sortName, name)
	state.Publication, state.Metadata.Publication = publication, publication
	require.NoError(t, f.upsert(f.ctx, state))
	return state
}

func (f deckFixture) issueCard(t *testing.T) (card.ID, uuid.UUID) {
	t.Helper()
	cardID, publicID, err := f.cards.Issue(f.ctx)
	require.NoError(t, err)
	return cardID, publicID
}

func (f deckFixture) list(t *testing.T, condition query.ListDecksCondition) []string {
	t.Helper()
	rows, err := f.reader.List(f.ctx, condition)
	require.NoError(t, err)
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.Deck.Name
	}
	return names
}

// カードは公開 ID の順で metadata に書き、内部 ID に引き直して読む
func TestDeckWriter_GetReturnsUpsertedDeckByInternalID(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			publicID, get := f.issue(t)
			firstCard, _ := f.issueCard(t)
			secondCard, _ := f.issueCard(t)
			state := f.deck("fire", "Fire")
			state.DeckID, state.Metadata.ID = publicID, publicID
			state.Cards = map[card.ID]int{firstCard: 3, secondCard: 2}
			require.NoError(t, f.upsert(f.ctx, state))

			got, err := get()

			require.NoError(t, err)
			require.Equal(t, state, got)
		})
	}
}

func TestDeckWriter_GetRejectsDeckNotProjected(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			_, get := f.issue(t)

			_, err := get()

			require.ErrorIs(t, err, repository.ErrDeckNotProjected)
		})
	}
}

func TestDeckWriter_UpsertFailsForCardWithoutPublicID(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			state := f.deck("fire", "Fire")
			unknown, err := card.NewID(999999999)
			require.NoError(t, err)
			state.Cards = map[card.ID]int{unknown: 1}

			require.Error(t, f.upsert(f.ctx, state))
		})
	}
}

func TestDeckReader_GetReturnsDisplayValuesWithCardsInPublicIDOrder(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			firstCard, firstPublicID := f.issueCard(t)
			secondCard, secondPublicID := f.issueCard(t)
			state := f.deck("fire", "Ｆire")
			state.Cards = map[card.ID]int{firstCard: 3, secondCard: 2}
			require.NoError(t, f.upsert(f.ctx, state))
			want := []query.DeckCard{{CardID: firstPublicID, Count: 3}, {CardID: secondPublicID, Count: 2}}
			if secondPublicID.String() < firstPublicID.String() {
				want[0], want[1] = want[1], want[0]
			}

			got, err := f.reader.Get(f.ctx, state.DeckID)

			require.NoError(t, err)
			require.Equal(t, query.Deck{
				ID: state.DeckID, Name: "Ｆire", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Cards: want, TotalCount: 5, Revision: 1,
				RegisteredAt: state.Metadata.RegisteredAt, UpdatedAt: state.Metadata.UpdatedAt,
				RegisteredBy: f.registeredByPublicID, UpdatedBy: f.registeredByPublicID,
			}, got)
		})
	}
}

// 消した行は読めない。もう一度消してもエラーにしない
func TestDeckWriter_DeleteRemovesRow(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			state := f.put(t, "fire", "Fire", readmodel.PublicationUnpublished)

			require.NoError(t, f.delete(f.ctx, state))
			require.NoError(t, f.delete(f.ctx, state))

			_, err := f.reader.Get(f.ctx, state.DeckID)
			require.ErrorIs(t, err, f.notFound)
		})
	}
}

func TestDeckReader_ListsInSortNameOrderAndContinuesAfterCursor(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.put(t, "c", "C", readmodel.PublicationUnpublished)
			second := f.put(t, "b", "B", readmodel.PublicationUnpublished)
			f.put(t, "a", "A", readmodel.PublicationUnpublished)
			after := query.DeckListCursor{SortName: second.SortName, DeckID: second.DeckID}

			require.Equal(t, []string{"A", "B", "C"}, f.list(t, query.ListDecksCondition{Limit: 10}))
			require.Equal(t, []string{"A"}, f.list(t, query.ListDecksCondition{Limit: 1}))
			require.Equal(t, []string{"C"}, f.list(t, query.ListDecksCondition{After: &after, Limit: 10}))
		})
	}
}

func TestDeckReader_FiltersByPublicationsAndAvailabilities(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.put(t, "a", "Unpublished", readmodel.PublicationUnpublished)
			f.put(t, "b", "Published", readmodel.PublicationPublished)
			f.put(t, "c", "Changed", readmodel.PublicationChanged)

			names := f.list(t, query.ListDecksCondition{Publications: []readmodel.Publication{readmodel.PublicationPublished, readmodel.PublicationChanged}, Limit: 10})

			require.Equal(t, []string{"Published", "Changed"}, names)
			unavailable := f.deck("d", "Unavailable")
			unavailable.Availability, unavailable.Metadata.Availability = readmodel.AvailabilityUnavailable, readmodel.AvailabilityUnavailable
			require.NoError(t, f.upsert(f.ctx, unavailable))
			require.Equal(t, []string{"Unavailable"}, f.list(t, query.ListDecksCondition{
				Availabilities: []readmodel.Availability{readmodel.AvailabilityUnavailable}, Limit: 10,
			}))
		})
	}
}

// LIKE の記号（% _）は文字どおりに比べる
func TestDeckReader_FiltersByNameContainsLiterally(t *testing.T) {
	tests := []struct {
		name         string
		nameContains string
		want         []string
	}{
		{name: "percent", nameContains: "50%", want: []string{"50%off"}},
		{name: "underscore", nameContains: "a_b", want: []string{"a_b"}},
		{name: "partial", nameContains: "off", want: []string{"50%off", "50xoff"}},
	}
	for name, newFixture := range deckFixtures() {
		for _, tt := range tests {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				f := newFixture(t)
				for _, deckName := range []string{"50%off", "50xoff", "a_b", "axb"} {
					f.put(t, deckName, deckName, readmodel.PublicationUnpublished)
				}

				require.Equal(t, tt.want, f.list(t, query.ListDecksCondition{NameContains: tt.nameContains, Limit: 10}))
			})
		}
	}
}

// 状態の列は CHECK で守る（make publish-master が写すデッキの選びの根拠なので、read model でも列だけは守る）
func TestDecks_RejectUnknownAvailabilityAndPublication(t *testing.T) {
	for name, newFixture := range deckFixtures() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.put(t, "a", "Deck", readmodel.PublicationUnpublished)
			exec, err := rdb.GetExecutor(f.ctx)
			require.NoError(t, err)

			_, availabilityErr := exec.ExecContext(f.ctx, "UPDATE "+f.table+" SET availability = 'archived'")
			_, publicationErr := exec.ExecContext(f.ctx, "UPDATE "+f.table+" SET publication = 'archived'")

			require.Error(t, availabilityErr)
			require.Error(t, publicationErr)
		})
	}
}
