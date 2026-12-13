package starterset_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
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

// 登録は空の割り当ての準備中で、4 つの境界のタグを書く
func TestDecideStarterSetRegister_MakesADraftWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events := f.registerEvents(t)

	require.Equal(t, []domain.Event{&starterset.StarterSetRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), StarterSetID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		starterset.StarterSetGrantDecksSpecTag(f.id), starterset.StarterSetUnlockBoardsSpecTag(f.id),
		starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id), starterset.StarterSetLifecycleTag(f.id),
	}, events[0].Tags())
	require.Equal(t, starterset.StarterSetGrantDecks{
		ID: f.id, PublicID: publicID, Versions: versionsOf(starterset.StarterSetGrantDecksSpecTag(f.id), 1), Position: 1,
	}, f.grantDecksBoundary(t))
	require.Equal(t, starterset.StarterSetUnlockBoards{
		ID: f.id, Versions: versionsOf(starterset.StarterSetUnlockBoardsSpecTag(f.id), 1), Position: 1,
	}, f.unlockBoardsBoundary(t))
	require.Equal(t, starterset.StarterSetUnlockNPCAvatars{
		ID: f.id, Versions: versionsOf(starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id), 1), Position: 1,
	}, f.unlockNPCAvatarsBoundary(t))
	require.Equal(t, starterset.StarterSetLifecycle{
		ID: f.id, Status: starterset.StatusDraft, Versions: versionsOf(starterset.StarterSetLifecycleTag(f.id), 1), Position: 1,
	}, f.draftLifecycle(t))
}

func TestDecideStarterSetRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)

	_, err := starterset.DecideStarterSetRegister(f.grantDecksBoundary(t), starterset.StarterSetRegisterCommand{PublicID: publicID}, changedAt)

	require.ErrorIs(t, err, starterset.ErrInvalidStarterSetState)
}

// 外したものと割り当てたものを、外す → 割り当てるの順に 1 回の保存で出す。一覧の順は割り当てた順（残ったもの → 新しいもの）
func TestDecideStarterSetSetGrantDecks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	first, _ := apply(t, f.grantDecksBoundary(t), starterset.DecideStarterSetSetGrantDecks, f.setGrantDecksCommand(grantDeckIDs(t, 1, 2)...))

	state, events := apply(t, first, starterset.DecideStarterSetSetGrantDecks, f.setGrantDecksCommand(grantDeckIDs(t, 3, 2)...))

	require.Equal(t, []domain.Event{
		&starterset.StarterSetGrantDecksUnassignedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 1), UnassignedByOperatorID: f.operatorID},
		&starterset.StarterSetGrantDecksAssignedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 3), AssignedByOperatorID: f.operatorID},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{starterset.StarterSetGrantDecksSpecTag(f.id)}, event.Tags())
	}
	require.Equal(t, grantDeckIDs(t, 2, 3), grantDecksOf(t, state))
}

// 持ち方は配るデッキと同じで、それぞれ自分の境界のタグだけを書く
func TestDecideStarterSetSetUnlocks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	boards, _ := apply(t, f.unlockBoardsBoundary(t), starterset.DecideStarterSetSetUnlockBoards, f.setUnlockBoardsCommand(boardIDs(t, 1, 2)...))
	npcAvatars, _ := apply(t, f.unlockNPCAvatarsBoundary(t), starterset.DecideStarterSetSetUnlockNPCAvatars, f.setUnlockNPCAvatarsCommand(npcAvatarIDs(t, 1)...))

	boardsState, boardEvents := apply(t, boards, starterset.DecideStarterSetSetUnlockBoards, f.setUnlockBoardsCommand(boardIDs(t, 2, 3)...))
	npcAvatarsState, npcAvatarEvents := apply(t, npcAvatars, starterset.DecideStarterSetSetUnlockNPCAvatars, f.setUnlockNPCAvatarsCommand(npcAvatarIDs(t, 4)...))

	require.Equal(t, []domain.Event{
		&starterset.StarterSetUnlockBoardsUnassignedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 1), UnassignedByOperatorID: f.operatorID},
		&starterset.StarterSetUnlockBoardsAssignedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 3), AssignedByOperatorID: f.operatorID},
	}, boardEvents)
	require.Equal(t, []domain.Event{
		&starterset.StarterSetUnlockNPCAvatarsUnassignedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 1), UnassignedByOperatorID: f.operatorID},
		&starterset.StarterSetUnlockNPCAvatarsAssignedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 4), AssignedByOperatorID: f.operatorID},
	}, npcAvatarEvents)
	for _, event := range boardEvents {
		require.Equal(t, []domain.Tag{starterset.StarterSetUnlockBoardsSpecTag(f.id)}, event.Tags())
	}
	for _, event := range npcAvatarEvents {
		require.Equal(t, []domain.Tag{starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id)}, event.Tags())
	}
	boardsSet, ok := boardsState.(starterset.StarterSetUnlockBoards)
	require.True(t, ok)
	require.Equal(t, boardIDs(t, 2, 3), boardsSet.BoardIDs)
	npcAvatarsSet, ok := npcAvatarsState.(starterset.StarterSetUnlockNPCAvatars)
	require.True(t, ok)
	require.Equal(t, npcAvatarIDs(t, 4), npcAvatarsSet.NPCAvatarIDs)
}

