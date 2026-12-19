package presetdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
)

func TestDecideRegister_MakesAnEmptyDraftWithTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "火のデッキ")

	require.Equal(t, []domain.Event{
		&presetdeck.RegisteredEvent{
			EventMeta:              domain.NewEventMeta(changedAt),
			PresetDeckID:           f.id,
			PublicID:               publicID,
			Name:                   presetdecktest.Name(t, "火のデッキ"),
			RegisteredByOperatorID: f.operatorID,
		},
	}, events)
	require.Equal(t, []domain.Tag{
		presetdeck.SpecTag(f.id),
		presetdeck.LifecycleTag(f.id),
		presetdeck.NameTag(presetdecktest.Name(t, "火のデッキ")),
		presetdeck.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	require.Equal(t, presetdeck.StatusDraft, f.status(t, events...))
	require.Empty(t, f.cards(t, events...))
}

// 発行した ID のプリセットデッキがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegisteredOrDeleted(t *testing.T) {
	tests := map[string]func(f fixture, t *testing.T) []domain.Event{
		"registered": fixture.draft,
		"deleted":    fixture.deleted,
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.registerCommand(t, "水のデッキ"), history(f, t)...)

			require.ErrorIs(t, err, presetdeck.ErrInvalidPresetDeckState)
		})
	}
}

// 名前は状態によらずすべてのプリセットデッキの中で一意で、正規化した名前で比べる
func TestDecideRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)

	err := decideError(t, other.registerCommand(t, "ＡＢＣ"), f.register(t, "abc")...)

	require.ErrorIs(t, err, presetdeck.ErrNameAlreadyRegistered)
}
