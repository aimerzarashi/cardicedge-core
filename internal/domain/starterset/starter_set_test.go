package starterset_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := starterset.NewName("  スターターセット  ")
	require.NoError(t, err)
	require.Equal(t, "スターターセット", name.String())

	_, err = starterset.NewName(strings.Repeat("あ", starterset.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: starterset.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", starterset.MaxNameLength+1), want: starterset.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := starterset.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        starterset.Status
		retire      bool
		want        starterset.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: starterset.StatusDraft, want: starterset.StatusPublished, wantChanged: true},
		"publish_retired":   {from: starterset.StatusRetired, want: starterset.StatusPublished, wantChanged: true},
		"publish_published": {from: starterset.StatusPublished, want: starterset.StatusPublished},
		"retire_published":  {from: starterset.StatusPublished, retire: true, want: starterset.StatusRetired, wantChanged: true},
		"retire_retired":    {from: starterset.StatusRetired, retire: true, want: starterset.StatusRetired},
		"retire_draft":      {from: starterset.StatusDraft, retire: true, want: starterset.StatusDraft, wantErr: starterset.ErrInvalidStatusTransition},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			move := tt.from.Publish
			if tt.retire {
				move = tt.from.Retire
			}

			status, changed, err := move()

			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.want, status)
			require.Equal(t, tt.wantChanged, changed)
		})
	}
}

func TestNewStatus_RejectsAnUnknownValue(t *testing.T) {
	_, err := starterset.NewStatus("archived")

	require.ErrorIs(t, err, starterset.ErrStatusUnknown)
}

// 登録は空の割り当ての準備中で、名前を一緒に名簿へ載せる
func TestDecideStarterSetRegister_MakesADraftWithoutAssignmentsUnderTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "スターターセット")

	require.Equal(t, []domain.Event{
		&starterset.StarterSetRegisteredEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID,
		},
		&starterset.StarterSetNameRegisteredEvent{
			EventMeta: domain.NewEventMeta(changedAt), Name: startersettest.Name(t, "スターターセット"), StarterSetID: f.id,
		},
	}, events)
	require.Equal(t, []domain.Tag{
		starterset.StarterSetGrantDecksSpecTag(f.id), starterset.StarterSetUnlockBoardsSpecTag(f.id),
		starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id), starterset.StarterSetLifecycleTag(f.id),
	}, events[0].WriteTags())
	require.Equal(t, starterset.StatusDraft, f.status(t, events...))
	require.Empty(t, f.grantDecks(t, events...))
	require.Empty(t, f.unlockBoards(t, events...))
	require.Empty(t, f.unlockNPCAvatars(t, events...))
}

// 発行した ID のスターターセットがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideStarterSetRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	name := startersettest.Name(t, "別のセット")

	_, err := starterset.DecideStarterSetRegister(
		evolve(t, starterset.StarterSetRegisterBoundary(f.id, name), f.draft(t)...),
		starterset.StarterSetRegisterCommand{StarterSetID: f.id, Name: name}, changedAt,
	)

	require.ErrorIs(t, err, starterset.ErrInvalidStarterSetState)
}

// 名前は状態によらずすべてのスターターセットの中で一意で、正規化した名前で比べる
func TestDecideStarterSetRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	name := startersettest.Name(t, "ＡＢＣ")

	_, err := starterset.DecideStarterSetRegister(
		evolve(t, starterset.StarterSetRegisterBoundary(other.id, name), f.register(t, "abc")...),
		starterset.StarterSetRegisterCommand{StarterSetID: other.id, Name: name}, changedAt,
	)

	require.ErrorIs(t, err, starterset.ErrNameAlreadyRegistered)
}

