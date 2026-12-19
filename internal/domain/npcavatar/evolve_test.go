package npcavatar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregistered := npcavatar.Unregistered{}
	registered := npcavatar.Registered{}
	deleted := npcavatar.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    npcavatar.Lifecycle
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: unregistered},
		"registered":   {history: fixture.draft, want: registered},
		// 公開はライフサイクルを変えない
		"published": {history: fixture.published, want: registered},
		"deleted":   {history: fixture.deleted, want: deleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			lifecycle, err := npcavatar.EvolveLifecycle(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, lifecycle)
		})
	}
}

func TestLifecycle_OnlyDeletedIsTerminal(t *testing.T) {
	require.False(t, npcavatar.Unregistered{}.IsTerminal())
	require.False(t, npcavatar.Registered{}.IsTerminal())
	require.True(t, npcavatar.Deleted{}.IsTerminal())
}

// ほかの NPC のアバターのライフサイクルのイベントが並んでも、自分のタグを持つイベントだけを当てる
func TestEvolveLifecycle_IgnoresOtherNPCAvatars(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), f.other(t, 51).deleted(t))

	lifecycle, err := npcavatar.EvolveLifecycle(f.id, recordedEvents(history...))

	require.NoError(t, err)
	require.Equal(t, npcavatar.Registered{}, lifecycle)
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	registered := npcavatar.Registered{}
	f := newFixture(t)
	history := f.published(t)
	history = then(history, f.other(t, 51).changeAvailability(t, master.AvailabilityUnavailable, f.other(t, 51).register(t, "森の番人")...))
	history = then(history, unavailableDecks(t, 1))
	recorded := recordedEvents(history...)

	decks, decksErr := f.setDecksCommand(t).Evolve(recorded)
	mindsets, mindsetsErr := f.setMindsetsCommand(t).Evolve(recorded)
	published, publishedErr := f.publishCommand(t, []int64{1, 2}, []int64{1}).Evolve(recorded)

	require.NoError(t, decksErr)
	require.NoError(t, mindsetsErr)
	require.NoError(t, publishedErr)
	require.Equal(t, deckIDs(t, 1, 2), decks.NPCDeckIDs)
	require.Equal(t, mindsetIDs(t, 1), mindsets.NPCMindsetIDs)
	require.Equal(t, npcavatar.PublishState{
		Lifecycle:     registered,
		Availability:  master.AvailabilityAvailable,
		Name:          npcavatartest.Name(t, "ゴリガン"),
		NPCDeckIDs:    deckIDs(t, 1, 2),
		NPCMindsetIDs: mindsetIDs(t, 1),
		NPCDeckReferences: map[npcdeck.ID]master.PublishReference{
			deckIDs(t, 1)[0]: {Available: false, Published: true},
			deckIDs(t, 2)[0]: {Available: true, Published: true},
		},
		NPCMindsetReferences: map[npcmindset.ID]master.PublishReference{
			mindsetIDs(t, 1)[0]: {Available: true, Published: true},
		},
	}, published)
}

// 参照する側の公開から見た状態。削除したものは使用可と見ない
func TestEvolvePublishReference_FollowsTheEvents(t *testing.T) {
	neither := master.PublishReference{}
	availableOnly := master.PublishReference{Available: true}
	publishedOnly := master.PublishReference{Published: true}
	both := master.PublishReference{Available: true, Published: true}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    master.PublishReference
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: neither},
		"registered":   {history: fixture.draft, want: availableOnly},
		"published":    {history: fixture.published, want: both},
		"unavailable": {
			history: func(f fixture, t *testing.T) []domain.Event {
				history := f.published(t)
				return then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))
			},
			want: publishedOnly,
		},
		"deleted": {history: fixture.deleted, want: neither},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			reference, err := npcavatar.EvolvePublishReference(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, reference)
		})
	}
}
