package npcavatar_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := npcavatar.NewName("  ゴリガン  ")
	require.NoError(t, err)
	require.Equal(t, "ゴリガン", name.String())

	_, err = npcavatar.NewName(strings.Repeat("あ", npcavatar.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: npcavatar.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", npcavatar.MaxNameLength+1), want: npcavatar.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcavatar.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        npcavatar.Status
		retire      bool
		want        npcavatar.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: npcavatar.StatusDraft, want: npcavatar.StatusPublished, wantChanged: true},
		"publish_retired":   {from: npcavatar.StatusRetired, want: npcavatar.StatusPublished, wantChanged: true},
		"publish_published": {from: npcavatar.StatusPublished, want: npcavatar.StatusPublished},
		"retire_published":  {from: npcavatar.StatusPublished, retire: true, want: npcavatar.StatusRetired, wantChanged: true},
		"retire_retired":    {from: npcavatar.StatusRetired, retire: true, want: npcavatar.StatusRetired},
		"retire_draft":      {from: npcavatar.StatusDraft, retire: true, want: npcavatar.StatusDraft, wantErr: npcavatar.ErrInvalidStatusTransition},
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
	_, err := npcavatar.NewStatus("archived")

	require.ErrorIs(t, err, npcavatar.ErrStatusUnknown)
}

// 登録は空の割り当ての準備中で、3 つの境界のタグを書く
func TestDecideNPCAvatarRegister_MakesADraftWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events := f.registerEvents(t)

	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), NPCAvatarID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.NPCAvatarDecksSpecTag(f.id), npcavatar.NPCAvatarMindsetsSpecTag(f.id), npcavatar.NPCAvatarLifecycleTag(f.id),
	}, events[0].Tags())
	decksVersions := domain.Versions{npcavatar.NPCAvatarDecksSpecTag(f.id): 1}
	mindsetsVersions := domain.Versions{npcavatar.NPCAvatarMindsetsSpecTag(f.id): 1}
	lifecycleVersions := domain.Versions{npcavatar.NPCAvatarLifecycleTag(f.id): 1}
	require.Equal(t, npcavatar.NPCAvatarDecks{ID: f.id, PublicID: publicID, Versions: decksVersions, Position: 1}, f.decksBoundary(t))
	require.Equal(t, npcavatar.NPCAvatarMindsets{ID: f.id, Versions: mindsetsVersions, Position: 1}, f.mindsetsBoundary(t))
	require.Equal(t, npcavatar.NPCAvatarLifecycle{ID: f.id, Status: npcavatar.StatusDraft, Versions: lifecycleVersions, Position: 1}, f.draftLifecycle(t))
}

func TestDecideNPCAvatarRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)

	_, err := npcavatar.DecideNPCAvatarRegister(f.decksBoundary(t), npcavatar.NPCAvatarRegisterCommand{PublicID: publicID}, changedAt)

	require.ErrorIs(t, err, npcavatar.ErrInvalidNPCAvatarState)
}

// 外したものと割り当てたものを、外す → 割り当てるの順に 1 回の保存で出す。一覧の順は割り当てた順（残ったもの → 新しいもの）
func TestDecideNPCAvatarSetDecks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	first, _ := apply(t, f.decksBoundary(t), npcavatar.DecideNPCAvatarSetDecks, f.setDecksCommand(deckIDs(t, 1, 2)...))

	state, events := apply(t, first, npcavatar.DecideNPCAvatarSetDecks, f.setDecksCommand(deckIDs(t, 3, 2)...))

	require.Equal(t, []domain.Event{
		&npcavatar.NPCAvatarDecksUnassignedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 1), UnassignedByOperatorID: f.operatorID},
		&npcavatar.NPCAvatarDecksAssignedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 3), AssignedByOperatorID: f.operatorID},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{npcavatar.NPCAvatarDecksSpecTag(f.id)}, event.Tags())
	}
	require.Equal(t, deckIDs(t, 2, 3), decksOf(t, state))
}

// 持ち方は使うデッキと同じ
func TestDecideNPCAvatarSetMindsets_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	first, _ := apply(t, f.mindsetsBoundary(t), npcavatar.DecideNPCAvatarSetMindsets, f.setMindsetsCommand(mindsetIDs(t, 1, 2)...))

	state, events := apply(t, first, npcavatar.DecideNPCAvatarSetMindsets, f.setMindsetsCommand(mindsetIDs(t, 3)...))

	require.Equal(t, []domain.Event{
		&npcavatar.NPCAvatarMindsetsUnassignedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 1, 2), UnassignedByOperatorID: f.operatorID},
		&npcavatar.NPCAvatarMindsetsAssignedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 3), AssignedByOperatorID: f.operatorID},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{npcavatar.NPCAvatarMindsetsSpecTag(f.id)}, event.Tags())
	}
	require.Equal(t, mindsetIDs(t, 3), mindsetsOf(t, state))
}