// 外したものと割り当てたものを、外す → 割り当てるの順に 1 回の保存で出す。一覧の順は割り当てた順（残ったもの → 新しいもの）
func TestDecideStarterSetSetGrantDecks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2, 3))
	history = then(history, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1, 2), history...))

	events := f.setGrantDecks(t, f.setGrantDecksCommand(t, 3, 2), history...)

	require.Equal(t, []domain.Event{
		&starterset.StarterSetGrantDecksUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 1), UnassignedByOperatorID: f.operatorID,
		},
		&starterset.StarterSetGrantDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 3), AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{starterset.StarterSetGrantDecksSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, grantDeckIDs(t, 2, 3), f.grantDecks(t, then(history, events)...))
}

// 持ち方は配るデッキと同じで、それぞれ自分の境界のタグだけを書く
func TestDecideStarterSetSetUnlocks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedBoards(t, 1, 2, 3))
	history = then(history, publishedNPCAvatars(t, 1, 4))
	history = then(history, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1, 2), history...))
	history = then(history, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), history...))

	boardEvents := f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 2, 3), history...)
	npcAvatarEvents := f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 4), history...)

	require.Equal(t, []domain.Event{
		&starterset.StarterSetUnlockBoardsUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 1), UnassignedByOperatorID: f.operatorID,
		},
		&starterset.StarterSetUnlockBoardsAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 3), AssignedByOperatorID: f.operatorID,
		},
	}, boardEvents)
	require.Equal(t, []domain.Event{
		&starterset.StarterSetUnlockNPCAvatarsUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 1), UnassignedByOperatorID: f.operatorID,
		},
		&starterset.StarterSetUnlockNPCAvatarsAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 4), AssignedByOperatorID: f.operatorID,
		},
	}, npcAvatarEvents)
	for _, event := range boardEvents {
		require.Equal(t, []domain.Tag{starterset.StarterSetUnlockBoardsSpecTag(f.id)}, event.WriteTags())
	}
	for _, event := range npcAvatarEvents {
		require.Equal(t, []domain.Tag{starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, boardIDs(t, 2, 3), f.unlockBoards(t, then(history, boardEvents)...))
	require.Equal(t, npcAvatarIDs(t, 4), f.unlockNPCAvatars(t, then(history, npcAvatarEvents)...))
}

func TestDecideStarterSetSetAssignments_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)
	grantDecksCmd, boardsCmd, npcAvatarsCmd := f.setGrantDecksCommand(t, 1, 1), f.setUnlockBoardsCommand(t, 2, 2), f.setUnlockNPCAvatarsCommand(t, 3, 3)
	draft := f.draft(t)

	_, grantDecksErr := starterset.DecideStarterSetSetGrantDecks(evolve(t, f.setGrantDecksBoundary(grantDecksCmd), draft...), grantDecksCmd, changedAt)
	_, boardsErr := starterset.DecideStarterSetSetUnlockBoards(evolve(t, f.setUnlockBoardsBoundary(boardsCmd), draft...), boardsCmd, changedAt)
	_, npcAvatarsErr := starterset.DecideStarterSetSetUnlockNPCAvatars(
		evolve(t, f.setUnlockNPCAvatarsBoundary(npcAvatarsCmd), draft...), npcAvatarsCmd, changedAt,
	)

	require.ErrorIs(t, grantDecksErr, starterset.ErrAssignmentDuplicated)
	require.ErrorIs(t, boardsErr, starterset.ErrAssignmentDuplicated)
	require.ErrorIs(t, npcAvatarsErr, starterset.ErrAssignmentDuplicated)
}

// 画面で見た revision を古くしないため
func TestDecideStarterSet_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2))
	history = then(history, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1, 2), history...))
	published := f.published(t)
	tests := map[string]func() []domain.Event{
		"same_empty_grant_decks":        func() []domain.Event { return f.setGrantDecks(t, f.setGrantDecksCommand(t), f.draft(t)...) },
		"reordered_grant_decks":         func() []domain.Event { return f.setGrantDecks(t, f.setGrantDecksCommand(t, 2, 1), history...) },
		"same_empty_unlock_boards":      func() []domain.Event { return f.setUnlockBoards(t, f.setUnlockBoardsCommand(t), f.draft(t)...) },
		"same_empty_unlock_npc_avatars": func() []domain.Event { return f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t), f.draft(t)...) },
		"publish_published":             func() []domain.Event { return f.publish(t, published...) },
		"retire_retired":                func() []domain.Event { return f.retire(t, then(published, f.retire(t, published...))...) },
	}
	for name, run := range tests {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, run())
		})
	}
}