func TestDecideStarterSetSetAssignments_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	_, grantDecksErr := starterset.DecideStarterSetSetGrantDecks(f.grantDecksBoundary(t), f.setGrantDecksCommand(grantDeckIDs(t, 1, 1)...), changedAt)
	_, boardsErr := starterset.DecideStarterSetSetUnlockBoards(f.unlockBoardsBoundary(t), f.setUnlockBoardsCommand(boardIDs(t, 2, 2)...), changedAt)
	_, npcAvatarsErr := starterset.DecideStarterSetSetUnlockNPCAvatars(f.unlockNPCAvatarsBoundary(t), f.setUnlockNPCAvatarsCommand(npcAvatarIDs(t, 3, 3)...), changedAt)

	require.ErrorIs(t, grantDecksErr, starterset.ErrAssignmentDuplicated)
	require.ErrorIs(t, boardsErr, starterset.ErrAssignmentDuplicated)
	require.ErrorIs(t, npcAvatarsErr, starterset.ErrAssignmentDuplicated)
}

// 画面で見た revision を古くしないため
func TestDecideStarterSet_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	assigned, _ := apply(t, f.grantDecksBoundary(t), starterset.DecideStarterSetSetGrantDecks, f.setGrantDecksCommand(grantDeckIDs(t, 1, 2)...))
	published, publishEvents := f.publish(t)
	retired, history := f.retire(t)
	tests := map[string]func() ([]domain.Event, error){
		"same_empty_grant_decks": func() ([]domain.Event, error) {
			return starterset.DecideStarterSetSetGrantDecks(f.grantDecksBoundary(t), f.setGrantDecksCommand(), changedAt)
		},
		"reordered_grant_decks": func() ([]domain.Event, error) {
			return starterset.DecideStarterSetSetGrantDecks(assigned, f.setGrantDecksCommand(grantDeckIDs(t, 2, 1)...), changedAt)
		},
		"same_empty_unlock_boards": func() ([]domain.Event, error) {
			return starterset.DecideStarterSetSetUnlockBoards(f.unlockBoardsBoundary(t), f.setUnlockBoardsCommand(), changedAt)
		},
		"same_empty_unlock_npc_avatars": func() ([]domain.Event, error) {
			return starterset.DecideStarterSetSetUnlockNPCAvatars(f.unlockNPCAvatarsBoundary(t), f.setUnlockNPCAvatarsCommand(), changedAt)
		},
		"publish_published": func() ([]domain.Event, error) {
			return starterset.DecideStarterSetPublish(published, publication(t, publishEvents...), starterset.StarterSetPublishCommand{}, changedAt)
		},
		"retire_retired": func() ([]domain.Event, error) {
			return starterset.DecideStarterSetRetire(retired, publication(t, history...), starterset.StarterSetRetireCommand{}, changedAt)
		},
	}
	for name, decide := range tests {
		t.Run(name, func(t *testing.T) {
			events, err := decide()

			require.NoError(t, err)
			require.Empty(t, events)
		})
	}
}