func TestDecideNPCAvatarSetAssignments_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	_, decksErr := npcavatar.DecideNPCAvatarSetDecks(f.decksBoundary(t), f.setDecksCommand(deckIDs(t, 1, 1)...), changedAt)
	_, mindsetsErr := npcavatar.DecideNPCAvatarSetMindsets(f.mindsetsBoundary(t), f.setMindsetsCommand(mindsetIDs(t, 2, 2)...), changedAt)

	require.ErrorIs(t, decksErr, npcavatar.ErrAssignmentDuplicated)
	require.ErrorIs(t, mindsetsErr, npcavatar.ErrAssignmentDuplicated)
}

// 画面で見た revision を古くしないため
func TestDecideNPCAvatar_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	assigned, _ := apply(t, f.decksBoundary(t), npcavatar.DecideNPCAvatarSetDecks, f.setDecksCommand(deckIDs(t, 1, 2)...))
	tests := map[string]func() ([]domain.Event, error){
		"same_empty_decks": func() ([]domain.Event, error) {
			return npcavatar.DecideNPCAvatarSetDecks(f.decksBoundary(t), f.setDecksCommand(), changedAt)
		},
		"reordered_decks": func() ([]domain.Event, error) {
			return npcavatar.DecideNPCAvatarSetDecks(assigned, f.setDecksCommand(deckIDs(t, 2, 1)...), changedAt)
		},
		"same_empty_mindsets": func() ([]domain.Event, error) {
			return npcavatar.DecideNPCAvatarSetMindsets(f.mindsetsBoundary(t), f.setMindsetsCommand(), changedAt)
		},
		"publish_published": func() ([]domain.Event, error) {
			return npcavatar.DecideNPCAvatarPublish(f.publishedLifecycle(t), npcavatar.NPCAvatarPublishCommand{}, changedAt)
		},
		"retire_retired": func() ([]domain.Event, error) {
			return npcavatar.DecideNPCAvatarRetire(f.retiredLifecycle(t), npcavatar.NPCAvatarRetireCommand{}, changedAt)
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
func TestNPCAvatarDecks_AreNotSharedWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	requested := deckIDs(t, 1, 2)

	state, events := apply(t, f.decksBoundary(t), npcavatar.DecideNPCAvatarSetDecks, f.setDecksCommand(requested...))
	requested[0] = deckIDs(t, 9)[0]
	assigned, ok := events[0].(*npcavatar.NPCAvatarDecksAssignedEvent)
	require.True(t, ok)
	assigned.NPCDeckIDs[1] = deckIDs(t, 8)[0]

	require.Equal(t, deckIDs(t, 1, 2), decksOf(t, state))
}

// 公開に満たす条件は持たない（割り当てが無くても公開できる。core#226 の決定 H）
func TestDecideNPCAvatarPublish_PublishesTheDraftWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events, err := npcavatar.DecideNPCAvatarPublish(f.draftLifecycle(t), npcavatar.NPCAvatarPublishCommand{PublishedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{npcavatar.NPCAvatarLifecycleTag(f.id)}, events[0].Tags())
}

func TestDecideNPCAvatarStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published := f.publishedLifecycle(t)

	retired, retiredEvents := apply(t, published, npcavatar.DecideNPCAvatarRetire, npcavatar.NPCAvatarRetireCommand{RetiredByOperatorID: f.operatorID})
	republished, republishedEvents := apply(t, retired, npcavatar.DecideNPCAvatarPublish, npcavatar.NPCAvatarPublishCommand{PublishedByOperatorID: f.operatorID})

	require.Equal(t, npcavatar.StatusPublished, statusOf(t, published))
	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, npcavatar.StatusRetired, statusOf(t, retired))
	require.Len(t, republishedEvents, 1)
	require.Equal(t, npcavatar.StatusPublished, statusOf(t, republished))
}

func TestDecideNPCAvatarRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := npcavatar.DecideNPCAvatarRetire(f.draftLifecycle(t), npcavatar.NPCAvatarRetireCommand{}, changedAt)

	require.ErrorIs(t, err, npcavatar.ErrInvalidStatusTransition)
}