// 新しく割り当てるものは公開中だけ。無いものと、準備中・使用不可のものを分けて、割り当てる一覧の順にまとめて返す（2026-12-14 オーナー）
func TestDecideStarterSetSetGrantDecks_RejectsNewGrantDecksNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredGrantDecks(t, 1))
	history = then(history, publishedGrantDecks(t, 2, 4))
	history = then(history, retiredGrantDecks(t, 2))
	cmd := f.setGrantDecksCommand(t, 4, 3, 2, 1)

	_, err := starterset.DecideStarterSetSetGrantDecks(evolve(t, f.setGrantDecksBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[grantdeck.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrAssignmentUnavailable)
	require.Equal(t, grantDeckIDs(t, 3), unavailable.NotFoundIDs)
	require.Equal(t, grantDeckIDs(t, 2, 1), unavailable.UnavailableIDs)
}

func TestDecideStarterSetSetUnlockBoards_RejectsNewBoardsNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredBoards(t, 1))
	history = then(history, publishedBoards(t, 2, 4))
	history = then(history, retiredBoards(t, 2))
	cmd := f.setUnlockBoardsCommand(t, 4, 3, 2, 1)

	_, err := starterset.DecideStarterSetSetUnlockBoards(evolve(t, f.setUnlockBoardsBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[board.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrAssignmentUnavailable)
	require.Equal(t, boardIDs(t, 3), unavailable.NotFoundIDs)
	require.Equal(t, boardIDs(t, 2, 1), unavailable.UnavailableIDs)
}

func TestDecideStarterSetSetUnlockNPCAvatars_RejectsNewNPCAvatarsNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredNPCAvatars(t, 1))
	history = then(history, publishedNPCAvatars(t, 2, 4))
	history = then(history, retiredNPCAvatars(t, 2))
	cmd := f.setUnlockNPCAvatarsCommand(t, 4, 3, 2, 1)

	_, err := starterset.DecideStarterSetSetUnlockNPCAvatars(evolve(t, f.setUnlockNPCAvatarsBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[npcavatar.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrAssignmentUnavailable)
	require.Equal(t, npcAvatarIDs(t, 3), unavailable.NotFoundIDs)
	require.Equal(t, npcAvatarIDs(t, 2, 1), unavailable.UnavailableIDs)
}

// 今の一覧のものは、使用不可になっていても残せる（外さずに、ほかのものだけを変えられるように）
func TestDecideStarterSetSetGrantDecks_KeepsGrantDecksAlreadyAssignedAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2))
	history = then(history, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1), history...))
	history = then(history, retiredGrantDecks(t, 1))

	events := f.setGrantDecks(t, f.setGrantDecksCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&starterset.StarterSetGrantDecksAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 2), AssignedByOperatorID: f.operatorID,
	}}, events)
}

