package starterset_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregistered := starterset.Unregistered{}
	draft := starterset.Registered{Status: starterset.StatusDraft}
	published := starterset.Registered{Status: starterset.StatusPublished}
	retired := starterset.Registered{Status: starterset.StatusRetired}
	deleted := starterset.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    starterset.Lifecycle
	}{
		"unregistered": {history: noHistory, want: unregistered},
		"draft":        {history: fixture.draft, want: draft},
		"published":    {history: fixture.published, want: published},
		"retired":      {history: fixture.retired, want: retired},
		"deleted":      {history: fixture.deleted, want: deleted},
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
	require.False(t, starterset.Registered{Status: starterset.StatusDraft}.IsTerminal())
	require.True(t, starterset.Deleted{}.IsTerminal())
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedPresetDecks(t, 1))
	history = then(history, publishedBoards(t, 2))
	history = then(history, publishedNPCAvatars(t, 3))
	history = then(history, f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1), history...))
	history = then(history, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 2), history...))
	history = then(history, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 3), history...))
	history = then(history, f.publish(t, history...))
	recorded := recordedEvents(history...)

	unlockPresetDecks, unlockPresetDecksErr := f.setUnlockPresetDecksCommand(t).Evolve(recorded)
	unlockBoards, unlockBoardsErr := f.setUnlockBoardsCommand(t).Evolve(recorded)
	unlockNPCAvatars, unlockNPCAvatarsErr := f.setUnlockNPCAvatarsCommand(t).Evolve(recorded)
	publish, publishErr := f.publishCommand().Evolve(recorded)

	require.NoError(t, errors.Join(unlockPresetDecksErr, unlockBoardsErr, unlockNPCAvatarsErr, publishErr))
	require.Equal(t, presetDeckIDs(t, 1), unlockPresetDecks.PresetDeckIDs)
	require.Equal(t, boardIDs(t, 2), unlockBoards.BoardIDs)
	require.Equal(t, npcAvatarIDs(t, 3), unlockNPCAvatars.NPCAvatarIDs)
	require.Equal(t, starterset.Registered{Status: starterset.StatusPublished}, publish.Lifecycle)
}

// 公開の枠は公開・使用不可を順に集め直す。ほかのスターターセットの記録も並ぶ
func TestEvolvePublish_TracksThePublishedSets(t *testing.T) {
	first := newFixture(t)
	second := first.other(t, 51)
	history := first.retired(t)
	history = then(history, second.draft(t))
	history = then(history, second.publish(t, history...))

	state := evolve(t, second.publishCommand(), history...)

	require.Equal(t, []starterset.ID{second.id}, state.PublishedStarterSetIDs)
	require.Equal(t, starterset.Registered{Status: starterset.StatusPublished}, state.Lifecycle)
}

// 公開の判定を通らずに、公開中のセットの公開・公開していないセットの使用不可が並ぶのは、壊れた記録
func TestEvolvePublish_RejectsABrokenHistory(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	publishedTwice := then(published, published[len(published)-1:])
	retiredOnly := then(f.draft(t), []domain.Event{
		&starterset.RetiredEvent{StarterSetID: startersettest.ID(t, 51)},
	})

	_, twiceErr := f.publishCommand().Evolve(recordedEvents(publishedTwice...))
	_, retireErr := f.retireCommand().Evolve(recordedEvents(retiredOnly...))

	require.ErrorIs(t, twiceErr, starterset.ErrInvalidStarterSetPublicationState)
	require.ErrorIs(t, retireErr, starterset.ErrInvalidStarterSetPublicationState)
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
