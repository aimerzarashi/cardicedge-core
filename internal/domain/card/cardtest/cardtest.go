package cardtest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// テストでも値の型は生成関数で作る（検証を通らない値でテストしないため。factory_enforcer）。
// 生成関数のエラーを毎回確かめると冗長なため、ここで確かめる

func ID(t testing.TB, value int64) card.ID {
	t.Helper()
	id, err := card.NewID(value)
	require.NoError(t, err)
	return id
}

func Name(t testing.TB, value string) card.Name {
	t.Helper()
	name, err := card.NewName(value)
	require.NoError(t, err)
	return name
}

func Cost(t testing.TB, value int) card.Cost {
	t.Helper()
	cost, err := card.NewCost(value)
	require.NoError(t, err)
	return cost
}

func CreatureElements(t testing.TB, values ...string) card.CreatureElements {
	t.Helper()
	elements, err := card.NewCreatureElements(values)
	require.NoError(t, err)
	return elements
}

func Attack(t testing.TB, value int) card.Attack {
	t.Helper()
	attack, err := card.NewAttack(value)
	require.NoError(t, err)
	return attack
}

func HitPoints(t testing.TB, value int) card.HitPoints {
	t.Helper()
	hitPoints, err := card.NewHitPoints(value)
	require.NoError(t, err)
	return hitPoints
}

func ItemRestrictions(t testing.TB, values ...string) card.ItemRestrictions {
	t.Helper()
	restrictions, err := card.NewItemRestrictions(values)
	require.NoError(t, err)
	return restrictions
}

func PlacementRestrictions(t testing.TB, values ...string) card.PlacementRestrictions {
	t.Helper()
	restrictions, err := card.NewPlacementRestrictions(values)
	require.NoError(t, err)
	return restrictions
}

func ItemCategory(t testing.TB, value string) card.ItemCategory {
	t.Helper()
	category, err := card.NewItemCategory(value)
	require.NoError(t, err)
	return category
}