// 割り当てるものの Lifecycle のタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書く版には入れない。
// 画面の revision と比べる位置も、このスターターセットの割り当てのイベントだけ（相手の公開・使用不可で、画面が見たセットを古くしない）
func TestStarterSetSetAssignmentsBoundaries_ReadTheCounterpartLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1))
	history = then(history, publishedBoards(t, 1))
	history = then(history, publishedNPCAvatars(t, 1))
	grantDecks := f.setGrantDecksBoundary(f.setGrantDecksCommand(t, 1))
	unlockBoards := f.setUnlockBoardsBoundary(f.setUnlockBoardsCommand(t, 1))
	unlockNPCAvatars := f.setUnlockNPCAvatarsBoundary(f.setUnlockNPCAvatarsCommand(t, 1))

	grantDecksLoaded := load(grantDecks, history...)
	unlockBoardsLoaded := load(unlockBoards, history...)
	unlockNPCAvatarsLoaded := load(unlockNPCAvatars, history...)

	grantDeckTag, boardTag, npcAvatarTag := grantdeck.LifecycleTag(grantdecktest.ID(t, 1)), board.BoardLifecycleTag(boardtest.ID(t, 1)),
		npcavatar.NPCAvatarLifecycleTag(npcavatartest.ID(t, 1))
	require.Equal(t, domain.Versions{grantDeckTag: 2}, grantDecks.Condition(grantDecksLoaded).Read)
	require.Equal(t, domain.Versions{boardTag: 2}, unlockBoards.Condition(unlockBoardsLoaded).Read)
	require.Equal(t, domain.Versions{npcAvatarTag: 2}, unlockNPCAvatars.Condition(unlockNPCAvatarsLoaded).Read)
	require.NotContains(t, grantDecks.Condition(grantDecksLoaded).Write, grantDeckTag)
	require.NotContains(t, unlockBoards.Condition(unlockBoardsLoaded).Write, boardTag)
	require.NotContains(t, unlockNPCAvatars.Condition(unlockNPCAvatarsLoaded).Write, npcAvatarTag)
	require.Equal(t, int64(1), grantDecks.Position(grantDecksLoaded))
	require.Equal(t, int64(1), unlockBoards.Position(unlockBoardsLoaded))
	require.Equal(t, int64(1), unlockNPCAvatars.Position(unlockNPCAvatarsLoaded))
}

// 状態を書き換えないよう、イベント・コマンドが持つ一覧と状態の一覧は別にする
func TestEvolveStarterSetSetGrantDecks_DoesNotShareTheListWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2))
	cmd := f.setGrantDecksCommand(t, 1, 2)
	events := f.setGrantDecks(t, cmd, history...)
	grantDecks := f.grantDecks(t, then(history, events)...)

	cmd.GrantDeckIDs[0] = grantdecktest.ID(t, 9)
	assigned, ok := events[0].(*starterset.StarterSetGrantDecksAssignedEvent)
	require.True(t, ok)
	assigned.GrantDeckIDs[1] = grantdecktest.ID(t, 8)

	require.Equal(t, grantDeckIDs(t, 1, 2), grantDecks)
}

// 公開に満たす中身の条件は持たない（配るデッキが無くても公開できる。core#227 の決定 H）。公開は公開の枠のタグも書く
func TestDecideStarterSetPublish_PublishesTheDraftWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{
		&starterset.StarterSetPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PublishedByOperatorID: f.operatorID},
	}, events)
	require.Equal(t, []domain.Tag{starterset.StarterSetLifecycleTag(f.id), starterset.StarterSetPublicationTag()}, events[0].WriteTags())
}

// 公開中は同時に MaxPublished まで（決定 J）。ほかのセットを使用不可にすれば枠が空く
func TestDecideStarterSetPublish_RejectsWhileAnotherIsPublished(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	otherPublished := other.published(t)
	history := then(otherPublished, f.draft(t))
	otherRetired := then(history, other.retire(t, history...))
	publishBoundary := starterset.StarterSetPublishBoundary(f.id)

	_, limitErr := starterset.DecideStarterSetPublish(
		evolve(t, publishBoundary, history...), starterset.StarterSetPublishCommand{StarterSetID: f.id}, changedAt,
	)
	events := f.publish(t, otherRetired...)

	require.ErrorIs(t, limitErr, starterset.ErrLimitReached)
	require.Len(t, events, 1)
}

