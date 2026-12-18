package gamerule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

func TestDecideRegister_RecordsDefaultSpecsAndTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "デフォルト")

	require.Equal(t, []domain.Event{
		&gamerule.RegisteredEvent{
			EventMeta: domain.NewEventMeta(changedAt), GameRuleID: f.id, PublicID: publicID,
			Name:       name(t, "デフォルト"),
			PlayerSpec: gamerule.DefaultPlayerSpec(), MatchSpec: gamerule.DefaultMatchSpec(),
		},
	}, events)
}

func TestDecideRegister_TagsTheRuleWithLifecycleBothSpecsAndName(t *testing.T) {
	f := newFixture(t)

	events := f.registered(t)

	require.ElementsMatch(
		t,
		[]domain.Tag{
			gamerule.LifecycleTag(f.id),
			gamerule.PlayerSpecTag(f.id),
			gamerule.MatchSpecTag(f.id),
			gamerule.NameTag(name(t, "デフォルト")),
		},
		events[0].WriteTags(),
	)
}

// 発行した ID のルールがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.registerCommand(t, "別の名前"), f.registered(t)...)

	require.ErrorIs(t, err, gamerule.ErrInvalidGameRuleState)
}

// 名前はすべてのルールの中で一意で、正規化した名前で比べる
func TestDecideRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 8)

	err := decideError(t, other.registerCommand(t, "ＡＢＣ"), f.register(t, "abc")...)

	require.ErrorIs(t, err, gamerule.ErrNameAlreadyRegistered)
}
