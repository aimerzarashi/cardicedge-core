package grantdecktest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

// テストでも値の型は生成関数で作る（factory_enforcer）。生成関数のエラーを毎回確かめると冗長なため、ここで確かめる

func ID(t testing.TB, value int64) grantdeck.ID {
	t.Helper()
	id, err := grantdeck.NewID(value)
	require.NoError(t, err)
	return id
}

func Name(t testing.TB, value string) grantdeck.Name {
	t.Helper()
	name, err := grantdeck.NewName(value)
	require.NoError(t, err)
	return name
}