// どの操作も自分の境界の状態だけを受け付ける（境界を取り違えた読み方・登録の前・削除の後を止める）
func TestDecideNPCAvatar_RejectsStatesOfOtherBoundaries(t *testing.T) {
	f := newFixture(t)
	decks, mindsets, lifecycle := f.decksBoundary(t), f.mindsetsBoundary(t), f.draftLifecycle(t)
	setDecks := func(state npcavatar.NPCAvatarState) error {
		_, err := npcavatar.DecideNPCAvatarSetDecks(state, f.setDecksCommand(deckIDs(t, 1)...), changedAt)
		return err
	}
	setMindsets := func(state npcavatar.NPCAvatarState) error {
		_, err := npcavatar.DecideNPCAvatarSetMindsets(state, f.setMindsetsCommand(mindsetIDs(t, 1)...), changedAt)
		return err
	}
	publish := func(state npcavatar.NPCAvatarState) error {
		_, err := npcavatar.DecideNPCAvatarPublish(state, npcavatar.NPCAvatarPublishCommand{}, changedAt)
		return err
	}
	tests := map[string]error{
		"set_decks_on_mindsets":     setDecks(mindsets),
		"set_decks_on_lifecycle":    setDecks(lifecycle),
		"set_decks_on_unregistered": setDecks(npcavatar.NPCAvatarDecksInitialState(f.id)),
		"set_decks_on_deleted":      setDecks(f.deletedDecks(t)),
		"set_mindsets_on_decks":     setMindsets(decks),
		"publish_on_decks":          publish(decks),
		"publish_on_unregistered":   publish(npcavatar.NPCAvatarLifecycleInitialState(f.id)),
	}
	for name, err := range tests {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, err, npcavatar.ErrInvalidNPCAvatarState)
		})
	}
}

// 削除は、3 つの面のタグと、名簿の持ち主・今の名前のタグを書く。以後の操作はどの境界でも止まり、名前は手放される
func TestDecideNPCAvatarDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	decks, mindsets, lifecycle := f.decksBoundary(t), f.mindsetsBoundary(t), f.draftLifecycle(t)
	named := registerName(t, f.id, "ゴリガン")

	events, err := npcavatar.DecideNPCAvatarDelete(decks, mindsets, lifecycle, ownerState(t, f.id, named...), npcavatar.NPCAvatarDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, Name: npcavatartest.Name(t, "ゴリガン"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.NPCAvatarDecksSpecTag(f.id), npcavatar.NPCAvatarMindsetsSpecTag(f.id), npcavatar.NPCAvatarLifecycleTag(f.id),
		npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "ゴリガン")), npcavatar.NPCAvatarNameOwnerTag(f.id),
	}, events[0].Tags())
	decksVersions := domain.Versions{npcavatar.NPCAvatarDecksSpecTag(f.id): 2}
	mindsetsVersions := domain.Versions{npcavatar.NPCAvatarMindsetsSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{npcavatar.NPCAvatarLifecycleTag(f.id): 2}
	require.Equal(t, npcavatar.DeletedNPCAvatar{ID: f.id, Versions: decksVersions, Position: 2}, saved(t, decks, events))
	require.Equal(t, npcavatar.DeletedNPCAvatar{ID: f.id, Versions: mindsetsVersions, Position: 2}, saved(t, mindsets, events))
	require.Equal(t, npcavatar.DeletedNPCAvatar{ID: f.id, Versions: lifecycleVersions, Position: 2}, saved(t, lifecycle, events))
	other := npcavatartest.ID(t, 51)
	_, reuseErr := npcavatar.DecideNPCAvatarNameRegister(
		nameState(t, other, "ゴリガン", append(named, events...)...), npcavatar.NPCAvatarNameRegisterCommand{NPCAvatarID: other, Name: npcavatartest.Name(t, "ゴリガン")}, changedAt,
	)
	require.NoError(t, reuseErr)
	_, renameErr := npcavatar.DecideNPCAvatarNameChange(
		nameState(t, f.id, "森の番人", append(named, events...)...), npcavatar.NPCAvatarNameChangeCommand{NPCAvatarID: f.id, Name: npcavatartest.Name(t, "森の番人")}, changedAt,
	)
	require.ErrorIs(t, renameErr, npcavatar.ErrNPCAvatarNotFound)
}

