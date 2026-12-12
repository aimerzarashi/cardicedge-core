package npcdecktest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
)

// テストでも値の型は生成関数で作る（factory_enforcer）。生成関数のエラーを毎回確かめると冗長なため、ここで確かめる

func ID(t testing.TB, value int64) npcdeck.ID {
	t.Helper()
	id, err := npcdeck.NewID(value)
	require.NoError(t, err)
	return id
}

func Name(t testing.TB, value string) npcdeck.Name {
	t.Helper()
	name, err := npcdeck.NewName(value)
	require.NoError(t, err)
	return name
}
