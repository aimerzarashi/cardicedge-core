package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

type cardFixture struct {
	ctx                  context.Context
	cards                domain.Identifier[card.ID]
	writer               *repository.CardWriter
	registeredBy         operator.ID
	registeredByPublicID uuid.UUID
	updatedBy            operator.ID
	updatedByPublicID    uuid.UUID
}

func newCardFixture(t *testing.T) cardFixture {
	t.Helper()
	ctx := rdbtest.Tx(t)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	cards := identifier.New(registry, card.NewID)
	operators := identifier.New(registry, operator.NewID)
	registeredBy, registeredByPublicID, err := operators.Issue(ctx)
	require.NoError(t, err)
	updatedBy, updatedByPublicID, err := operators.Issue(ctx)
	require.NoError(t, err)
	return cardFixture{
		ctx: ctx, cards: cards, writer: repository.NewCardWriter(cards, operators),
		registeredBy: registeredBy, registeredByPublicID: registeredByPublicID,
		updatedBy: updatedBy, updatedByPublicID: updatedByPublicID,
	}
}

func (f cardFixture) card(cardType readmodel.CardType, sortName, name string) readmodel.Card {
	id := uuid.New()
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	metadata := readmodel.CardMetadata{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Cost: 10, Rarity: "normal", Revision: 1, RegisteredAt: at, UpdatedAt: at}
	return readmodel.Card{
		CardID: id, CardType: cardType, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, SortName: sortName, Metadata: metadata,
		RegisteredBy: f.registeredBy, UpdatedBy: f.updatedBy,
	}
}

func (f cardFixture) put(t *testing.T, cardType readmodel.CardType, sortName, name string) readmodel.Card {
	t.Helper()
	state := f.card(cardType, sortName, name)
	require.NoError(t, f.writer.Upsert(f.ctx, state))
	return state
}

func listAllCards(t *testing.T, ctx context.Context) []query.CardListRow {
	t.Helper()
	rows, err := repository.NewCardReader().List(ctx, query.ListCardsCondition{Limit: 100})
	require.NoError(t, err)
	return rows
}

func cardNames(rows []query.CardListRow) []string {
	result := make([]string, len(rows))
	for i, row := range rows {
		result[i] = row.Card.Name
	}
	return result
}

// 投影は内部 ID で引いて Evolve を当て直すので、書いた状態と同じ形で読み戻る
func TestCardWriter_GetReturnsUpsertedCardByInternalID(t *testing.T) {
	f := newCardFixture(t)
	cardID, publicID, err := f.cards.Issue(f.ctx)
	require.NoError(t, err)
	state := f.card(readmodel.CardTypeCreature, "dragon", "Dragon")
	state.CardID, state.Metadata.ID = publicID, publicID
	state.Metadata.Creature = &readmodel.CreatureMetadata{Elements: []string{"neutral"}, Attack: 10, HitPoints: 10, ItemRestrictions: []string{}, PlacementRestrictions: []string{}, Effects: []readmodel.EffectMetadata{}}
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	got, err := f.writer.Get(f.ctx, cardID)

	require.NoError(t, err)
	require.Equal(t, state, got)
}

func TestCardWriter_GetRejectsCardNotProjected(t *testing.T) {
	f := newCardFixture(t)
	cardID, _, err := f.cards.Issue(f.ctx)
	require.NoError(t, err)

	_, getErr := f.writer.Get(f.ctx, cardID)

	require.ErrorIs(t, getErr, repository.ErrCardNotProjected)
}

func TestCardWriter_UpsertFailsForOperatorWithoutPublicID(t *testing.T) {
	f := newCardFixture(t)
	state := f.card(readmodel.CardTypeCreature, "dragon", "Dragon")
	unknown, err := operator.NewID(999999999)
	require.NoError(t, err)
	state.RegisteredBy = unknown

	require.Error(t, f.writer.Upsert(f.ctx, state))
}