// 状態を書き換えないよう、イベント・コマンドが持つ一覧と状態の一覧は別にする
func TestStarterSetGrantDecks_AreNotSharedWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	requested := grantDeckIDs(t, 1, 2)

	state, events := apply(t, f.grantDecksBoundary(t), starterset.DecideStarterSetSetGrantDecks, f.setGrantDecksCommand(requested...))
	requested[0] = grantDeckIDs(t, 9)[0]
	assigned, ok := events[0].(*starterset.StarterSetGrantDecksAssignedEvent)
	require.True(t, ok)
	assigned.GrantDeckIDs[1] = grantDeckIDs(t, 8)[0]

	require.Equal(t, grantDeckIDs(t, 1, 2), grantDecksOf(t, state))
}

// 公開に満たす中身の条件は持たない（配るデッキが無くても公開できる。core#227 の決定 H）。公開は公開の枠のタグも書く
func TestDecideStarterSetPublish_PublishesTheDraftWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events, err := starterset.DecideStarterSetPublish(f.draftLifecycle(t), publication(t), starterset.StarterSetPublishCommand{PublishedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&starterset.StarterSetPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{starterset.StarterSetLifecycleTag(f.id), starterset.StarterSetPublicationTag()}, events[0].Tags())
}

// 公開中は同時に MaxPublished まで（決定 J）。ほかのセットを使用不可にすれば枠が空く
func TestDecideStarterSetPublish_RejectsWhileAnotherIsPublished(t *testing.T) {
	f := newFixture(t)
	other := fixture{id: startersettest.ID(t, 51), operatorID: f.operatorID}
	_, otherPublished := other.publish(t)
	_, otherRetired := other.retire(t)

	_, limitErr := starterset.DecideStarterSetPublish(f.draftLifecycle(t), publication(t, otherPublished...), starterset.StarterSetPublishCommand{}, changedAt)
	events, err := starterset.DecideStarterSetPublish(f.draftLifecycle(t), publication(t, otherRetired...), starterset.StarterSetPublishCommand{}, changedAt)

	require.ErrorIs(t, limitErr, starterset.ErrLimitReached)
	require.NoError(t, err)
	require.Len(t, events, 1)
}

