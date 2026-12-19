package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

func TestDeck_PresetDeckRegisteredMakesEmptyDraftRowWithTheName(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	deckID := presetdecktest.ID(t, 1)

	state := readmodel.Deck{}.
		EvolvePresetDeck(6, &presetdeck.RegisteredEvent{
			EventMeta: domain.NewEventMeta(at), PresetDeckID: deckID, PublicID: publicID,
			Name: presetdecktest.Name(t, "Ｓtarter"), RegisteredByOperatorID: by,
		})

	require.Equal(t, publicID, state.DeckID)
	require.Equal(t, "starter", state.SortName)
	require.Equal(t, readmodel.AvailabilityAvailable, state.Availability)
	require.Equal(t, readmodel.PublicationUnpublished, state.Publication)
	require.Empty(t, state.Cards)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	require.Equal(t, readmodel.DeckMetadata{
		ID: publicID, Name: "Ｓtarter", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 6, RegisteredAt: at, UpdatedAt: at,
	}, state.Metadata)
}

// 0 になったカードは持たない。前の状態のカードの一覧は書き換えない
func TestDeck_PresetDeckCardCountsChangedAddsDeltasAndDropsZero(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	later := at.Add(time.Hour)
	deckID := presetdecktest.ID(t, 1)
	first, second := cardtest.ID(t, 1), cardtest.ID(t, 2)
	changer := mustOperatorID(t, 11)
	registered := registeredPresetDeck(t, deckID, at)
	added := registered.EvolvePresetDeck(7, &presetdeck.CardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(at), PresetDeckID: deckID, ChangedByOperatorID: changer,
		Changes: []presetdeck.CardCountChange{{CardID: first, Delta: 3}, {CardID: second, Delta: 2}},
	})

	changed := added.EvolvePresetDeck(8, &presetdeck.CardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(later), PresetDeckID: deckID, ChangedByOperatorID: changer,
		Changes: []presetdeck.CardCountChange{{CardID: first, Delta: -3}, {CardID: second, Delta: 1}},
	})

	require.Equal(t, map[card.ID]int{first: 3, second: 2}, added.Cards)
	require.Equal(t, map[card.ID]int{second: 3}, changed.Cards)
	require.Equal(t, 3, changed.TotalCount())
	require.Equal(t, int64(8), changed.Metadata.Revision)
	require.Equal(t, later, changed.Metadata.UpdatedAt)
	require.Equal(t, changer, changed.UpdatedBy)
}

func TestDeck_PresetDeckLaterEventsAdvanceRevision(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	later := at.Add(time.Hour)
	deckID := presetdecktest.ID(t, 1)
	by := mustOperatorID(t, 12)
	tests := map[string]struct {
		event        domain.Event
		availability readmodel.Availability
		publication  readmodel.Publication
		name         string
	}{
		"name_changed": {
			event: &presetdeck.NameChangedEvent{
				EventMeta: domain.NewEventMeta(later), PreviousName: presetdecktest.Name(t, "Starter"), Name: presetdecktest.Name(t, "Ｂasic"),
				PresetDeckID: deckID, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished,
			name: "Ｂasic",
		},
		"published": {
			event:        &presetdeck.PublishedEvent{EventMeta: domain.NewEventMeta(later), PresetDeckID: deckID, PublishedByOperatorID: by},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationPublished,
			name: "Starter",
		},
		"availability_changed": {
			event:        &presetdeck.AvailabilityChangedEvent{EventMeta: domain.NewEventMeta(later), PresetDeckID: deckID, Availability: master.AvailabilityUnavailable, ChangedByOperatorID: by},
			availability: readmodel.AvailabilityUnavailable, publication: readmodel.PublicationUnpublished,
			name: "Starter",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := registeredPresetDeck(t, deckID, at).EvolvePresetDeck(9, tt.event)

			require.Equal(t, tt.availability, state.Availability)
			require.Equal(t, tt.publication, state.Publication)
			require.Equal(t, tt.availability, state.Metadata.Availability)
			require.Equal(t, tt.publication, state.Metadata.Publication)
			require.Equal(t, tt.name, state.Metadata.Name)
			require.Equal(t, domain.NormalizeName(tt.name), state.SortName)
			require.Equal(t, int64(9), state.Metadata.Revision)
			require.Equal(t, later, state.Metadata.UpdatedAt)
			require.Equal(t, by, state.UpdatedBy)
		})
	}
}

func TestDeck_PresetDeckDeletedMarksRowDeleted(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	deckID := presetdecktest.ID(t, 1)

	state := registeredPresetDeck(t, deckID, at).EvolvePresetDeck(9, &presetdeck.DeletedEvent{
		EventMeta: domain.NewEventMeta(at), PresetDeckID: deckID, Name: presetdecktest.Name(t, "Starter"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

// NPC のデッキはプリセットデッキと同じ当て方（登録・枚数・状態・削除）
func TestDeck_NPCDeckEventsMakeRowLikePresetDeck(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	deckID := npcdecktest.ID(t, 1)
	cardID := cardtest.ID(t, 1)

	state := readmodel.Deck{}.
		EvolveNPCDeck(6, &npcdeck.RegisteredEvent{
			EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, PublicID: publicID,
			Name: npcdecktest.Name(t, "Fire"), RegisteredByOperatorID: by,
		}).
		EvolveNPCDeck(7, &npcdeck.CardCountsChangedEvent{
			EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, ChangedByOperatorID: by,
			Changes: []npcdeck.CardCountChange{{CardID: cardID, Delta: 2}},
		}).
		EvolveNPCDeck(8, &npcdeck.PublishedEvent{EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, PublishedByOperatorID: by})
	deleted := state.EvolveNPCDeck(9, &npcdeck.DeletedEvent{EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, Name: npcdecktest.Name(t, "Fire"), DeletedByOperatorID: by})

	require.Equal(t, publicID, state.DeckID)
	require.Equal(t, "fire", state.SortName)
	require.Equal(t, readmodel.PublicationPublished, state.Publication)
	require.Equal(t, map[card.ID]int{cardID: 2}, state.Cards)
	require.Equal(t, int64(8), state.Metadata.Revision)
	require.True(t, deleted.Deleted)
}

// 名前「Starter」で登録した行（revision は 6）
func registeredPresetDeck(t *testing.T, deckID presetdeck.ID, at time.Time) readmodel.Deck {
	t.Helper()
	return readmodel.Deck{}.
		EvolvePresetDeck(6, &presetdeck.RegisteredEvent{
			EventMeta: domain.NewEventMeta(at), PresetDeckID: deckID, PublicID: uuid.New(),
			Name: presetdecktest.Name(t, "Starter"), RegisteredByOperatorID: mustOperatorID(t, 10),
		})
}
