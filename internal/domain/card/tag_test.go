package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 名前の重なりは正規化した名前で比べる（全角・半角や前後の空白だけが違う名前を別にしない）
func TestCardNameTag_UsesNormalizedName(t *testing.T) {
	full := card.CardNameTag(cardtest.Name(t, "ＡＢＣ"))
	half := card.CardNameTag(cardtest.Name(t, " abc "))

	require.Equal(t, half, full)
}
