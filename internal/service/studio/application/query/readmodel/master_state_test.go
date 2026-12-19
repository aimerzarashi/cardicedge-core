package readmodel_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 公開の状態の移り方は、どのマスタでも同じ
func TestMasters_PublicationFollowsPublishAndLaterChanges(t *testing.T) {
	meta := domain.NewEventMeta(time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
	unavailable, available := master.AvailabilityUnavailable, master.AvailabilityAvailable
	unpublished := readmodel.PublicationUnpublished
	tests := map[string]struct {
		evolve  func(events ...domain.Event) readmodel.Publication
		publish domain.Event
		change  domain.Event
		revert  domain.Event
	}{
		"creature": {
			evolve:  evolvePublication(readmodel.Card{Publication: unpublished}, readmodel.Card.Evolve, cardPublication),
			publish: &card.CreaturePublishedEvent{EventMeta: meta},
			change:  &card.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &card.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"item": {
			evolve:  evolvePublication(readmodel.Card{Publication: unpublished}, readmodel.Card.Evolve, cardPublication),
			publish: &card.ItemPublishedEvent{EventMeta: meta},
			change:  &card.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &card.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"spell": {
			evolve:  evolvePublication(readmodel.Card{Publication: unpublished}, readmodel.Card.Evolve, cardPublication),
			publish: &card.SpellPublishedEvent{EventMeta: meta},
			change:  &card.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &card.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"preset_deck": {
			evolve:  evolvePublication(readmodel.Deck{Publication: unpublished}, readmodel.Deck.EvolvePresetDeck, deckPublication),
			publish: &presetdeck.PublishedEvent{EventMeta: meta},
			change:  &presetdeck.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &presetdeck.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"npc_deck": {
			evolve:  evolvePublication(readmodel.Deck{Publication: unpublished}, readmodel.Deck.EvolveNPCDeck, deckPublication),
			publish: &npcdeck.PublishedEvent{EventMeta: meta},
			change:  &npcdeck.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &npcdeck.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"board": {
			evolve: evolvePublication(readmodel.Board{Publication: unpublished}, readmodel.Board.Evolve, func(state readmodel.Board) (readmodel.Publication, readmodel.Publication) {
				return state.Publication, state.Metadata.Publication
			}),
			publish: &board.PublishedEvent{EventMeta: meta},
			change:  &board.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &board.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"npc_mindset": {
			evolve: evolvePublication(readmodel.NPCMindset{Publication: unpublished}, readmodel.NPCMindset.Evolve, func(state readmodel.NPCMindset) (readmodel.Publication, readmodel.Publication) {
				return state.Publication, state.Metadata.Publication
			}),
			publish: &npcmindset.PublishedEvent{EventMeta: meta},
			change:  &npcmindset.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &npcmindset.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"npc_avatar": {
			evolve: evolvePublication(readmodel.NPCAvatar{Publication: unpublished}, readmodel.NPCAvatar.Evolve, func(state readmodel.NPCAvatar) (readmodel.Publication, readmodel.Publication) {
				return state.Publication, state.Metadata.Publication
			}),
			publish: &npcavatar.PublishedEvent{EventMeta: meta},
			change:  &npcavatar.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &npcavatar.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
		"starter_set": {
			evolve: evolvePublication(readmodel.StarterSet{Publication: unpublished}, readmodel.StarterSet.Evolve, func(state readmodel.StarterSet) (readmodel.Publication, readmodel.Publication) {
				return state.Publication, state.Metadata.Publication
			}),
			publish: &starterset.PublishedEvent{EventMeta: meta},
			change:  &starterset.AvailabilityChangedEvent{EventMeta: meta, Availability: unavailable},
			revert:  &starterset.AvailabilityChangedEvent{EventMeta: meta, Availability: available},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, readmodel.PublicationUnpublished, tt.evolve(tt.change))
			require.Equal(t, readmodel.PublicationPublished, tt.evolve(tt.change, tt.publish))
			require.Equal(t, readmodel.PublicationChanged, tt.evolve(tt.publish, tt.change))
			require.Equal(t, readmodel.PublicationChanged, tt.evolve(tt.publish, tt.change, tt.revert))
			require.Equal(t, readmodel.PublicationPublished, tt.evolve(tt.publish, tt.change, tt.publish))
		})
	}
}

func TestNewAvailability_RejectsUnknownValue(t *testing.T) {
	_, err := readmodel.NewAvailability("archived")

	require.Error(t, err)
}

func TestNewPublication_RejectsUnknownValue(t *testing.T) {
	_, err := readmodel.NewPublication("archived")

	require.Error(t, err)
}

// 列の値と metadata の値が食い違ったら止める
func evolvePublication[S any](
	initial S,
	evolve func(state S, position int64, event domain.Event) S,
	publications func(state S) (column, metadata readmodel.Publication),
) func(events ...domain.Event) readmodel.Publication {
	return func(events ...domain.Event) readmodel.Publication {
		state := initial
		for i, event := range events {
			state = evolve(state, int64(i+1), event)
		}
		column, metadata := publications(state)
		if column != metadata {
			panic("publication of the column and the metadata differ: " + string(column) + ", " + string(metadata))
		}
		return column
	}
}

func cardPublication(state readmodel.Card) (readmodel.Publication, readmodel.Publication) {
	return state.Publication, state.Metadata.Publication
}

func deckPublication(state readmodel.Deck) (readmodel.Publication, readmodel.Publication) {
	return state.Publication, state.Metadata.Publication
}
