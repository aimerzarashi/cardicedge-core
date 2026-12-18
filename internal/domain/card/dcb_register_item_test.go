package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 名簿は種類をまたいで 1 つなので、クリーチャーの名前はアイテムにも使えない。比べるのは正規化した名前
func TestDecideRegister_RejectsNameInUseAcrossKinds(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := f.registerCreature(t, "ドラゴン")
	name := cardtest.Name(t, " ドラゴン ")

	command := card.RegisterItemCommand{CardID: other.id, Name: name}

	_, err := command.Decide(evolve(t, command, history...), changedAt)

	require.ErrorIs(t, err, card.ErrCardNameAlreadyRegistered)
}
