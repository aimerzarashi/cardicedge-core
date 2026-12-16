package card_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredAt = time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         card.ID
	operatorID operator.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: cardtest.ID(t, 20), operatorID: operatorID}
}

// history を位置 1 から保存したものとして、ストアの Save と同じくタグごとに版を 1 から振る
func recordedEvents(history ...domain.Event) []domain.RecordedEvent {
	last := domain.NewVersions()
	recorded := make([]domain.RecordedEvent, len(history))
	for i, event := range history {
		var tags []domain.RecordedTag
		for _, tag := range event.Tags() {
			last[tag]++
			tags = append(tags, domain.RecordedTag{Tag: tag, Version: last[tag]})
		}
		recorded[i] = domain.RecordedEvent{Position: int64(i + 1), Event: event, Tags: tags}
	}
	return recorded
}

// Load と同じく、境界のタグのどれかを持つイベントだけを返す
func load[S any](b domain.Boundary[S], history ...domain.Event) []domain.RecordedEvent {
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if slices.ContainsFunc(recorded.Event.Tags(), func(tag domain.Tag) bool { return slices.Contains(b.Tags(), tag) }) {
			events = append(events, recorded)
		}
	}
	return events
}

// 境界を読んで状態を作る
func evolve[S any](t *testing.T, b domain.Boundary[S], history ...domain.Event) S {
	t.Helper()
	state, err := b.Evolve(load(b, history...))
	require.NoError(t, err)
	return state
}

// history の後に、境界を読んで判断する（判断の誤りを確かめるテストは、evolve で作った状態を Decide に直接渡す）
func decide[S, C any](t *testing.T, b domain.Boundary[S], decideFunc func(S, C, time.Time) ([]domain.Event, error), cmd C, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := decideFunc(evolve(t, b, history...), cmd, changedAt)
	require.NoError(t, err)
	return events
}

// 登録した後の記録（登録と名前の登録の 2 つのイベント）
func (f fixture) registerCreature(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	cardName := cardtest.Name(t, name)
	events, err := card.DecideCardRegisterCreature(
		evolve(t, card.CardRegisterCreatureBoundary(f.id, cardName), history...),
		card.CardRegisterCreatureCommand{CardID: f.id, PublicID: publicID, Name: cardName, RegisteredByOperatorID: f.operatorID},
		registeredAt,
	)
	require.NoError(t, err)
	return events
}

func (f fixture) registerItem(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	cardName := cardtest.Name(t, name)
	events, err := card.DecideCardRegisterItem(
		evolve(t, card.CardRegisterItemBoundary(f.id, cardName), history...),
		card.CardRegisterItemCommand{CardID: f.id, PublicID: publicID, Name: cardName, RegisteredByOperatorID: f.operatorID},
		registeredAt,
	)
	require.NoError(t, err)
	return events
}

func (f fixture) registerSpell(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	cardName := cardtest.Name(t, name)
	events, err := card.DecideCardRegisterSpell(
		evolve(t, card.CardRegisterSpellBoundary(f.id, cardName), history...),
		card.CardRegisterSpellCommand{CardID: f.id, PublicID: publicID, Name: cardName, RegisteredByOperatorID: f.operatorID},
		registeredAt,
	)
	require.NoError(t, err)
	return events
}

// 同じオペレーターが操作する、ほかの ID のカード
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	return fixture{id: cardtest.ID(t, value), operatorID: f.operatorID}
}

func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, card.CardPublishBoundary(f.id), card.DecideCardPublish, card.CardPublishCommand{CardID: f.id, PublishedByOperatorID: f.operatorID}, history...)
}

func (f fixture) retire(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, card.CardRetireBoundary(f.id), card.DecideCardRetire, card.CardRetireCommand{CardID: f.id, RetiredByOperatorID: f.operatorID}, history...)
}

// 準備中・公開中・使用不可のクリーチャーの記録
func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.registerCreature(t, "ドラゴン")
}

func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return append(history, f.publish(t, history...)...)
}

func (f fixture) retired(t *testing.T) []domain.Event {
	t.Helper()
	history := f.published(t)
	return append(history, f.retire(t, history...)...)
}

func (f fixture) status(t *testing.T, history ...domain.Event) card.Status {
	t.Helper()
	return evolve(t, card.CardPublishBoundary(f.id), history...).Status
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	cardName := cardtest.Name(t, name)
	return decide(t, card.CardRenameBoundary(f.id, cardName), card.DecideCardRename, card.CardRenameCommand{CardID: f.id, Name: cardName, ChangedByOperatorID: f.operatorID}, history...)
}

// 判断して、出たイベントを記録の後ろに足す
func then(history []domain.Event, events []domain.Event) []domain.Event {
	return append(slices.Clone(history), events...)
}

func drawCards(t *testing.T, count int) effect.SpellEffect {
	t.Helper()
	value, err := effect.NewDrawCount(count)
	require.NoError(t, err)
	return effect.NewDrawCardsSpellEffect(value)
}