// 使用不可は公開の枠を空けるので、公開の枠のタグも書く。使用不可から公開し直せる
func TestDecideStarterSetStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	republished := then(retired, f.publish(t, retired...))

	require.Equal(t, starterset.StatusPublished, f.status(t, published...))
	require.Equal(t, []domain.Event{
		&starterset.StarterSetRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, RetiredByOperatorID: f.operatorID},
	}, retiredEvents)
	require.Equal(t, []domain.Tag{starterset.StarterSetLifecycleTag(f.id), starterset.StarterSetPublicationTag()}, retiredEvents[0].WriteTags())
	require.Equal(t, starterset.StatusRetired, f.status(t, retired...))
	require.Equal(t, starterset.StatusPublished, f.status(t, republished...))
}

func TestDecideStarterSetRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := starterset.DecideStarterSetRetire(
		evolve(t, starterset.StarterSetRetireBoundary(f.id), f.draft(t)...), starterset.StarterSetRetireCommand{StarterSetID: f.id}, changedAt,
	)

	require.ErrorIs(t, err, starterset.ErrInvalidStatusTransition)
}

// 公開の枠は公開・使用不可を順に集め直す。ほかのスターターセットの記録も並ぶ
func TestEvolveStarterSetPublish_TracksThePublishedSets(t *testing.T) {
	first := newFixture(t)
	second := first.other(t, 51)
	history := first.published(t)
	history = then(history, first.retire(t, history...))
	history = then(history, second.draft(t))
	history = then(history, second.publish(t, history...))

	state := evolve(t, starterset.StarterSetPublishBoundary(second.id), history...)

	require.Equal(t, []starterset.ID{second.id}, state.PublishedStarterSetIDs)
	require.Equal(t, starterset.StatusPublished, state.Status)
}

// 公開の判定を通らずに、公開中のセットの公開・公開していないセットの使用不可が並ぶのは、壊れた記録
func TestEvolveStarterSetPublish_RejectsABrokenHistory(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	publishedTwice := then(published, published[len(published)-1:])
	retiredOnly := then(f.draft(t), []domain.Event{
		&starterset.StarterSetRetiredEvent{StarterSetID: startersettest.ID(t, 51)},
	})

	_, twiceErr := starterset.EvolveStarterSetPublish(f.id, recordedEvents(publishedTwice...))
	_, retireErr := starterset.EvolveStarterSetPublish(f.id, recordedEvents(retiredOnly...))

	require.ErrorIs(t, twiceErr, starterset.ErrInvalidStarterSetPublicationState)
	require.ErrorIs(t, retireErr, starterset.ErrInvalidStarterSetPublicationState)
}

// 公開・使用不可の境界が画面の revision と比べる位置は、このスターターセットのライフサイクルのイベントだけ。
// ほかのスターターセットの公開・使用不可（同じ公開の枠のタグを持つ）では古くならない。保存の条件には公開の枠の版が入る
func TestStarterSetPublishBoundary_ComparesOnlyItsOwnLifecycleButWritesThePublicationTag(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := then(f.draft(t), other.draft(t))
	history = then(history, other.publish(t, history...))
	history = then(history, other.retire(t, history...))
	b := starterset.StarterSetPublishBoundary(f.id)

	loaded := load(b, history...)

	require.Equal(t, int64(1), b.Position(loaded))
	require.Equal(t, int64(2), b.Condition(loaded).Write[starterset.StarterSetPublicationTag()])
	require.Equal(t, int64(1), b.Condition(loaded).Write[starterset.StarterSetLifecycleTag(f.id)])
}

