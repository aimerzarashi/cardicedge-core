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

func (f fixture) quantity(t *testing.T, value int) card.DeckQuantity {
	t.Helper()
	quantity, err := card.NewDeckQuantity(value, f.matchSpec.MaxCardDuplicates)
	require.NoError(t, err)
	return quantity
}

type decideFunc[C any] func(grantdeck.GrantDeckState, C, time.Time) ([]domain.Event, error)

// Decide して、出たイベントを 1 回の保存として当てる。変わらない操作ではイベントが無く、状態もそのまま
func apply[C any](t *testing.T, state grantdeck.GrantDeckState, decide decideFunc[C], cmd C) (grantdeck.GrantDeckState, []domain.Event) {
	t.Helper()
	events, err := decide(state, cmd, changedAt)
	require.NoError(t, err)
	if len(events) == 0 {
		return state, events
	}
	return saved(t, state, events), events
}

// 保存したものとして、状態と同じ境界（性能・ライフサイクルの状態）で当てる。位置は今の位置の次から振る
func saved(t *testing.T, state grantdeck.GrantDeckState, events []domain.Event) grantdeck.GrantDeckState {
	t.Helper()
	switch s := state.(type) {
	case grantdeck.GrantDeck:
		next, err := grantdeck.EvolveGrantDeck(s, recordedEvents(s.GetVersions(), s.Position+1, events...))
		require.NoError(t, err)
		return next
	case grantdeck.GrantDeckLifecycle:
		next, err := grantdeck.EvolveGrantDeckLifecycle(s, recordedEvents(s.GetVersions(), s.Position+1, events...))
		require.NoError(t, err)
		return next
	default:
		require.FailNow(t, "saved needs a registered state")
		return nil
	}
}