// 公開したものはスターターセット等から使われうるため、準備中だけ消せる
func TestDecideNPCAvatarDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	named := registerName(t, f.id, "ゴリガン")
	tests := map[string]npcavatar.NPCAvatarState{
		"published": f.publishedLifecycle(t),
		"retired":   f.retiredLifecycle(t),
	}
	for name, lifecycle := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcavatar.DecideNPCAvatarDelete(f.decksBoundary(t), f.mindsetsBoundary(t), lifecycle, ownerState(t, f.id, named...), npcavatar.NPCAvatarDeleteCommand{}, changedAt)

			require.ErrorIs(t, err, npcavatar.ErrNotDraft)
		})
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、その境界のタグを持つイベントだけを当てる
func TestEvolveNPCAvatar_AppliesOnlyEventsWithTheTagOfTheBoundary(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	_, deckEvents := apply(t, f.decksBoundary(t), npcavatar.DecideNPCAvatarSetDecks, f.setDecksCommand(deckIDs(t, 1)...))
	_, mindsetEvents := apply(t, f.mindsetsBoundary(t), npcavatar.DecideNPCAvatarSetMindsets, f.setMindsetsCommand(mindsetIDs(t, 2)...))
	_, publishEvents := apply(t, f.draftLifecycle(t), npcavatar.DecideNPCAvatarPublish, npcavatar.NPCAvatarPublishCommand{})
	history = append(append(append(append(history, deckEvents...), mindsetEvents...), publishEvents...), registerName(t, f.id, "ゴリガン")...)
	recorded := recordedEvents(domain.Versions{}, 1, history...)

	decks, decksErr := npcavatar.EvolveNPCAvatarDecks(npcavatar.NPCAvatarDecksInitialState(f.id), recorded)
	mindsets, mindsetsErr := npcavatar.EvolveNPCAvatarMindsets(npcavatar.NPCAvatarMindsetsInitialState(f.id), recorded)
	lifecycle, lifecycleErr := npcavatar.EvolveNPCAvatarLifecycle(npcavatar.NPCAvatarLifecycleInitialState(f.id), recorded)

	require.NoError(t, errors.Join(decksErr, mindsetsErr, lifecycleErr))
	decksVersions := domain.Versions{npcavatar.NPCAvatarDecksSpecTag(f.id): 2}
	mindsetsVersions := domain.Versions{npcavatar.NPCAvatarMindsetsSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{npcavatar.NPCAvatarLifecycleTag(f.id): 2}
	require.Equal(t, npcavatar.NPCAvatarDecks{ID: f.id, PublicID: publicID, NPCDeckIDs: deckIDs(t, 1), Versions: decksVersions, Position: 2}, decks)
	require.Equal(t, npcavatar.NPCAvatarMindsets{ID: f.id, NPCMindsetIDs: mindsetIDs(t, 2), Versions: mindsetsVersions, Position: 3}, mindsets)
	require.Equal(t, npcavatar.NPCAvatarLifecycle{ID: f.id, Status: npcavatar.StatusPublished, Versions: lifecycleVersions, Position: 4}, lifecycle)
}

func TestNPCAvatarNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, " fire 剣士 ")), npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "Ｆire 剣士")))
}

func TestDecideNPCAvatarNameRegister_RejectsANameInUse(t *testing.T) {
	f := newFixture(t)
	other := npcavatartest.ID(t, 51)
	state := nameState(t, other, "ＡＢＣ", registerName(t, f.id, "abc")...)

	_, err := npcavatar.DecideNPCAvatarNameRegister(state, npcavatar.NPCAvatarNameRegisterCommand{NPCAvatarID: other, Name: npcavatartest.Name(t, "ＡＢＣ")}, changedAt)

	require.ErrorIs(t, err, npcavatar.ErrNameAlreadyRegistered)
}

// 名前を変えると、前の名前は手放され、ほかの NPC のアバターが使える
func TestDecideNPCAvatarNameChange_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	registered := registerName(t, f.id, "ゴリガン")

	events, err := npcavatar.DecideNPCAvatarNameChange(
		nameState(t, f.id, "森の番人", registered...),
		npcavatar.NPCAvatarNameChangeCommand{NPCAvatarID: f.id, Name: npcavatartest.Name(t, "森の番人"), ChangedByOperatorID: f.operatorID}, changedAt,
	)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcavatartest.Name(t, "ゴリガン"), Name: npcavatartest.Name(t, "森の番人"),
		NPCAvatarID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "ゴリガン")), npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "森の番人")), npcavatar.NPCAvatarNameOwnerTag(f.id),
	}, events[0].Tags())
	other := npcavatartest.ID(t, 51)
	_, reuseErr := npcavatar.DecideNPCAvatarNameRegister(
		nameState(t, other, "ゴリガン", append(registered, events...)...), npcavatar.NPCAvatarNameRegisterCommand{NPCAvatarID: other, Name: npcavatartest.Name(t, "ゴリガン")}, changedAt,
	)
	require.NoError(t, reuseErr)
}