// 登録していない・削除したスターターセットは、どの境界でも見つからない
func TestEvolveStarterSet_RejectsStarterSetNotRegisteredOrDeleted(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	deleted := then(draft, f.delete(t, draft...))
	name := startersettest.Name(t, "別のセット")
	setGrantDecks := starterset.StarterSetSetGrantDecksBoundary(f.id, nil)
	setUnlockBoards := starterset.StarterSetSetUnlockBoardsBoundary(f.id, nil)
	setUnlockNPCAvatars := starterset.StarterSetSetUnlockNPCAvatarsBoundary(f.id, nil)
	publish := starterset.StarterSetPublishBoundary(f.id)
	retire := starterset.StarterSetRetireBoundary(f.id)
	rename := starterset.StarterSetRenameBoundary(f.id, name)
	deleteBoundary := starterset.StarterSetDeleteBoundary(f.id)

	for _, history := range [][]domain.Event{nil, deleted} {
		_, grantDecksErr := setGrantDecks.Evolve(load(setGrantDecks, history...))
		_, unlockBoardsErr := setUnlockBoards.Evolve(load(setUnlockBoards, history...))
		_, unlockNPCAvatarsErr := setUnlockNPCAvatars.Evolve(load(setUnlockNPCAvatars, history...))
		_, publishErr := publish.Evolve(load(publish, history...))
		_, retireErr := retire.Evolve(load(retire, history...))
		_, renameErr := rename.Evolve(load(rename, history...))
		_, deleteErr := deleteBoundary.Evolve(load(deleteBoundary, history...))

		require.ErrorIs(t, grantDecksErr, starterset.ErrStarterSetNotFound)
		require.ErrorIs(t, unlockBoardsErr, starterset.ErrStarterSetNotFound)
		require.ErrorIs(t, unlockNPCAvatarsErr, starterset.ErrStarterSetNotFound)
		require.ErrorIs(t, publishErr, starterset.ErrStarterSetNotFound)
		require.ErrorIs(t, retireErr, starterset.ErrStarterSetNotFound)
		require.ErrorIs(t, renameErr, starterset.ErrStarterSetNotFound)
		require.ErrorIs(t, deleteErr, starterset.ErrStarterSetNotFound)
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolveStarterSet_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1))
	history = then(history, publishedBoards(t, 2))
	history = then(history, publishedNPCAvatars(t, 3))
	history = then(history, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1), history...))
	history = then(history, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 2), history...))
	history = then(history, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 3), history...))
	history = then(history, f.publish(t, history...))
	recorded := recordedEvents(history...)

	grantDecks, grantDecksErr := starterset.EvolveStarterSetSetGrantDecks(f.id, nil, recorded)
	unlockBoards, unlockBoardsErr := starterset.EvolveStarterSetSetUnlockBoards(f.id, nil, recorded)
	unlockNPCAvatars, unlockNPCAvatarsErr := starterset.EvolveStarterSetSetUnlockNPCAvatars(f.id, nil, recorded)
	status, statusErr := starterset.EvolveStarterSetPublish(f.id, recorded)

	require.NoError(t, errors.Join(grantDecksErr, unlockBoardsErr, unlockNPCAvatarsErr, statusErr))
	require.Equal(t, grantDeckIDs(t, 1), grantDecks.GrantDeckIDs)
	require.Equal(t, boardIDs(t, 2), unlockBoards.BoardIDs)
	require.Equal(t, npcAvatarIDs(t, 3), unlockNPCAvatars.NPCAvatarIDs)
	require.Equal(t, starterset.StatusPublished, status.Status)
}

// 削除は、3 つの割り当て・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。名前を手放し、ほかのスターターセットが使える
func TestDecideStarterSetDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&starterset.StarterSetDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, Name: startersettest.Name(t, "スターターセット"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		starterset.StarterSetGrantDecksSpecTag(f.id), starterset.StarterSetUnlockBoardsSpecTag(f.id),
		starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id), starterset.StarterSetLifecycleTag(f.id),
		starterset.StarterSetNameTag(startersettest.Name(t, "スターターセット")), starterset.StarterSetNameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "スターターセット", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかのスターターセットが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む