func TestCardReader_ListsUpsertedCardWithDisplayValuesAndCursor(t *testing.T) {
	f := newCardFixture(t)
	state := f.put(t, readmodel.CardTypeCreature, "dragon", "Ｄragon")

	rows := listAllCards(t, f.ctx)

	require.Len(t, rows, 1)
	got := rows[0].Card
	require.Equal(t, state.CardID, got.ID)
	require.Equal(t, readmodel.CardTypeCreature, got.Type)
	require.Equal(t, "Ｄragon", got.Name)
	require.Equal(t, readmodel.PublicationUnpublished, got.Publication)
	require.EqualValues(t, 1, got.Revision)
	require.Equal(t, state.Metadata.RegisteredAt, got.RegisteredAt.UTC())
	require.Equal(t, state.Metadata.UpdatedAt, got.UpdatedAt.UTC())
	require.Equal(t, f.registeredByPublicID, got.RegisteredBy)
	require.Equal(t, f.updatedByPublicID, got.UpdatedBy)
	require.Equal(t, query.CardListCursor{CardType: readmodel.CardTypeCreature, SortName: "dragon", CardID: state.CardID}, rows[0].Cursor)
}

func TestCardWriter_UpsertOverwritesSameCard(t *testing.T) {
	f := newCardFixture(t)
	state := f.put(t, readmodel.CardTypeCreature, "dragon", "Dragon")
	state.SortName = "goblin"
	state.Metadata.Name = "Goblin"

	require.NoError(t, f.writer.Upsert(f.ctx, state))

	require.Equal(t, []string{"Goblin"}, cardNames(listAllCards(t, f.ctx)))
}

func TestCardReader_OrdersByCardTypeThenSortName(t *testing.T) {
	f := newCardFixture(t)
	f.put(t, readmodel.CardTypeSpell, "a", "Spell A")
	f.put(t, readmodel.CardTypeItem, "a", "Item A")
	f.put(t, readmodel.CardTypeCreature, "b", "Creature B")
	f.put(t, readmodel.CardTypeCreature, "a", "Creature A")

	require.Equal(t, []string{"Creature A", "Creature B", "Item A", "Spell A"}, cardNames(listAllCards(t, f.ctx)))
}

func TestCardReader_ContinuesAfterCursor(t *testing.T) {
	f := newCardFixture(t)
	f.put(t, readmodel.CardTypeCreature, "a", "Creature A")
	second := f.put(t, readmodel.CardTypeCreature, "b", "Creature B")
	f.put(t, readmodel.CardTypeItem, "a", "Item A")
	after := query.CardListCursor{CardType: second.CardType, SortName: second.SortName, CardID: second.CardID}

	rows, err := repository.NewCardReader().List(f.ctx, query.ListCardsCondition{After: &after, Limit: 10})

	require.NoError(t, err)
	require.Equal(t, []string{"Item A"}, cardNames(rows))
}

func TestCardReader_LimitsRows(t *testing.T) {
	f := newCardFixture(t)
	f.put(t, readmodel.CardTypeCreature, "a", "Creature A")
	f.put(t, readmodel.CardTypeCreature, "b", "Creature B")

	rows, err := repository.NewCardReader().List(f.ctx, query.ListCardsCondition{Limit: 1})

	require.NoError(t, err)
	require.Equal(t, []string{"Creature A"}, cardNames(rows))
}

func TestCardReader_FiltersByCardTypes(t *testing.T) {
	f := newCardFixture(t)
	f.put(t, readmodel.CardTypeCreature, "a", "Creature A")
	f.put(t, readmodel.CardTypeItem, "a", "Item A")
	f.put(t, readmodel.CardTypeSpell, "a", "Spell A")

	rows, err := repository.NewCardReader().List(f.ctx, query.ListCardsCondition{
		Types: []readmodel.CardType{readmodel.CardTypeCreature, readmodel.CardTypeSpell}, Limit: 10,
	})

	require.NoError(t, err)
	require.Equal(t, []string{"Creature A", "Spell A"}, cardNames(rows))
}