// 使用不可は公開の枠を空けるので、公開の枠のタグも書く。使用不可から公開し直せる
func TestDecideStarterSetStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published, publishEvents := f.publish(t)

	retiredEvents, err := starterset.DecideStarterSetRetire(published, publication(t, publishEvents...), starterset.StarterSetRetireCommand{RetiredByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	retired := saved(t, published, retiredEvents)
	history := append(publishEvents, retiredEvents...)
	republishedEvents, err := starterset.DecideStarterSetPublish(retired, publication(t, history...), starterset.StarterSetPublishCommand{}, changedAt)
	require.NoError(t, err)

	require.Equal(t, starterset.StatusPublished, statusOf(t, published))
	require.Equal(t, []domain.Event{&starterset.StarterSetRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, []domain.Tag{starterset.StarterSetLifecycleTag(f.id), starterset.StarterSetPublicationTag()}, retiredEvents[0].Tags())
	require.Equal(t, starterset.StatusRetired, statusOf(t, retired))
	require.Len(t, republishedEvents, 1)
	require.Equal(t, starterset.StatusPublished, statusOf(t, saved(t, retired, republishedEvents)))
}

func TestDecideStarterSetRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := starterset.DecideStarterSetRetire(f.draftLifecycle(t), publication(t), starterset.StarterSetRetireCommand{}, changedAt)

	require.ErrorIs(t, err, starterset.ErrInvalidStatusTransition)
}

// 公開の枠は公開・使用不可を順に集め直し、版は公開の枠のタグの最後の版
func TestEvolveStarterSetPublication_TracksThePublishedSets(t *testing.T) {
	first := newFixture(t)
	second := fixture{id: startersettest.ID(t, 51), operatorID: first.operatorID}
	_, history := first.retire(t)
	_, secondPublished := second.publish(t)
	history = append(history, secondPublished...)

	state := publication(t, history...)

	require.Equal(t, []starterset.ID{second.id}, state.PublishedStarterSetIDs)
	require.Equal(t, domain.Versions{starterset.StarterSetPublicationTag(): 3}, state.Versions)
}

// 公開の判定を通らずに、公開中のセットの公開・公開していないセットの使用不可が並ぶのは、壊れた記録
func TestEvolveStarterSetPublication_RejectsABrokenHistory(t *testing.T) {
	f := newFixture(t)
	_, publishEvents := f.publish(t)
	_, history := f.retire(t)
	retireOnly := history[len(history)-1:]

	_, twiceErr := starterset.EvolveStarterSetPublication(loaded(append(publishEvents, publishEvents...), starterset.StarterSetPublicationTag()))
	_, retireErr := starterset.EvolveStarterSetPublication(loaded(retireOnly, starterset.StarterSetPublicationTag()))

	require.ErrorIs(t, twiceErr, starterset.ErrInvalidStarterSetPublicationState)
	require.ErrorIs(t, retireErr, starterset.ErrInvalidStarterSetPublicationState)
}

// どの操作も自分の境界の状態だけを受け付ける（境界を取り違えた読み方・登録の前・削除の後を止める）
func TestDecideStarterSet_RejectsStatesOfOtherBoundaries(t *testing.T) {
	f := newFixture(t)
	grantDecks, unlockBoards, lifecycle := f.grantDecksBoundary(t), f.unlockBoardsBoundary(t), f.draftLifecycle(t)
	setGrantDecks := func(state starterset.StarterSetState) error {
		_, err := starterset.DecideStarterSetSetGrantDecks(state, f.setGrantDecksCommand(grantDeckIDs(t, 1)...), changedAt)
		return err
	}
	setUnlockBoards := func(state starterset.StarterSetState) error {
		_, err := starterset.DecideStarterSetSetUnlockBoards(state, f.setUnlockBoardsCommand(boardIDs(t, 1)...), changedAt)
		return err
	}
	setUnlockNPCAvatars := func(state starterset.StarterSetState) error {
		_, err := starterset.DecideStarterSetSetUnlockNPCAvatars(state, f.setUnlockNPCAvatarsCommand(npcAvatarIDs(t, 1)...), changedAt)
		return err
	}
	publish := func(state starterset.StarterSetState) error {
		_, err := starterset.DecideStarterSetPublish(state, publication(t), starterset.StarterSetPublishCommand{}, changedAt)
		return err
	}
	tests := map[string]error{
		"set_grant_decks_on_unlock_boards":      setGrantDecks(unlockBoards),
		"set_grant_decks_on_lifecycle":          setGrantDecks(lifecycle),
		"set_grant_decks_on_unregistered":       setGrantDecks(starterset.StarterSetGrantDecksInitialState(f.id)),
		"set_grant_decks_on_deleted":            setGrantDecks(f.deletedGrantDecks(t)),
		"set_unlock_boards_on_grant_decks":      setUnlockBoards(grantDecks),
		"set_unlock_npc_avatars_on_lifecycle":   setUnlockNPCAvatars(lifecycle),
		"publish_on_grant_decks":                publish(grantDecks),
		"publish_on_unregistered":               publish(starterset.StarterSetLifecycleInitialState(f.id)),
		"set_unlock_npc_avatars_on_grant_decks": setUnlockNPCAvatars(grantDecks),
	}
	for name, err := range tests {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, err, starterset.ErrInvalidStarterSetState)
		})
	}
}

