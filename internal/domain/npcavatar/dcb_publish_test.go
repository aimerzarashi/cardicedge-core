package npcavatar_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

func (f fixture) snapshot(
	t *testing.T, availability master.Availability, deckValues, mindsetValues []int64,
) *npcavatar.PublishedEvent {
	t.Helper()
	return &npcavatar.PublishedEvent{
		EventMeta:             domain.NewEventMeta(changedAt),
		NPCAvatarID:           f.id,
		Name:                  npcavatartest.Name(t, "ゴリガン"),
		Availability:          availability,
		NPCDeckIDs:            deckIDs(t, deckValues...),
		NPCMindsetIDs:         mindsetIDs(t, mindsetValues...),
		PublishedByOperatorID: f.operatorID,
	}
}

// 公開した時点の姿をまるごと持ち、公開のタグだけを書く。中身が同じでも、公開するたびに出す
func TestDecidePublish_EmitsTheSnapshotEveryTime(t *testing.T) {
	f := newFixture(t)
	history := f.publishable(t)

	first := f.publish(t, history...)
	second := f.publish(t, then(history, first)...)

	want := []domain.Event{f.snapshot(t, master.AvailabilityAvailable, []int64{1, 2}, []int64{1})}
	require.Equal(t, want, first)
	require.Equal(t, want, second)
	require.Equal(t, []domain.Tag{npcavatar.PublicationTag(f.id)}, first[0].WriteTags())
}

// 使用不可なら、割り当てが空でも公開できる（使用不可になったことを game に伝えるため）
func TestDecidePublish_PublishesUnavailableWithoutCheckingTheAssignments(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))

	events := decide(t, f.publishCommand(t, nil, nil), history...)

	require.Equal(t, []domain.Event{f.snapshot(t, master.AvailabilityUnavailable, nil, nil)}, events)
}

// 使用可で割り当てが空なら、デッキと思考パターンの両方の理由を返す
func TestDecidePublish_RejectsEmptyAssignmentsWhenAvailable(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.publishCommand(t, nil, nil), f.draft(t)...)

	notPublishable, ok := errors.AsType[*npcavatar.NotPublishableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, npcavatar.ErrNotPublishable)
	require.Equal(t, []npcavatar.PublishProblem{
		npcavatar.NPCDeckMissing{}, npcavatar.NPCMindsetMissing{},
	}, notPublishable.Problems)
}

// 理由は 1 つ目で止めずにすべて返す。使用可でないものと公開したことが無いものは、どちらにも当たれば両方に入れる
func TestDecidePublish_RejectsWithEveryProblem(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, registeredDecks(t, 1))
	history = then(history, publishedDecks(t, 2))
	history = then(history, registeredDecks(t, 3))
	history = then(history, registeredMindsets(t, 1))
	history = then(history, publishedMindsets(t, 2))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1, 2, 3), history...))
	history = then(history, f.setMindsets(t, f.setMindsetsCommand(t, 1, 2), history...))
	history = then(history, unavailableDecks(t, 2, 3))
	history = then(history, unavailableMindsets(t, 2))

	err := decideError(t, f.publishCommand(t, []int64{1, 2, 3}, []int64{1, 2}), history...)

	notPublishable, ok := errors.AsType[*npcavatar.NotPublishableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, npcavatar.ErrNotPublishable)
	require.Equal(t, []npcavatar.PublishProblem{
		npcavatar.NPCDecksUnavailable{NPCDeckIDs: deckIDs(t, 2, 3)},
		npcavatar.NPCDecksUnpublished{NPCDeckIDs: deckIDs(t, 1, 3)},
		npcavatar.NPCMindsetsUnavailable{NPCMindsetIDs: mindsetIDs(t, 2)},
		npcavatar.NPCMindsetsUnpublished{NPCMindsetIDs: mindsetIDs(t, 1)},
	}, notPublishable.Problems)
}

// 呼ぶ側が読んだ後に割り当てが変わっていれば、読んでいない参照先を確かめずに通さないよう、先に変えられたとして断る
func TestDecidePublish_RejectsWhenTheAssignmentsChangedAfterTheCallerReadThem(t *testing.T) {
	f := newFixture(t)
	tests := map[string]struct {
		decks    []int64
		mindsets []int64
	}{
		"decks":    {decks: []int64{1}, mindsets: []int64{1}},
		"mindsets": {decks: []int64{1, 2}, mindsets: []int64{1, 2}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := decideError(t, f.publishCommand(t, tt.decks, tt.mindsets), f.publishable(t)...)

			require.ErrorIs(t, err, domain.ErrRevisionConflict)
		})
	}
}

// 参照先のタグは読むだけで、画面の revision と比べない。公開のタグは書くが、比べない（公開で画面を古くしないため）
func TestPublishCommand_ReadsReferencesWithoutComparingThem(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	command := f.publishCommand(t, []int64{1, 2}, []int64{1})
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(1), condition.Write[npcavatar.PublicationTag(f.id)])
	require.NotContains(t, condition.Read, npcavatar.PublicationTag(f.id))
	require.Equal(t, int64(1), condition.Read[npcdeck.AvailabilityTag(npcdecktest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[npcdeck.PublicationTag(npcdecktest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[npcmindset.AvailabilityTag(npcmindsettest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[npcmindset.PublicationTag(npcmindsettest.ID(t, 1))])
	// 最後に中身を変えた（思考パターンを割り当てた）イベントの位置。その後の公開は数えない
	require.Equal(t, int64(len(history)-1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcavatar.ErrNPCAvatarNotFound},
		"deleted":      {history: fixture.deleted, want: npcavatar.ErrNPCAvatarDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(t, nil, nil), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
