package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

// 登録のイベントは既定の重みを明示して持ち、2 つの重みとライフサイクルと使用可否と名簿のタグを書く
func TestDecideRegister_MakesADraftWithTheDefaultWeightsAndTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "バランス")

	require.Equal(t, []domain.Event{
		&npcmindset.RegisteredEvent{
			EventMeta:              domain.NewEventMeta(changedAt),
			NPCMindsetID:           f.id,
			PublicID:               publicID,
			Name:                   npcmindsettest.Name(t, "バランス"),
			ActionWeights:          npcmindset.DefaultActionWeights(),
			CriterionWeights:       npcmindset.DefaultCriterionWeights(),
			RegisteredByOperatorID: f.operatorID,
		},
	}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.ActionWeightsSpecTag(f.id),
		npcmindset.CriterionWeightsSpecTag(f.id),
		npcmindset.LifecycleTag(f.id),
		npcmindset.AvailabilityTag(f.id),
		npcmindset.NameTag(npcmindsettest.Name(t, "バランス")),
		npcmindset.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	require.Equal(t, npcmindset.DefaultActionWeights(), f.actionWeights(t, events...))
	require.Equal(t, npcmindset.DefaultCriterionWeights(), f.criterionWeights(t, events...))
	require.Equal(t, master.AvailabilityAvailable, f.availability(t, events...))
}

// 発行した ID の思考パターンがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegisteredOrDeleted(t *testing.T) {
	tests := map[string]func(f fixture, t *testing.T) []domain.Event{
		"registered": fixture.draft,
		"deleted":    fixture.deleted,
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.registerCommand(t, "侵略型"), history(f, t)...)

			require.ErrorIs(t, err, npcmindset.ErrInvalidNPCMindsetState)
		})
	}
}

// 名前は状態によらずすべての思考パターンの中で一意で、正規化した名前で比べる
func TestDecideRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 41)

	err := decideError(t, other.registerCommand(t, "ＡＢＣ"), f.register(t, "abc")...)

	require.ErrorIs(t, err, npcmindset.ErrNameAlreadyRegistered)
}
