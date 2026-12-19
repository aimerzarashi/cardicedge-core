package presetdeck_test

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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
)

var (
	registeredAt = time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         presetdeck.ID
	operatorID operator.ID
	gameRuleID gamerule.ID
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
	gameRuleID, err := gamerule.NewID(30)
	require.NoError(t, err)
	return fixture{id: presetdecktest.ID(t, 20), operatorID: operatorID, gameRuleID: gameRuleID, matchSpec: matchSpec}
}

// 同じオペレーター・ルールで操作する、ほかの ID のプリセットデッキ
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	f.id = presetdecktest.ID(t, value)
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
		for _, tag := range event.WriteTags() {
			last[tag]++
			tags = append(tags, domain.RecordedTag{Tag: tag, Version: last[tag]})
		}
		recorded[i] = domain.RecordedEvent{Position: int64(i + 1), Event: event, Tags: tags}
	}
	return recorded
}

// Load と同じく、コマンドが読むタグのどれかを持つイベントだけを返す
func load[S any](command domain.Command[S], history ...domain.Event) []domain.RecordedEvent {
	readTags := slices.Concat(command.RevisionTags(), command.ReferenceTags())
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if slices.ContainsFunc(recorded.Event.WriteTags(), func(tag domain.Tag) bool { return slices.Contains(readTags, tag) }) {
			events = append(events, recorded)
		}
	}
	return events
}

func evolve[S any](t *testing.T, command domain.Command[S], history ...domain.Event) S {
	t.Helper()
	state, err := command.Evolve(load(command, history...))
	require.NoError(t, err)
	return state
}

// history の後に、コマンドが読んで判断する（判断の誤りを確かめるテストは decideError）
func decide[S any](t *testing.T, command domain.Command[S], history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := command.Decide(evolve(t, command, history...), changedAt)
	require.NoError(t, err)
	return events
}

func decideError[S any](t *testing.T, command domain.Command[S], history ...domain.Event) error {
	t.Helper()
	_, err := command.Decide(evolve(t, command, history...), changedAt)
	return err
}

func then(history []domain.Event, events []domain.Event) []domain.Event {
	return append(slices.Clone(history), events...)
}

// 登録した後の記録（名前も持つ登録のイベント）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.registerCommand(t, name), history...)
}

func (f fixture) registerCommand(t *testing.T, name string) presetdeck.RegisterCommand {
	t.Helper()
	return presetdeck.RegisterCommand{
		PresetDeckID: f.id, PublicID: publicID, Name: presetdecktest.Name(t, name), RegisteredByOperatorID: f.operatorID,
	}
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "火のデッキ")
}

// 使用可で公開できる記録（公開済みのカードをちょうど 5 枚）
func (f fixture) publishable(t *testing.T) []domain.Event {
	t.Helper()
	history := then(f.draft(t), f.gameRule())
	history = then(history, publishedCards(t, 1, 2))
	return then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 3, 2: 2}), history...))
}

func (f fixture) gameRule() []domain.Event {
	return []domain.Event{&gamerule.RegisteredEvent{GameRuleID: f.gameRuleID, MatchSpec: f.matchSpec}}
}

func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.publishable(t)
	return then(history, decide(t, f.publishCommand(t, 1, 2), history...))
}

// 削除した後の記録
func (f fixture) deleted(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.delete(t, history...))
}

// cardIDs は、呼ぶ側が先に読んだ、入っているカード
func (f fixture) publishCommand(t *testing.T, cardIDs ...int64) presetdeck.PublishCommand {
	t.Helper()
	var ids []card.ID
	for _, cardID := range cardIDs {
		ids = append(ids, cardtest.ID(t, cardID))
	}
	return presetdeck.PublishCommand{
		PresetDeckID: f.id, CardIDs: ids, GameRuleID: f.gameRuleID, PublishedByOperatorID: f.operatorID,
	}
}

func (f fixture) changeAvailability(t *testing.T, availability master.Availability, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.changeAvailabilityCommand(availability), history...)
}

func (f fixture) changeAvailabilityCommand(availability master.Availability) presetdeck.ChangeAvailabilityCommand {
	return presetdeck.ChangeAvailabilityCommand{
		PresetDeckID: f.id, Availability: availability, ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.deleteCommand(), history...)
}

func (f fixture) deleteCommand() presetdeck.DeleteCommand {
	return presetdeck.DeleteCommand{PresetDeckID: f.id, DeletedByOperatorID: f.operatorID}
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.renameCommand(t, name), history...)
}

func (f fixture) renameCommand(t *testing.T, name string) presetdeck.RenameCommand {
	t.Helper()
	return presetdeck.RenameCommand{PresetDeckID: f.id, Name: presetdecktest.Name(t, name), ChangedByOperatorID: f.operatorID}
}

// cards はカードの ID → 枚数
func (f fixture) setCountsCommand(t *testing.T, cards map[int64]int, remove ...int64) presetdeck.SetCardCountsCommand {
	t.Helper()
	set := map[card.ID]card.DeckQuantity{}
	for cardID, value := range cards {
		set[cardtest.ID(t, cardID)] = f.quantity(t, value)
	}
	var removed []card.ID
	for _, cardID := range remove {
		removed = append(removed, cardtest.ID(t, cardID))
	}
	return presetdeck.SetCardCountsCommand{PresetDeckID: f.id, Set: set, Remove: removed, MatchSpec: f.matchSpec, ChangedByOperatorID: f.operatorID}
}

func (f fixture) setCounts(t *testing.T, command presetdeck.SetCardCountsCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}

func (f fixture) cards(t *testing.T, history ...domain.Event) map[card.ID]card.DeckQuantity {
	t.Helper()
	return evolve(t, f.setCountsCommand(t, nil), history...).Cards
}

// カードの記録（登録・公開・使用可否）。プリセットデッキの判断はカードの中身を読まないので、ID だけを入れる
func registeredCards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &card.CreatureRegisteredEvent{CardID: cardtest.ID(t, value)})
	}
	return events
}

func publishedCards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredCards(t, values...)
	for _, value := range values {
		events = append(events, &card.CreaturePublishedEvent{CardID: cardtest.ID(t, value)})
	}
	return events
}

func unavailableCards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &card.AvailabilityChangedEvent{
			CardID: cardtest.ID(t, value), Availability: master.AvailabilityUnavailable,
		})
	}
	return events
}

func availableCards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &card.AvailabilityChangedEvent{
			CardID: cardtest.ID(t, value), Availability: master.AvailabilityAvailable,
		})
	}
	return events
}
