package npcavatar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
)

// 登録は空の割り当ての使用可で、名前を一緒に名簿へ載せる
func TestDecideRegister_MakesADraftWithoutAssignmentsUnderTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "ゴリガン")

	require.Equal(t, []domain.Event{
		&npcavatar.RegisteredEvent{
			EventMeta:              domain.NewEventMeta(changedAt),
			NPCAvatarID:            f.id,
			PublicID:               publicID,
			Name:                   npcavatartest.Name(t, "ゴリガン"),
			RegisteredByOperatorID: f.operatorID,
		},
	}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.DecksSpecTag(f.id),
		npcavatar.MindsetsSpecTag(f.id),
		npcavatar.LifecycleTag(f.id),
		npcavatar.AvailabilityTag(f.id),
		npcavatar.NameTag(npcavatartest.Name(t, "ゴリガン")),
		npcavatar.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	require.Equal(t, master.AvailabilityAvailable, f.availability(t, events...))
	require.Empty(t, f.decks(t, events...))
	require.Empty(t, f.mindsets(t, events...))
}

// 発行した ID の NPC のアバターがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegisteredOrDeleted(t *testing.T) {
	tests := map[string]func(f fixture, t *testing.T) []domain.Event{
		"registered": fixture.draft,
		"deleted":    fixture.deleted,
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.registerCommand(t, "森の番人"), history(f, t)...)

			require.ErrorIs(t, err, npcavatar.ErrInvalidNPCAvatarState)
		})
	}
}

// 名前は状態によらずすべての NPC のアバターの中で一意で、正規化した名前で比べる
func TestDecideRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)

	err := decideError(t, other.registerCommand(t, "ＡＢＣ"), f.register(t, "abc")...)

	require.ErrorIs(t, err, npcavatar.ErrNameAlreadyRegistered)
}
