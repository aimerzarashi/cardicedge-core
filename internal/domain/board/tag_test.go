package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
)

func TestNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, board.NameTag(boardtest.Name(t, " fire 草原 ")), board.NameTag(boardtest.Name(t, "Ｆire 草原")))
}