// 削除は、4 つの面のタグと、名簿の持ち主・今の名前のタグを書く。以後の操作はどの境界でも止まり、名前は手放される
func TestDecideStarterSetDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	grantDecks, unlockBoards, unlockNPCAvatars, lifecycle := f.grantDecksBoundary(t), f.unlockBoardsBoundary(t), f.unlockNPCAvatarsBoundary(t), f.draftLifecycle(t)
	named := registerName(t, f.id, "スターターセット")

	events, err := starterset.DecideStarterSetDelete(
		grantDecks, unlockBoards, unlockNPCAvatars, lifecycle, ownerState(t, f.id, named...), starterset.StarterSetDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt,
	)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&starterset.StarterSetDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, Name: startersettest.Name(t, "スターターセット"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		starterset.StarterSetGrantDecksSpecTag(f.id), starterset.StarterSetUnlockBoardsSpecTag(f.id),
		starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id), starterset.StarterSetLifecycleTag(f.id),
		starterset.StarterSetNameTag(startersettest.Name(t, "スターターセット")), starterset.StarterSetNameOwnerTag(f.id),
	}, events[0].Tags())
	require.Equal(t, starterset.DeletedStarterSet{ID: f.id, Versions: versionsOf(starterset.StarterSetGrantDecksSpecTag(f.id), 2), Position: 2}, saved(t, grantDecks, events))
	require.Equal(t, starterset.DeletedStarterSet{ID: f.id, Versions: versionsOf(starterset.StarterSetUnlockBoardsSpecTag(f.id), 2), Position: 2}, saved(t, unlockBoards, events))
	require.Equal(t, starterset.DeletedStarterSet{ID: f.id, Versions: versionsOf(starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id), 2), Position: 2}, saved(t, unlockNPCAvatars, events))
	require.Equal(t, starterset.DeletedStarterSet{ID: f.id, Versions: versionsOf(starterset.StarterSetLifecycleTag(f.id), 2), Position: 2}, saved(t, lifecycle, events))
	other := startersettest.ID(t, 51)
	_, reuseErr := starterset.DecideStarterSetNameRegister(
		nameState(t, other, "スターターセット", append(named, events...)...), starterset.StarterSetNameRegisterCommand{StarterSetID: other, Name: startersettest.Name(t, "スターターセット")}, changedAt,
	)
	require.NoError(t, reuseErr)
	_, renameErr := starterset.DecideStarterSetNameChange(
		nameState(t, f.id, "別のセット", append(named, events...)...), starterset.StarterSetNameChangeCommand{StarterSetID: f.id, Name: startersettest.Name(t, "別のセット")}, changedAt,
	)
	require.ErrorIs(t, renameErr, starterset.ErrStarterSetNotFound)
}

// 公開したものは game に写して配っているため、準備中だけ消せる
func TestDecideStarterSetDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	named := registerName(t, f.id, "スターターセット")
	tests := map[string]starterset.StarterSetState{
		"published": f.publishedLifecycle(t),
		"retired":   f.retiredLifecycle(t),
	}
	for name, lifecycle := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := starterset.DecideStarterSetDelete(
				f.grantDecksBoundary(t), f.unlockBoardsBoundary(t), f.unlockNPCAvatarsBoundary(t), lifecycle, ownerState(t, f.id, named...), starterset.StarterSetDeleteCommand{}, changedAt,
			)

			require.ErrorIs(t, err, starterset.ErrNotDraft)
		})
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、その境界のタグを持つイベントだけを当てる
func TestEvolveStarterSet_AppliesOnlyEventsWithTheTagOfTheBoundary(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	_, grantDeckEvents := apply(t, f.grantDecksBoundary(t), starterset.DecideStarterSetSetGrantDecks, f.setGrantDecksCommand(grantDeckIDs(t, 1)...))
	_, boardEvents := apply(t, f.unlockBoardsBoundary(t), starterset.DecideStarterSetSetUnlockBoards, f.setUnlockBoardsCommand(boardIDs(t, 2)...))
	_, npcAvatarEvents := apply(t, f.unlockNPCAvatarsBoundary(t), starterset.DecideStarterSetSetUnlockNPCAvatars, f.setUnlockNPCAvatarsCommand(npcAvatarIDs(t, 3)...))
	_, publishEvents := f.publish(t)
	for _, more := range [][]domain.Event{grantDeckEvents, boardEvents, npcAvatarEvents, publishEvents, registerName(t, f.id, "スターターセット")} {
		history = append(history, more...)
	}
	recorded := recordedEvents(domain.Versions{}, 1, history...)

	grantDecks, grantDecksErr := starterset.EvolveStarterSetGrantDecks(starterset.StarterSetGrantDecksInitialState(f.id), recorded)
	unlockBoards, unlockBoardsErr := starterset.EvolveStarterSetUnlockBoards(starterset.StarterSetUnlockBoardsInitialState(f.id), recorded)
	unlockNPCAvatars, unlockNPCAvatarsErr := starterset.EvolveStarterSetUnlockNPCAvatars(starterset.StarterSetUnlockNPCAvatarsInitialState(f.id), recorded)
	lifecycle, lifecycleErr := starterset.EvolveStarterSetLifecycle(starterset.StarterSetLifecycleInitialState(f.id), recorded)

	require.NoError(t, errors.Join(grantDecksErr, unlockBoardsErr, unlockNPCAvatarsErr, lifecycleErr))
	require.Equal(t, starterset.StarterSetGrantDecks{
		ID: f.id, PublicID: publicID, GrantDeckIDs: grantDeckIDs(t, 1), Versions: versionsOf(starterset.StarterSetGrantDecksSpecTag(f.id), 2), Position: 2,
	}, grantDecks)
	require.Equal(t, starterset.StarterSetUnlockBoards{
		ID: f.id, BoardIDs: boardIDs(t, 2), Versions: versionsOf(starterset.StarterSetUnlockBoardsSpecTag(f.id), 2), Position: 3,
	}, unlockBoards)
	require.Equal(t, starterset.StarterSetUnlockNPCAvatars{
		ID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 3), Versions: versionsOf(starterset.StarterSetUnlockNPCAvatarsSpecTag(f.id), 2), Position: 4,
	}, unlockNPCAvatars)
	require.Equal(t, starterset.StarterSetLifecycle{
		ID: f.id, Status: starterset.StatusPublished, Versions: versionsOf(starterset.StarterSetLifecycleTag(f.id), 2), Position: 5,
	}, lifecycle)
}

