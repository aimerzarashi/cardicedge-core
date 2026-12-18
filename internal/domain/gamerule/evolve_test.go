package gamerule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

func TestEvolveMatchSpec_ReadsTheLatestMatchSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changeMatchSpec(t, f.matchSpecCommand(t, 7), history...))

	spec, err := gamerule.EvolveMatchSpec(f.id, loadTags([]domain.Tag{gamerule.MatchSpecTag(f.id)}, history...))

	require.NoError(t, err)
	require.Equal(t, 7, spec.MaxHandCards.Int())
}

func TestEvolveNameUser_FindsTheRuleByNormalizedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ＡＢＣ")
	loaded := loadTags([]domain.Tag{gamerule.NameTag(searched)}, f.register(t, "abc")...)

	state, err := gamerule.EvolveNameUser(searched, loaded)

	require.NoError(t, err)
	require.Equal(t, gamerule.NameUserState{GameRuleID: f.id, Used: true}, state)
}

func TestEvolveNameUser_ReportsUnusedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ほかの名前")
	loaded := loadTags([]domain.Tag{gamerule.NameTag(searched)}, f.registered(t)...)

	state, err := gamerule.EvolveNameUser(searched, loaded)

	require.NoError(t, err)
	require.False(t, state.Used)
}