func TestDecideNPCAvatarNameChange_RejectsANameUsedByAnotherNPCAvatar(t *testing.T) {
	f := newFixture(t)
	history := append(registerName(t, f.id, "ゴリガン"), registerName(t, npcavatartest.ID(t, 51), "森の番人")...)

	_, err := npcavatar.DecideNPCAvatarNameChange(nameState(t, f.id, "森の番人", history...), npcavatar.NPCAvatarNameChangeCommand{NPCAvatarID: f.id, Name: npcavatartest.Name(t, "森の番人")}, changedAt)

	require.ErrorIs(t, err, npcavatar.ErrNameAlreadyRegistered)
}

func TestDecideNPCAvatarNameChange_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events, err := npcavatar.DecideNPCAvatarNameChange(
		nameState(t, f.id, "ゴリガン", registerName(t, f.id, "ゴリガン")...), npcavatar.NPCAvatarNameChangeCommand{NPCAvatarID: f.id, Name: npcavatartest.Name(t, "ゴリガン")}, changedAt,
	)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideNPCAvatarNameChange_RejectsANPCAvatarNotInTheRoster(t *testing.T) {
	f := newFixture(t)
	other := npcavatartest.ID(t, 51)

	_, err := npcavatar.DecideNPCAvatarNameChange(
		nameState(t, other, "森の番人", registerName(t, f.id, "ゴリガン")...), npcavatar.NPCAvatarNameChangeCommand{NPCAvatarID: other, Name: npcavatartest.Name(t, "森の番人")}, changedAt,
	)

	require.ErrorIs(t, err, npcavatar.ErrNPCAvatarNotFound)
}

// 名前のタグを読まなくても、今の名前のタグの版は、その名前を得たイベントから取る（削除で今の名前のタグを書くため）
func TestEvolveNPCAvatarNameOwner_TakesTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := npcavatartest.ID(t, 51)
	history := append(registerName(t, other, "ゴリガン"), registerName(t, f.id, "森の番人")...)
	history = append(history, renameName(t, other, "炎の剣士", history...)...)
	history = append(history, renameName(t, f.id, "ゴリガン", history...)...)

	state := ownerState(t, f.id, history...)

	require.Equal(t, npcavatartest.Name(t, "ゴリガン"), state.Current)
	require.Equal(t, int64(4), state.Position)
	require.Equal(t, domain.Versions{
		npcavatar.NPCAvatarNameOwnerTag(f.id):                     2,
		npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "ゴリガン")): 3,
	}, state.Versions)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestNPCAvatarEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	events := f.registerEvents(t)
	assignedDecks, _ := apply(t, f.decksBoundary(t), npcavatar.DecideNPCAvatarSetDecks, f.setDecksCommand(deckIDs(t, 1)...))
	_, deckEvents := apply(t, assignedDecks, npcavatar.DecideNPCAvatarSetDecks, f.setDecksCommand(deckIDs(t, 2)...))
	assignedMindsets, _ := apply(t, f.mindsetsBoundary(t), npcavatar.DecideNPCAvatarSetMindsets, f.setMindsetsCommand(mindsetIDs(t, 1)...))
	_, mindsetEvents := apply(t, assignedMindsets, npcavatar.DecideNPCAvatarSetMindsets, f.setMindsetsCommand(mindsetIDs(t, 2)...))
	published, publishEvents := apply(t, f.draftLifecycle(t), npcavatar.DecideNPCAvatarPublish, npcavatar.NPCAvatarPublishCommand{PublishedByOperatorID: f.operatorID})
	_, retireEvents := apply(t, published, npcavatar.DecideNPCAvatarRetire, npcavatar.NPCAvatarRetireCommand{RetiredByOperatorID: f.operatorID})
	named := registerName(t, f.id, "ゴリガン")
	renamed := renameName(t, f.id, "森の番人", named...)
	deleted, err := npcavatar.DecideNPCAvatarDelete(
		f.decksBoundary(t), f.mindsetsBoundary(t), f.draftLifecycle(t), ownerState(t, f.id, append(named, renamed...)...),
		npcavatar.NPCAvatarDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt,
	)
	require.NoError(t, err)
	for _, more := range [][]domain.Event{deckEvents, mindsetEvents, publishEvents, retireEvents, named, renamed, deleted} {
		events = append(events, more...)
	}
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range npcavatar.Types().EventTypes {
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
