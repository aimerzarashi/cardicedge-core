package starterset_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

// 登録は空の割り当ての使用可で、名前を一緒に名簿へ載せる
func TestDecideRegister_MakesADraftWithoutAssignmentsUnderTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "スターターセット")

	require.Equal(t, []domain.Event{
		&starterset.RegisteredEvent{
			EventMeta:              domain.NewEventMeta(changedAt),
			StarterSetID:           f.id,
			PublicID:               publicID,
			Name:                   startersettest.Name(t, "スターターセット"),
			RegisteredByOperatorID: f.operatorID,
		},
	}, events)
	require.Equal(t, []domain.Tag{
		starterset.UnlockPresetDecksSpecTag(f.id),
		starterset.UnlockBoardsSpecTag(f.id),
		starterset.UnlockNPCAvatarsSpecTag(f.id),
		starterset.LifecycleTag(f.id),
		starterset.AvailabilityTag(f.id),
		starterset.NameTag(startersettest.Name(t, "スターターセット")),
		starterset.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	require.Equal(t, master.AvailabilityAvailable, f.availability(t, events...))
	require.Empty(t, f.unlockPresetDecks(t, events...))
	require.Empty(t, f.unlockBoards(t, events...))
	require.Empty(t, f.unlockNPCAvatars(t, events...))
}

// 発行した ID のスターターセットがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegisteredOrDeleted(t *testing.T) {
	tests := map[string]func(f fixture, t *testing.T) []domain.Event{
		"registered": fixture.draft,
		"deleted":    fixture.deleted,
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.registerCommand(t, "別のセット"), history(f, t)...)

			require.ErrorIs(t, err, starterset.ErrInvalidStarterSetState)
		})
	}
}

// 名前は状態によらずすべてのスターターセットの中で一意で、正規化した名前で比べる
func TestDecideRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)

	err := decideError(t, other.registerCommand(t, "ＡＢＣ"), f.register(t, "abc")...)

	require.ErrorIs(t, err, starterset.ErrNameAlreadyRegistered)
}
