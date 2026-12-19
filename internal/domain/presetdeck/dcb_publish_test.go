package presetdeck_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
)

func (f fixture) snapshot(t *testing.T, availability master.Availability, cards ...presetdeck.DeckCard) *presetdeck.PublishedEvent {
	t.Helper()
	return &presetdeck.PublishedEvent{
		EventMeta:             domain.NewEventMeta(changedAt),
		PresetDeckID:          f.id,
		Name:                  presetdecktest.Name(t, "火のデッキ"),
		Availability:          availability,
		Cards:                 append([]presetdeck.DeckCard{}, cards...),
		PublishedByOperatorID: f.operatorID,
	}
}

// 公開した時点の姿をまるごと持ち、公開のタグだけを書く。中身が同じでも、公開するたびに出す
func TestDecidePublish_EmitsTheSnapshotEveryTime(t *testing.T) {
	f := newFixture(t)
	history := f.publishable(t)
	command := f.publishCommand(t, 1, 2)

	first := decide(t, command, history...)
	second := decide(t, command, then(history, first)...)

	want := []domain.Event{f.snapshot(t, master.AvailabilityAvailable,
		presetdeck.DeckCard{CardID: cardtest.ID(t, 1), Quantity: f.quantity(t, 3)},
		presetdeck.DeckCard{CardID: cardtest.ID(t, 2), Quantity: f.quantity(t, 2)},
	)}
	require.Equal(t, want, first)
	require.Equal(t, want, second)
	require.Equal(t, []domain.Tag{presetdeck.PublicationTag(f.id)}, first[0].WriteTags())
}

// 使用不可なら、空のデッキでも公開できる（使用不可になったことを game に伝えるため）
func TestDecidePublish_PublishesUnavailableWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), f.gameRule())
	history = then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))

	events := decide(t, f.publishCommand(t), history...)

	require.Equal(t, []domain.Event{f.snapshot(t, master.AvailabilityUnavailable)}, events)
}

// 理由は 1 つ目で止めずにすべて返す
func TestDecidePublish_RejectsWithEveryProblem(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), f.gameRule())
	history = then(history, registeredCards(t, 1))
	history = then(history, publishedCards(t, 2))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 3, 2: 1}), history...))
	history = then(history, unavailableCards(t, 2))
	narrowed := f.matchSpec
	duplicates, err := card.NewMaxDeckQuantity(2)
	require.NoError(t, err)
	narrowed.MaxCardDuplicates = duplicates
	f.matchSpec = narrowed
	history = then(history, f.gameRule())

	decideErr := decideError(t, f.publishCommand(t, 1, 2), history...)

	notPublishable, ok := errors.AsType[*presetdeck.NotPublishableError](decideErr)
	require.True(t, ok)
	require.ErrorIs(t, decideErr, presetdeck.ErrNotPublishable)
	require.Equal(t, []presetdeck.PublishProblem{
		presetdeck.TotalCardCountMismatched{TotalCount: 4, RequiredCount: 5},
		presetdeck.CardDuplicatesExceeded{CardIDs: []card.ID{cardtest.ID(t, 1)}, MaxCount: 2},
		presetdeck.CardsUnavailable{CardIDs: []card.ID{cardtest.ID(t, 2)}},
		presetdeck.CardsUnpublished{CardIDs: []card.ID{cardtest.ID(t, 1)}},
	}, notPublishable.Problems)
}

// 呼ぶ側が読んだ後にカードが変わっていれば、読んでいないカードを確かめずに通さないよう、先に変えられたとして断る
func TestDecidePublish_RejectsWhenTheCardsChangedAfterTheCallerReadThem(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.publishCommand(t, 1), f.publishable(t)...)

	require.ErrorIs(t, err, domain.ErrRevisionConflict)
}

// ルールとカードのタグは読むだけで、画面の revision と比べない。公開のタグは書くが、比べない（公開で画面を古くしないため）
func TestPublishCommand_ReadsReferencesWithoutComparingThem(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	command := f.publishCommand(t, 1, 2)
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(1), condition.Write[presetdeck.PublicationTag(f.id)])
	require.NotContains(t, condition.Read, presetdeck.PublicationTag(f.id))
	require.Equal(t, int64(1), condition.Read[card.AvailabilityTag(cardtest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[card.PublicationTag(cardtest.ID(t, 1))])
	// 最後に中身を変えた（枚数を決めた）イベントの位置。その後の公開は数えない
	require.Equal(t, int64(len(history)-1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: presetdeck.ErrPresetDeckNotFound},
		"deleted":      {history: fixture.deleted, want: presetdeck.ErrPresetDeckDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(t), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
