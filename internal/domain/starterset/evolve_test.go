package starterset_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregistered := starterset.Unregistered{}
	registered := starterset.Registered{}
	deleted := starterset.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    starterset.Lifecycle
	}{
		"unregistered": {history: noHistory, want: unregistered},
		"registered":   {history: fixture.draft, want: registered},
		// 公開はライフサイクルを変えない
		"published": {history: fixture.published, want: registered},
		"deleted":   {history: fixture.deleted, want: deleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			lifecycle, err := starterset.EvolveLifecycle(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, lifecycle)
		})
	}
}

func TestLifecycle_OnlyDeletedIsTerminal(t *testing.T) {
	require.False(t, starterset.Unregistered{}.IsTerminal())
	require.False(t, starterset.Registered{}.IsTerminal())
	require.True(t, starterset.Deleted{}.IsTerminal())
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	registered := starterset.Registered{}
	f := newFixture(t)
	other := f.other(t, 51)
	history := f.published(t)
	history = then(history, other.changeAvailability(t, master.AvailabilityUnavailable, other.draft(t)...))
	history = then(history, unavailablePresetDecks(t, 1))
	recorded := recordedEvents(history...)

	unlockPresetDecks, unlockPresetDecksErr := f.setUnlockPresetDecksCommand(t).Evolve(recorded)
	unlockBoards, unlockBoardsErr := f.setUnlockBoardsCommand(t).Evolve(recorded)
	unlockNPCAvatars, unlockNPCAvatarsErr := f.setUnlockNPCAvatarsCommand(t).Evolve(recorded)
	publish, publishErr := f.publishCommand(t, []int64{1, 2}, []int64{1}, []int64{1}).Evolve(recorded)

	require.NoError(t, unlockPresetDecksErr)
	require.NoError(t, unlockBoardsErr)
	require.NoError(t, unlockNPCAvatarsErr)
	require.NoError(t, publishErr)
	require.Equal(t, presetDeckIDs(t, 1, 2), unlockPresetDecks.PresetDeckIDs)
	require.Equal(t, boardIDs(t, 1), unlockBoards.BoardIDs)
	require.Equal(t, npcAvatarIDs(t, 1), unlockNPCAvatars.NPCAvatarIDs)
	require.Equal(t, starterset.PublishState{
		Lifecycle:     registered,
		Availability:  master.AvailabilityAvailable,
		Name:          startersettest.Name(t, "スターターセット"),
		PresetDeckIDs: presetDeckIDs(t, 1, 2),
		BoardIDs:      boardIDs(t, 1),
		NPCAvatarIDs:  npcAvatarIDs(t, 1),
		PresetDeckReferences: map[presetdeck.ID]master.PublishReference{
			presetDeckIDs(t, 1)[0]: {Available: false, Published: true},
			presetDeckIDs(t, 2)[0]: {Available: true, Published: true},
		},
		BoardReferences: map[board.ID]master.PublishReference{
			boardIDs(t, 1)[0]: {Available: true, Published: true},
		},
		NPCAvatarReferences: map[npcavatar.ID]master.PublishReference{
			npcAvatarIDs(t, 1)[0]: {Available: true, Published: true},
		},
	}, publish)
}

// 名前を使っているスターターセットは、名前のタグのイベントを順に当てて作る（変えた後は前の名前を手放す）
func TestEvolveRename_FollowsTheNameUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := f.draft(t)
	history = then(history, f.rename(t, "別のセット", history...))
	history = then(history, other.register(t, "スターターセット", history...))

	oldName := evolve(t, other.renameCommand(t, "スターターセット"), history...)
	newName := evolve(t, other.renameCommand(t, "別のセット"), history...)

	require.True(t, oldName.NameUsed)
	require.Equal(t, other.id, oldName.NameUser)
	require.True(t, newName.NameUsed)
	require.Equal(t, f.id, newName.NameUser)
	require.Equal(t, startersettest.Name(t, "スターターセット"), oldName.Current)
}
