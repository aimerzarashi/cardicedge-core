package starterset_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

func (f fixture) snapshot(
	t *testing.T, availability master.Availability, presetDeckValues, boardValues, npcAvatarValues []int64,
) *starterset.PublishedEvent {
	t.Helper()
	return &starterset.PublishedEvent{
		EventMeta:             domain.NewEventMeta(changedAt),
		StarterSetID:          f.id,
		Name:                  startersettest.Name(t, "スターターセット"),
		Availability:          availability,
		PresetDeckIDs:         presetDeckIDs(t, presetDeckValues...),
		BoardIDs:              boardIDs(t, boardValues...),
		NPCAvatarIDs:          npcAvatarIDs(t, npcAvatarValues...),
		PublishedByOperatorID: f.operatorID,
	}
}

// 公開した時点の姿をまるごと持ち、公開のタグだけを書く。中身が同じでも、公開するたびに出す
func TestDecidePublish_EmitsTheSnapshotEveryTime(t *testing.T) {
	f := newFixture(t)
	history := f.publishable(t)

	first := f.publish(t, history...)
	second := f.publish(t, then(history, first)...)

	want := []domain.Event{f.snapshot(t, master.AvailabilityAvailable, []int64{1, 2}, []int64{1}, []int64{1})}
	require.Equal(t, want, first)
	require.Equal(t, want, second)
	require.Equal(t, []domain.Tag{starterset.PublicationTag(f.id)}, first[0].WriteTags())
}

// 公開の枠はセットごと。ほかのセットが公開済みでも公開できる
func TestDecidePublish_PublishesWhileAnotherSetIsPublished(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := then(other.published(t), f.publishable(t))

	events := f.publish(t, history...)

	require.Equal(t, []domain.Event{f.snapshot(t, master.AvailabilityAvailable, []int64{1, 2}, []int64{1}, []int64{1})}, events)
}

// 使用不可なら、割り当てが空でも公開できる（使用不可になったことを game に伝えるため）
func TestDecidePublish_PublishesUnavailableWithoutCheckingTheAssignments(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))

	events := decide(t, f.publishCommand(t, nil, nil, nil), history...)

	require.Equal(t, []domain.Event{f.snapshot(t, master.AvailabilityUnavailable, nil, nil, nil)}, events)
}

// 使用可でプリセットデッキの割り当てが空なら断る。ボード・NPC のアバターは空でもよい
func TestDecidePublish_RejectsEmptyPresetDecksWhenAvailable(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.publishCommand(t, nil, nil, nil), f.draft(t)...)

	notPublishable, ok := errors.AsType[*starterset.NotPublishableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrNotPublishable)
	require.Equal(t, []starterset.PublishProblem{starterset.PresetDeckMissing{}}, notPublishable.Problems)
}

// 理由は 1 つ目で止めずにすべて返す。使用可でないものと公開したことが無いものは、どちらにも当たれば両方に入れる
func TestDecidePublish_RejectsWithEveryProblem(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, registeredPresetDecks(t, 1))
	history = then(history, publishedPresetDecks(t, 2))
	history = then(history, registeredPresetDecks(t, 3))
	history = then(history, registeredBoards(t, 1))
	history = then(history, publishedBoards(t, 2))
	history = then(history, registeredNPCAvatars(t, 1))
	history = then(history, publishedNPCAvatars(t, 2))
	history = then(history, f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1, 2, 3), history...))
	history = then(history, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1, 2), history...))
	history = then(history, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1, 2), history...))
	history = then(history, unavailablePresetDecks(t, 2, 3))
	history = then(history, unavailableBoards(t, 2))
	history = then(history, unavailableNPCAvatars(t, 2))

	err := decideError(t, f.publishCommand(t, []int64{1, 2, 3}, []int64{1, 2}, []int64{1, 2}), history...)

	notPublishable, ok := errors.AsType[*starterset.NotPublishableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrNotPublishable)
	require.Equal(t, []starterset.PublishProblem{
		starterset.PresetDecksUnavailable{PresetDeckIDs: presetDeckIDs(t, 2, 3)},
		starterset.PresetDecksUnpublished{PresetDeckIDs: presetDeckIDs(t, 1, 3)},
		starterset.BoardsUnavailable{BoardIDs: boardIDs(t, 2)},
		starterset.BoardsUnpublished{BoardIDs: boardIDs(t, 1)},
		starterset.NPCAvatarsUnavailable{NPCAvatarIDs: npcAvatarIDs(t, 2)},
		starterset.NPCAvatarsUnpublished{NPCAvatarIDs: npcAvatarIDs(t, 1)},
	}, notPublishable.Problems)
}

// 呼ぶ側が読んだ後に割り当てが変わっていれば、読んでいない参照先を確かめずに通さないよう、先に変えられたとして断る
func TestDecidePublish_RejectsWhenTheAssignmentsChangedAfterTheCallerReadThem(t *testing.T) {
	tests := map[string]struct {
		presetDecks []int64
		boards      []int64
		npcAvatars  []int64
	}{
		"preset_decks": {presetDecks: []int64{1}, boards: []int64{1}, npcAvatars: []int64{1}},
		"boards":       {presetDecks: []int64{1, 2}, boards: nil, npcAvatars: []int64{1}},
		"npc_avatars":  {presetDecks: []int64{1, 2}, boards: []int64{1}, npcAvatars: []int64{1, 2}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(t, tt.presetDecks, tt.boards, tt.npcAvatars), f.publishable(t)...)

			require.ErrorIs(t, err, domain.ErrRevisionConflict)
		})
	}
}

// 参照先のタグは読むだけで、画面の revision と比べない。公開のタグは書くが、比べない（公開で画面を古くしないため）
func TestPublishCommand_ReadsReferencesWithoutComparingThem(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	command := f.publishCommand(t, []int64{1, 2}, []int64{1}, []int64{1})
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(1), condition.Write[starterset.PublicationTag(f.id)])
	require.NotContains(t, condition.Read, starterset.PublicationTag(f.id))
	require.Equal(t, int64(1), condition.Read[presetdeck.AvailabilityTag(presetdecktest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[presetdeck.PublicationTag(presetdecktest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[board.AvailabilityTag(boardtest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[board.PublicationTag(boardtest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[npcavatar.AvailabilityTag(npcavatartest.ID(t, 1))])
	require.Equal(t, int64(1), condition.Read[npcavatar.PublicationTag(npcavatartest.ID(t, 1))])
	// 最後に中身を変えた（NPC のアバターを割り当てた）イベントの位置。その後の公開は数えない
	require.Equal(t, int64(len(history)-1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: noHistory, want: starterset.ErrStarterSetNotFound},
		"deleted":      {history: fixture.deleted, want: starterset.ErrStarterSetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(t, nil, nil, nil), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