// 公開の枠のタグで読むと、ほかのスターターセットの公開・使用不可も並ぶ。ライフサイクルの状態はこのセットのタグを持つものだけを当てる
func TestEvolveStarterSetLifecycle_IgnoresOtherStarterSetsReadByThePublicationTag(t *testing.T) {
	f := newFixture(t)
	other := fixture{id: startersettest.ID(t, 51), operatorID: f.operatorID}
	_, otherHistory := other.retire(t)
	history := append(f.registerEvents(t), otherHistory...)

	state, err := starterset.EvolveStarterSetLifecycle(starterset.StarterSetLifecycleInitialState(f.id), recordedEvents(domain.Versions{}, 1, history...))

	require.NoError(t, err)
	require.Equal(t, starterset.StarterSetLifecycle{ID: f.id, Status: starterset.StatusDraft, Versions: versionsOf(starterset.StarterSetLifecycleTag(f.id), 1), Position: 1}, state)
}

func TestStarterSetNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, starterset.StarterSetNameTag(startersettest.Name(t, " starter セット ")), starterset.StarterSetNameTag(startersettest.Name(t, "Ｓtarter セット")))
}

func TestDecideStarterSetNameRegister_RejectsANameInUse(t *testing.T) {
	f := newFixture(t)
	other := startersettest.ID(t, 51)
	state := nameState(t, other, "ＡＢＣ", registerName(t, f.id, "abc")...)

	_, err := starterset.DecideStarterSetNameRegister(state, starterset.StarterSetNameRegisterCommand{StarterSetID: other, Name: startersettest.Name(t, "ＡＢＣ")}, changedAt)

	require.ErrorIs(t, err, starterset.ErrNameAlreadyRegistered)
}

// 名前を変えると、前の名前は手放され、ほかのスターターセットが使える
func TestDecideStarterSetNameChange_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	registered := registerName(t, f.id, "スターターセット")

	events, err := starterset.DecideStarterSetNameChange(
		nameState(t, f.id, "別のセット", registered...),
		starterset.StarterSetNameChangeCommand{StarterSetID: f.id, Name: startersettest.Name(t, "別のセット"), ChangedByOperatorID: f.operatorID}, changedAt,
	)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&starterset.StarterSetNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: startersettest.Name(t, "スターターセット"), Name: startersettest.Name(t, "別のセット"),
		StarterSetID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		starterset.StarterSetNameTag(startersettest.Name(t, "スターターセット")), starterset.StarterSetNameTag(startersettest.Name(t, "別のセット")), starterset.StarterSetNameOwnerTag(f.id),
	}, events[0].Tags())
	other := startersettest.ID(t, 51)
	_, reuseErr := starterset.DecideStarterSetNameRegister(
		nameState(t, other, "スターターセット", append(registered, events...)...), starterset.StarterSetNameRegisterCommand{StarterSetID: other, Name: startersettest.Name(t, "スターターセット")}, changedAt,
	)
	require.NoError(t, reuseErr)
}

