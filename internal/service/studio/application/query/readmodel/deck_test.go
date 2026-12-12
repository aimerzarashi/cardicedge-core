package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

func TestDeck_GrantDeckRegisteredAndNameEventsMakeEmptyDraftRow(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	deckID := grantdecktest.ID(t, 1)

	state := readmodel.Deck{}.
		EvolveGrantDeck(5, &grantdeck.GrantDeckRegisteredEvent{EventMeta: domain.NewEventMeta(at), GrantDeckID: deckID, PublicID: publicID, RegisteredByOperatorID: by}).
		EvolveGrantDeck(6, &grantdeck.GrantDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(at), Name: grantdecktest.Name(t, "Ｓtarter"), GrantDeckID: deckID})

	require.Equal(t, publicID, state.DeckID)
	require.Equal(t, "starter", state.SortName)
	require.Equal(t, readmodel.DeckStatusDraft, state.Status)
	require.Empty(t, state.Cards)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	require.Equal(t, readmodel.DeckMetadata{
		ID: publicID, Name: "Ｓtarter", Status: readmodel.DeckStatusDraft, Revision: 6, RegisteredAt: at, UpdatedAt: at,
	}, state.Metadata)
}

// 0 になったカードは持たない。前の状態のカードの一覧は書き換えない
func TestDeck_GrantDeckCardCountsChangedAddsDeltasAndDropsZero(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	later := at.Add(time.Hour)
	deckID := grantdecktest.ID(t, 1)
	first, second := cardtest.ID(t, 1), cardtest.ID(t, 2)
	changer := mustOperatorID(t, 11)
	registered := registeredGrantDeck(t, deckID, at)
	added := registered.EvolveGrantDeck(7, &grantdeck.GrantDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(at), GrantDeckID: deckID, ChangedByOperatorID: changer,
		Changes: []grantdeck.GrantDeckCardCountChange{{CardID: first, Delta: 3}, {CardID: second, Delta: 2}},
	})

	changed := added.EvolveGrantDeck(8, &grantdeck.GrantDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(later), GrantDeckID: deckID, ChangedByOperatorID: changer,
		Changes: []grantdeck.GrantDeckCardCountChange{{CardID: first, Delta: -3}, {CardID: second, Delta: 1}},
	})

	require.Equal(t, map[card.ID]int{first: 3, second: 2}, added.Cards)
	require.Equal(t, map[card.ID]int{second: 3}, changed.Cards)
	require.Equal(t, 3, changed.TotalCount())
	require.Equal(t, int64(8), changed.Metadata.Revision)
	require.Equal(t, later, changed.Metadata.UpdatedAt)
	require.Equal(t, changer, changed.UpdatedBy)
}

func TestDeck_GrantDeckLaterEventsAdvanceRevision(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	later := at.Add(time.Hour)
	deckID := grantdecktest.ID(t, 1)
	by := mustOperatorID(t, 12)
	tests := map[string]struct {
		event  domain.Event
		status readmodel.DeckStatus
		name   string
	}{
		"name_changed": {
			event: &grantdeck.GrantDeckNameChangedEvent{
				EventMeta: domain.NewEventMeta(later), PreviousName: grantdecktest.Name(t, "Starter"), Name: grantdecktest.Name(t, "Ｂasic"),
				GrantDeckID: deckID, ChangedByOperatorID: by,
			},
			status: readmodel.DeckStatusDraft,
			name:   "Ｂasic",
		},
		"published": {
			event:  &grantdeck.GrantDeckPublishedEvent{EventMeta: domain.NewEventMeta(later), GrantDeckID: deckID, PublishedByOperatorID: by},
			status: readmodel.DeckStatusPublished,
			name:   "Starter",
		},
		"retired": {
			event:  &grantdeck.GrantDeckRetiredEvent{EventMeta: domain.NewEventMeta(later), GrantDeckID: deckID, RetiredByOperatorID: by},
			status: readmodel.DeckStatusRetired,
			name:   "Starter",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := registeredGrantDeck(t, deckID, at).EvolveGrantDeck(9, tt.event)

			require.Equal(t, tt.status, state.Status)
			require.Equal(t, tt.status, state.Metadata.Status)
			require.Equal(t, tt.name, state.Metadata.Name)
			require.Equal(t, domain.NormalizeName(tt.name), state.SortName)
			require.Equal(t, int64(9), state.Metadata.Revision)
			require.Equal(t, later, state.Metadata.UpdatedAt)
			require.Equal(t, by, state.UpdatedBy)
		})
	}
}

func TestDeck_GrantDeckDeletedMarksRowDeleted(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	deckID := grantdecktest.ID(t, 1)

	state := registeredGrantDeck(t, deckID, at).EvolveGrantDeck(9, &grantdeck.GrantDeckDeletedEvent{
		EventMeta: domain.NewEventMeta(at), GrantDeckID: deckID, Name: grantdecktest.Name(t, "Starter"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

// NPC のデッキは配布デッキと同じ当て方（登録・名前・枚数・状態・削除）
func TestDeck_NPCDeckEventsMakeRowLikeGrantDeck(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	deckID := npcdecktest.ID(t, 1)
	cardID := cardtest.ID(t, 1)

	state := readmodel.Deck{}.
		EvolveNPCDeck(5, &npcdeck.NPCDeckRegisteredEvent{EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, PublicID: publicID, RegisteredByOperatorID: by}).
		EvolveNPCDeck(6, &npcdeck.NPCDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(at), Name: npcdecktest.Name(t, "Fire"), NPCDeckID: deckID}).
		EvolveNPCDeck(7, &npcdeck.NPCDeckCardCountsChangedEvent{
			EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, ChangedByOperatorID: by,
			Changes: []npcdeck.NPCDeckCardCountChange{{CardID: cardID, Delta: 2}},
		}).
		EvolveNPCDeck(8, &npcdeck.NPCDeckPublishedEvent{EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, PublishedByOperatorID: by})
	deleted := state.EvolveNPCDeck(9, &npcdeck.NPCDeckDeletedEvent{EventMeta: domain.NewEventMeta(at), NPCDeckID: deckID, Name: npcdecktest.Name(t, "Fire"), DeletedByOperatorID: by})

	require.Equal(t, publicID, state.DeckID)
	require.Equal(t, "fire", state.SortName)
	require.Equal(t, readmodel.DeckStatusPublished, state.Status)
	require.Equal(t, map[card.ID]int{cardID: 2}, state.Cards)
	require.Equal(t, int64(8), state.Metadata.Revision)
	require.True(t, deleted.Deleted)
}

// 登録と名前「Starter」を当てた行（revision は 6）
func registeredGrantDeck(t *testing.T, deckID grantdeck.ID, at time.Time) readmodel.Deck {
	t.Helper()
	return readmodel.Deck{}.
		EvolveGrantDeck(5, &grantdeck.GrantDeckRegisteredEvent{EventMeta: domain.NewEventMeta(at), GrantDeckID: deckID, PublicID: uuid.New(), RegisteredByOperatorID: mustOperatorID(t, 10)}).
		EvolveGrantDeck(6, &grantdeck.GrantDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(at), Name: grantdecktest.Name(t, "Starter"), GrantDeckID: deckID})
}