func TestCardReader_FiltersByPublications(t *testing.T) {
	f := newCardFixture(t)
	f.put(t, readmodel.CardTypeCreature, "a", "Unpublished")
	published := f.card(readmodel.CardTypeCreature, "b", "Published")
	published.Publication = readmodel.PublicationPublished
	published.Metadata.Publication = readmodel.PublicationPublished
	published.Metadata.Revision = 2
	require.NoError(t, f.writer.Upsert(f.ctx, published))
	changed := f.card(readmodel.CardTypeCreature, "c", "Changed")
	changed.Publication = readmodel.PublicationChanged
	changed.Metadata.Publication = readmodel.PublicationChanged
	require.NoError(t, f.writer.Upsert(f.ctx, changed))

	rows, err := repository.NewCardReader().List(f.ctx, query.ListCardsCondition{
		Publications: []readmodel.Publication{readmodel.PublicationPublished, readmodel.PublicationChanged}, Limit: 10,
	})

	require.NoError(t, err)
	require.Equal(t, []string{"Published", "Changed"}, cardNames(rows))
	require.Equal(t, readmodel.PublicationPublished, rows[0].Card.Publication)
	require.EqualValues(t, 2, rows[0].Card.Revision)
}

func TestCardReader_FiltersByAvailabilities(t *testing.T) {
	f := newCardFixture(t)
	f.put(t, readmodel.CardTypeCreature, "a", "Available")
	unavailable := f.card(readmodel.CardTypeCreature, "b", "Unavailable")
	unavailable.Availability, unavailable.Metadata.Availability = readmodel.AvailabilityUnavailable, readmodel.AvailabilityUnavailable
	require.NoError(t, f.writer.Upsert(f.ctx, unavailable))

	rows, err := repository.NewCardReader().List(f.ctx, query.ListCardsCondition{
		Availabilities: []readmodel.Availability{readmodel.AvailabilityUnavailable}, Limit: 10,
	})

	require.NoError(t, err)
	require.Equal(t, []string{"Unavailable"}, cardNames(rows))
	require.Equal(t, readmodel.AvailabilityUnavailable, rows[0].Card.Availability)
}

// 状態の列は CHECK で守る（make publish-master が写すカードの選びの根拠なので、read model でも列だけは守る）
func TestCards_RejectsUnknownAvailabilityAndPublication(t *testing.T) {
	f := newCardFixture(t)
	f.put(t, readmodel.CardTypeCreature, "a", "Card")
	exec, err := rdb.GetExecutor(f.ctx)
	require.NoError(t, err)

	_, availabilityErr := exec.ExecContext(f.ctx, `UPDATE cards SET availability = 'archived'`)
	_, publicationErr := exec.ExecContext(f.ctx, `UPDATE cards SET publication = 'archived'`)

	require.Error(t, availabilityErr)
	require.Error(t, publicationErr)
}

// LIKE の記号（% _）は文字どおりに比べる
func TestCardReader_FiltersByNameContainsLiterally(t *testing.T) {
	tests := []struct {
		name         string
		nameContains string
		want         []string
	}{
		{name: "percent", nameContains: "50%", want: []string{"50%off"}},
		{name: "underscore", nameContains: "a_b", want: []string{"a_b"}},
		{name: "partial", nameContains: "off", want: []string{"50%off", "50xoff"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCardFixture(t)
			for _, name := range []string{"50%off", "50xoff", "a_b", "axb"} {
				f.put(t, readmodel.CardTypeCreature, name, name)
			}

			rows, err := repository.NewCardReader().List(f.ctx, query.ListCardsCondition{NameContains: tt.nameContains, Limit: 10})

			require.NoError(t, err)
			require.Equal(t, tt.want, cardNames(rows))
		})
	}
}

// 無いカードは結果に含めない
func TestCardReader_GetsCardsByPublicID(t *testing.T) {
	f := newCardFixture(t)
	dragon := f.put(t, readmodel.CardTypeCreature, "dragon", "Dragon")
	potion := f.put(t, readmodel.CardTypeItem, "potion", "Potion")
	f.put(t, readmodel.CardTypeSpell, "fire", "Fire")

	cards, err := repository.NewCardReader().Get(f.ctx, []uuid.UUID{dragon.CardID, potion.CardID, uuid.New()})

	require.NoError(t, err)
	require.Len(t, cards, 2)
	require.Equal(t, "Dragon", cards[dragon.CardID].Name)
	require.Equal(t, readmodel.CardTypeCreature, cards[dragon.CardID].Type)
	require.Equal(t, "Potion", cards[potion.CardID].Name)
	require.Equal(t, readmodel.CardTypeItem, cards[potion.CardID].Type)
}