func TestStarterSetDeleteBoundary_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := other.register(t, "セットA")
	history = then(history, f.register(t, "セットB", history...))
	history = then(history, other.rename(t, "セットC", history...))
	history = then(history, f.rename(t, "セットA", history...))
	b := starterset.StarterSetDeleteBoundary(f.id)

	loaded := load(b, history...)

	require.Equal(t, startersettest.Name(t, "セットA"), evolve(t, b, history...).Name)
	require.Equal(t, int64(3), b.Condition(loaded).Write[starterset.StarterSetNameTag(startersettest.Name(t, "セットA"))])
	require.Equal(t, int64(6), b.Position(loaded))
}

// 公開したものは game に写して配っているため、準備中だけ消せる
func TestDecideStarterSetDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	tests := map[string][]domain.Event{
		"published": published,
		"retired":   then(published, f.retire(t, published...)),
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := starterset.DecideStarterSetDelete(
				evolve(t, starterset.StarterSetDeleteBoundary(f.id), history...), starterset.StarterSetDeleteCommand{StarterSetID: f.id}, changedAt,
			)

			require.ErrorIs(t, err, starterset.ErrNotDraft)
		})
	}
}

func TestStarterSetNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(
		t,
		starterset.StarterSetNameTag(startersettest.Name(t, " starter セット ")), starterset.StarterSetNameTag(startersettest.Name(t, "Ｓtarter セット")),
	)
}

// 名前を変えると、前の名前は手放され、ほかのスターターセットが使える
func TestDecideStarterSetRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "別のセット", history...)

	require.Equal(t, []domain.Event{&starterset.StarterSetNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: startersettest.Name(t, "スターターセット"), Name: startersettest.Name(t, "別のセット"),
		StarterSetID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		starterset.StarterSetNameTag(startersettest.Name(t, "スターターセット")), starterset.StarterSetNameTag(startersettest.Name(t, "別のセット")),
		starterset.StarterSetNameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "スターターセット", then(history, events)...)
}

func TestDecideStarterSetRename_RejectsNameUsedByAnotherStarterSet(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 51).register(t, "別のセット", history...))
	name := startersettest.Name(t, "別のセット")

	_, err := starterset.DecideStarterSetRename(
		evolve(t, starterset.StarterSetRenameBoundary(f.id, name), history...),
		starterset.StarterSetRenameCommand{StarterSetID: f.id, Name: name}, changedAt,
	)

	require.ErrorIs(t, err, starterset.ErrNameAlreadyRegistered)
}

func TestDecideStarterSetRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "スターターセット", f.draft(t)...)

	require.Empty(t, events)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestStarterSetEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	published := f.published(t)
	withGrantDecks := then(draft, publishedGrantDecks(t, 1, 2))
	withBoards := then(draft, publishedBoards(t, 1, 2))
	withNPCAvatars := then(draft, publishedNPCAvatars(t, 1, 2))
	assignedGrantDecks := then(withGrantDecks, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1), withGrantDecks...))
	assignedBoards := then(withBoards, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), withBoards...))
	assignedNPCAvatars := then(withNPCAvatars, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), withNPCAvatars...))
	events := slices.Concat(
		draft,
		f.setGrantDecks(t, f.setGrantDecksCommand(t, 1), withGrantDecks...),
		f.setGrantDecks(t, f.setGrantDecksCommand(t, 2), assignedGrantDecks...),
		f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), withBoards...),
		f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 2), assignedBoards...),
		f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), withNPCAvatars...),
		f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 2), assignedNPCAvatars...),
		f.publish(t, draft...),
		f.retire(t, published...),
		f.rename(t, "別のセット", draft...),
		f.delete(t, draft...),
	)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range starterset.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}
	covered := map[domain.EventName]bool{}
	for _, event := range events {
		covered[event.EventType()] = true
	}

	require.Len(t, covered, len(decoders))
	for _, event := range events {
		t.Run(event.EventType().String(), func(t *testing.T) {
			payload, err := domain.MarshalPayload(event)
			require.NoError(t, err)

			restored, err := decoders[event.EventType()](event.GetMeta(), event.SchemaVersion(), payload)

			require.NoError(t, err)
			require.Equal(t, event, restored)
		})
	}
}
