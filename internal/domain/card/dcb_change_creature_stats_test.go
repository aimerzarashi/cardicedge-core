package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 片方の値だけ変わるときも、変わらない側の値を含めて 1 つのイベントにする
func TestDecideCardChangeCreatureStats_EmitsEventWhenOnlyOneValueChanges(t *testing.T) {
	f := newFixture(t)

	events := decide(t, card.CardChangeCreatureStatsBoundary(f.id), card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{CardID: f.id, Attack: card.DefaultAttack, HitPoints: cardtest.HitPoints(t, 11)}, f.draft(t)...)

	require.Len(t, events, 1)
	require.Equal(t, card.DefaultAttack, events[0].(*card.CardCreatureStatsChangedEvent).Attack)
	require.Equal(t, cardtest.HitPoints(t, 11), events[0].(*card.CardCreatureStatsChangedEvent).HitPoints)
}