func TestDecideStarterSetNameChange_RejectsANameUsedByAnotherStarterSet(t *testing.T) {
	f := newFixture(t)
	history := append(registerName(t, f.id, "スターターセット"), registerName(t, startersettest.ID(t, 51), "別のセット")...)

	_, err := starterset.DecideStarterSetNameChange(nameState(t, f.id, "別のセット", history...), starterset.StarterSetNameChangeCommand{StarterSetID: f.id, Name: startersettest.Name(t, "別のセット")}, changedAt)

	require.ErrorIs(t, err, starterset.ErrNameAlreadyRegistered)
}

func TestDecideStarterSetNameChange_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events, err := starterset.DecideStarterSetNameChange(
		nameState(t, f.id, "スターターセット", registerName(t, f.id, "スターターセット")...), starterset.StarterSetNameChangeCommand{StarterSetID: f.id, Name: startersettest.Name(t, "スターターセット")}, changedAt,
	)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideStarterSetNameChange_RejectsAStarterSetNotInTheRoster(t *testing.T) {
	f := newFixture(t)
	other := startersettest.ID(t, 51)

	_, err := starterset.DecideStarterSetNameChange(
		nameState(t, other, "別のセット", registerName(t, f.id, "スターターセット")...), starterset.StarterSetNameChangeCommand{StarterSetID: other, Name: startersettest.Name(t, "別のセット")}, changedAt,
	)

	require.ErrorIs(t, err, starterset.ErrStarterSetNotFound)
}

// 名前のタグを読まなくても、今の名前のタグの版は、その名前を得たイベントから取る（削除で今の名前のタグを書くため）
func TestEvolveStarterSetNameOwner_TakesTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := startersettest.ID(t, 51)
	history := append(registerName(t, other, "セットA"), registerName(t, f.id, "セットB")...)
	history = append(history, renameName(t, other, "セットC", history...)...)
	history = append(history, renameName(t, f.id, "セットA", history...)...)

	state := ownerState(t, f.id, history...)

	require.Equal(t, startersettest.Name(t, "セットA"), state.Current)
	require.Equal(t, int64(4), state.Position)
	require.Equal(t, domain.Versions{
		starterset.StarterSetNameOwnerTag(f.id):                      2,
		starterset.StarterSetNameTag(startersettest.Name(t, "セットA")): 3,
	}, state.Versions)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestStarterSetEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	events := f.registerEvents(t)
	grantDecks, _ := apply(t, f.grantDecksBoundary(t), starterset.DecideStarterSetSetGrantDecks, f.setGrantDecksCommand(grantDeckIDs(t, 1)...))
	_, grantDeckEvents := apply(t, grantDecks, starterset.DecideStarterSetSetGrantDecks, f.setGrantDecksCommand(grantDeckIDs(t, 2)...))
	boards, _ := apply(t, f.unlockBoardsBoundary(t), starterset.DecideStarterSetSetUnlockBoards, f.setUnlockBoardsCommand(boardIDs(t, 1)...))
	_, boardEvents := apply(t, boards, starterset.DecideStarterSetSetUnlockBoards, f.setUnlockBoardsCommand(boardIDs(t, 2)...))
	npcAvatars, _ := apply(t, f.unlockNPCAvatarsBoundary(t), starterset.DecideStarterSetSetUnlockNPCAvatars, f.setUnlockNPCAvatarsCommand(npcAvatarIDs(t, 1)...))
	_, npcAvatarEvents := apply(t, npcAvatars, starterset.DecideStarterSetSetUnlockNPCAvatars, f.setUnlockNPCAvatarsCommand(npcAvatarIDs(t, 2)...))
	_, statusEvents := f.retire(t)
	named := registerName(t, f.id, "スターターセット")
	renamed := renameName(t, f.id, "別のセット", named...)
	deleted, err := starterset.DecideStarterSetDelete(
		f.grantDecksBoundary(t), f.unlockBoardsBoundary(t), f.unlockNPCAvatarsBoundary(t), f.draftLifecycle(t), ownerState(t, f.id, append(named, renamed...)...),
		starterset.StarterSetDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt,
	)
	require.NoError(t, err)
	for _, more := range [][]domain.Event{grantDeckEvents, boardEvents, npcAvatarEvents, statusEvents, named, renamed, deleted} {
		events = append(events, more...)
	}
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range starterset.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}

	require.Len(t, events, len(decoders))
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
