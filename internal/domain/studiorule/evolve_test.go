package studiorule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

func TestEvolveBoardSpec_ReadsTheLatestBoardSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changeBoardSpec(t, f.boardSpecCommand(t, 4, 16), history...))

	spec, err := studiorule.EvolveBoardSpec(f.id, loadTags([]domain.Tag{studiorule.BoardSpecTag(f.id)}, history...))

	require.NoError(t, err)
	require.Equal(t, boardSpecOf(t, 4, 16), spec)
}

func TestEvolveNameUser_FindsTheRuleByNormalizedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ＡＢＣ")
	loaded := loadTags([]domain.Tag{studiorule.NameTag(searched)}, f.register(t, "abc")...)

	state, err := studiorule.EvolveNameUser(searched, loaded)

	require.NoError(t, err)
	require.Equal(t, studiorule.NameUserState{StudioRuleID: f.id, Used: true}, state)
}

func TestEvolveNameUser_ReportsUnusedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ほかの名前")
	loaded := loadTags([]domain.Tag{studiorule.NameTag(searched)}, f.registered(t)...)

	state, err := studiorule.EvolveNameUser(searched, loaded)

	require.NoError(t, err)
	require.False(t, state.Used)
}