// 登録のイベントを位置 1 から保存したものとして、性能の境界で読む
func specOf(t *testing.T, grantDeckID grantdeck.ID, registered []domain.Event) grantdeck.GrantDeckState {
	t.Helper()
	state, err := grantdeck.EvolveGrantDeck(grantdeck.GrantDeckSpecInitialState(grantDeckID), recordedEvents(domain.Versions{}, 1, registered...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、ライフサイクルの状態の境界で読む
func lifecycleOf(t *testing.T, grantDeckID grantdeck.ID, registered []domain.Event) grantdeck.GrantDeckState {
	t.Helper()
	state, err := grantdeck.EvolveGrantDeckLifecycle(grantdeck.GrantDeckLifecycleInitialState(grantDeckID), recordedEvents(domain.Versions{}, 1, registered...))
	require.NoError(t, err)
	return state
}

// ストアの Save と同じく、タグごとに読んだ最後の版（無ければ 0）から 1 つずつ版を振って記録する。位置は firstPosition から 1 つずつ振る
func recordedEvents(versions domain.Versions, firstPosition int64, events ...domain.Event) []domain.RecordedEvent {
	last := domain.NewVersions()
	for tag, version := range versions {
		last[tag] = version
	}
	recorded := make([]domain.RecordedEvent, len(events))
	for i, event := range events {
		var tags []domain.RecordedTag
		for _, tag := range event.Tags() {
			last[tag]++
			tags = append(tags, domain.RecordedTag{Tag: tag, Version: last[tag]})
		}
		recorded[i] = domain.RecordedEvent{Position: firstPosition + int64(i), Event: event, Tags: tags}
	}
	return recorded
}

// 登録して、性能の境界で読んだ状態と登録のイベントを返す
func (f fixture) register(t *testing.T) (grantdeck.GrantDeckState, domain.Event) {
	t.Helper()
	events := f.registerEvents(t)
	return specOf(t, f.id, events), events[0]
}

func (f fixture) registerEvents(t *testing.T) []domain.Event {
	t.Helper()
	events, err := grantdeck.DecideGrantDeckRegister(grantdeck.GrantDeckInitialState(f.id), grantdeck.GrantDeckRegisterCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events
}

// 登録した配布デッキを、ライフサイクルの状態の境界で読む（準備中）
func (f fixture) draftLifecycle(t *testing.T) grantdeck.GrantDeckState {
	t.Helper()
	return lifecycleOf(t, f.id, f.registerEvents(t))
}

// 枚数をそろえる（cards はカードの ID → 枚数）
func (f fixture) setCounts(t *testing.T, state grantdeck.GrantDeckState, cards map[int64]int) grantdeck.GrantDeckState {
	t.Helper()
	set := map[card.ID]card.DeckQuantity{}
	for cardID, value := range cards {
		set[cardtest.ID(t, cardID)] = f.quantity(t, value)
	}
	next, events := apply(t, state, grantdeck.DecideGrantDeckSetCardCounts, grantdeck.GrantDeckSetCardCountsCommand{Set: set, MatchSpec: f.matchSpec, ChangedByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

// 公開した配布デッキを、ライフサイクルの状態の境界で読む
func (f fixture) publishedLifecycle(t *testing.T) grantdeck.GrantDeckState {
	t.Helper()
	next, events := apply(t, f.draftLifecycle(t), grantdeck.DecideGrantDeckPublish, grantdeck.GrantDeckPublishCommand{PublishedByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func deckOf(t *testing.T, state grantdeck.GrantDeckState) grantdeck.GrantDeck {
	t.Helper()
	deck, ok := state.(grantdeck.GrantDeck)
	require.True(t, ok)
	return deck
}

func lifecycleStatusOf(t *testing.T, state grantdeck.GrantDeckState) grantdeck.Status {
	t.Helper()
	deck, ok := state.(grantdeck.GrantDeckLifecycle)
	require.True(t, ok)
	return deck.Status
}

func registerName(t *testing.T, grantDeckID grantdeck.ID, name string) []domain.Event {
	t.Helper()
	events, err := grantdeck.DecideGrantDeckNameRegister(grantdeck.GrantDeckNameState{}, grantdeck.GrantDeckNameRegisterCommand{GrantDeckID: grantDeckID, Name: grantdecktest.Name(t, name)}, registeredAt)
	require.NoError(t, err)
	return events
}

// history の後に、grantDeckID の名前を name に変える
func renameName(t *testing.T, grantDeckID grantdeck.ID, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := grantdeck.DecideGrantDeckNameChange(nameState(t, grantDeckID, name, history...), grantdeck.GrantDeckNameChangeCommand{GrantDeckID: grantDeckID, Name: grantdecktest.Name(t, name)}, changedAt)
	require.NoError(t, err)
	return events
}

// history を位置 1 から 1 回ずつ保存したものとして、Load と同じく読んだタグを持つイベントだけを返す
func loaded(history []domain.Event, read ...domain.Tag) []domain.RecordedEvent {
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(domain.Versions{}, 1, history...) {
		if slices.ContainsFunc(recorded.Event.Tags(), func(tag domain.Tag) bool { return slices.Contains(read, tag) }) {
			events = append(events, recorded)
		}
	}
	return events
}

// grantDeckID の配布デッキと name の名前のタグで読んだ名簿
func nameState(t *testing.T, grantDeckID grantdeck.ID, name string, history ...domain.Event) grantdeck.GrantDeckNameState {
	t.Helper()
	read := []domain.Tag{grantdeck.GrantDeckNameOwnerTag(grantDeckID), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, name))}
	state, err := grantdeck.EvolveGrantDeckName(grantDeckID, grantdecktest.Name(t, name), loaded(history, read...))
	require.NoError(t, err)
	return state
}

// grantDeckID の配布デッキの持ち主のタグだけで読んだ名簿（削除のとき）
func ownerState(t *testing.T, grantDeckID grantdeck.ID, history ...domain.Event) grantdeck.GrantDeckNameState {
	t.Helper()
	state, err := grantdeck.EvolveGrantDeckNameOwner(grantDeckID, loaded(history, grantdeck.GrantDeckNameOwnerTag(grantDeckID)))
	require.NoError(t, err)
	return state
}
