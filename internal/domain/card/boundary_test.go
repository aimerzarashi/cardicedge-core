package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 画面の revision と比べる位置は、境界が書くタグの最後のイベント（性能の変更は公開の位置で古くならず、公開も性能の変更で古くならない）
func TestCardBoundary_PositionIsTheLastEventOfTheTagItWrites(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, decide(t, card.CardChangeCostBoundary(f.id), card.DecideCardChangeCost, card.CardChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, history...))
	history = then(history, f.publish(t, history...))
	cost := card.CardChangeCostBoundary(f.id)
	publish := card.CardPublishBoundary(f.id)

	require.Equal(t, int64(3), cost.Position(load(cost, history...)))
	require.Equal(t, int64(4), publish.Position(load(publish, history...)))
	require.Equal(t, int64(2), cost.Condition(load(cost, history...)).Write[card.CardSpecTag(f.id)])
	require.Equal(t, int64(2), publish.Condition(load(publish, history...)).Write[card.CardLifecycleTag(f.id)])
}
