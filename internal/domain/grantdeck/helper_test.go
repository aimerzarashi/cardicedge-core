package grantdeck_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredAt = time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         grantdeck.ID
	operatorID operator.ID
	// 合計 5 枚・同じカードは 3 枚まで（既定の 40 枚より小さくして確かめる）
	matchSpec gamerule.MatchSpec
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	total, err := card.NewDeckTotalCount(5)
	require.NoError(t, err)
	duplicates, err := card.NewMaxDeckQuantity(3)
	require.NoError(t, err)
	matchSpec := gamerule.DefaultMatchSpec()
	matchSpec.TotalCardCount, matchSpec.MaxCardDuplicates = total, duplicates
	return fixture{id: grantdecktest.ID(t, 20), operatorID: operatorID, matchSpec: matchSpec}
}

// 同じオペレーター・ルールで操作する、ほかの ID の配布デッキ
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	f.id = grantdecktest.ID(t, value)
	return f
}

func (f fixture) quantity(t *testing.T, value int) card.DeckQuantity {
	t.Helper()
	quantity, err := card.NewDeckQuantity(value, f.matchSpec.MaxCardDuplicates)
	require.NoError(t, err)
	return quantity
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

func then(history []domain.Event, events []domain.Event) []domain.Event {
	return append(slices.Clone(history), events...)
}

// 登録した後の記録（登録と名前の登録の 2 つのイベント）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	deckName := grantdecktest.Name(t, name)
	return decide(t, grantdeck.GrantDeckRegisterBoundary(f.id, deckName), grantdeck.DecideGrantDeckRegister, grantdeck.GrantDeckRegisterCommand{
		GrantDeckID: f.id, PublicID: publicID, Name: deckName, RegisteredByOperatorID: f.operatorID,
	}, history...)
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "火のデッキ")
}

func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.publish(t, history...))
}

func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, grantdeck.GrantDeckPublishBoundary(f.id), grantdeck.DecideGrantDeckPublish, grantdeck.GrantDeckPublishCommand{GrantDeckID: f.id, PublishedByOperatorID: f.operatorID}, history...)
}

func (f fixture) retire(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, grantdeck.GrantDeckRetireBoundary(f.id), grantdeck.DecideGrantDeckRetire, grantdeck.GrantDeckRetireCommand{GrantDeckID: f.id, RetiredByOperatorID: f.operatorID}, history...)
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, grantdeck.GrantDeckDeleteBoundary(f.id), grantdeck.DecideGrantDeckDelete, grantdeck.GrantDeckDeleteCommand{GrantDeckID: f.id, DeletedByOperatorID: f.operatorID}, history...)
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	deckName := grantdecktest.Name(t, name)
	return decide(t, grantdeck.GrantDeckRenameBoundary(f.id, deckName), grantdeck.DecideGrantDeckRename, grantdeck.GrantDeckRenameCommand{GrantDeckID: f.id, Name: deckName, ChangedByOperatorID: f.operatorID}, history...)
}

func (f fixture) status(t *testing.T, history ...domain.Event) grantdeck.Status {
	t.Helper()
	return evolve(t, grantdeck.GrantDeckPublishBoundary(f.id), history...).Status
}

// cards はカードの ID → 枚数
func (f fixture) setCountsCommand(t *testing.T, cards map[int64]int, remove ...int64) grantdeck.GrantDeckSetCardCountsCommand {
	t.Helper()
	set := map[card.ID]card.DeckQuantity{}
	for cardID, value := range cards {
		set[cardtest.ID(t, cardID)] = f.quantity(t, value)
	}
	var removed []card.ID
	for _, cardID := range remove {
		removed = append(removed, cardtest.ID(t, cardID))
	}
	return grantdeck.GrantDeckSetCardCountsCommand{GrantDeckID: f.id, Set: set, Remove: removed, MatchSpec: f.matchSpec, ChangedByOperatorID: f.operatorID}
}

// コマンドを動かす側と同じく、枚数を決めるカードを読むタグにした境界
func (f fixture) setCountsBoundary(cmd grantdeck.GrantDeckSetCardCountsCommand) domain.Boundary[grantdeck.GrantDeckSetCardCountsState] {
	cardIDs := make([]card.ID, 0, len(cmd.Set))
	for cardID := range cmd.Set {
		cardIDs = append(cardIDs, cardID)
	}
	slices.Sort(cardIDs)
	return grantdeck.GrantDeckSetCardCountsBoundary(f.id, cardIDs)
}

func (f fixture) setCounts(t *testing.T, cmd grantdeck.GrantDeckSetCardCountsCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.setCountsBoundary(cmd), grantdeck.DecideGrantDeckSetCardCounts, cmd, history...)
}

func (f fixture) cards(t *testing.T, history ...domain.Event) map[card.ID]card.DeckQuantity {
	t.Helper()
	return evolve(t, grantdeck.GrantDeckSetCardCountsBoundary(f.id, nil), history...).Cards
}

// カードの記録（ライフサイクルのタグに書く登録と公開・使用不可）。配布デッキの判断はライフサイクルの状態だけを読む
func registeredCards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &card.CardCreatureRegisteredEvent{CardID: cardtest.ID(t, value)})
	}
	return events
}

func publishedCards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredCards(t, values...)
	for _, value := range values {
		events = append(events, &card.CardPublishedEvent{CardID: cardtest.ID(t, value)})
	}
	return events
}

func retiredCards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &card.CardRetiredEvent{CardID: cardtest.ID(t, value)})
	}
	return events
}
