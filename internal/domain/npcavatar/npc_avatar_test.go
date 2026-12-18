package npcavatar_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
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

// 登録は空の割り当ての準備中で、名前を一緒に名簿へ載せる
func TestDecideNPCAvatarRegister_MakesADraftWithoutAssignmentsUnderTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "ゴリガン")

	require.Equal(t, []domain.Event{
		&npcavatar.NPCAvatarRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID},
		&npcavatar.NPCAvatarNameRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), Name: npcavatartest.Name(t, "ゴリガン"), NPCAvatarID: f.id},
	}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.NPCAvatarDecksSpecTag(f.id), npcavatar.NPCAvatarMindsetsSpecTag(f.id), npcavatar.NPCAvatarLifecycleTag(f.id),
	}, events[0].WriteTags())
	require.Equal(t, npcavatar.StatusDraft, f.status(t, events...))
	require.Empty(t, f.decks(t, events...))
	require.Empty(t, f.mindsets(t, events...))
}

// 発行した ID の NPC のアバターがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideNPCAvatarRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	name := npcavatartest.Name(t, "森の番人")

	_, err := npcavatar.DecideNPCAvatarRegister(
		evolve(t, npcavatar.NPCAvatarRegisterBoundary(f.id, name), f.draft(t)...),
		npcavatar.NPCAvatarRegisterCommand{NPCAvatarID: f.id, Name: name}, changedAt,
	)

	require.ErrorIs(t, err, npcavatar.ErrInvalidNPCAvatarState)
}

// 名前は状態によらずすべての NPC のアバターの中で一意で、正規化した名前で比べる
func TestDecideNPCAvatarRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	name := npcavatartest.Name(t, "ＡＢＣ")

	_, err := npcavatar.DecideNPCAvatarRegister(
		evolve(t, npcavatar.NPCAvatarRegisterBoundary(other.id, name), f.register(t, "abc")...),
		npcavatar.NPCAvatarRegisterCommand{NPCAvatarID: other.id, Name: name}, changedAt,
	)

	require.ErrorIs(t, err, npcavatar.ErrNameAlreadyRegistered)
}

// 外したものと割り当てたものを、外す → 割り当てるの順に 1 回の保存で出す。一覧の順は割り当てた順（残ったもの → 新しいもの）
func TestDecideNPCAvatarSetDecks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2, 3))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1, 2), history...))

	events := f.setDecks(t, f.setDecksCommand(t, 3, 2), history...)

	require.Equal(t, []domain.Event{
		&npcavatar.NPCAvatarDecksUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 1), UnassignedByOperatorID: f.operatorID,
		},
		&npcavatar.NPCAvatarDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 3), AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{npcavatar.NPCAvatarDecksSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, deckIDs(t, 2, 3), f.decks(t, then(history, events)...))
}

// 持ち方は使うデッキと同じ
func TestDecideNPCAvatarSetMindsets_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedMindsets(t, 1, 2, 3))
	history = then(history, f.setMindsets(t, f.setMindsetsCommand(t, 1, 2), history...))

	events := f.setMindsets(t, f.setMindsetsCommand(t, 3), history...)

	require.Equal(t, []domain.Event{
		&npcavatar.NPCAvatarMindsetsUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 1, 2), UnassignedByOperatorID: f.operatorID,
		},
		&npcavatar.NPCAvatarMindsetsAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 3), AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{npcavatar.NPCAvatarMindsetsSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, mindsetIDs(t, 3), f.mindsets(t, then(history, events)...))
}

func TestDecideNPCAvatarSetAssignments_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)
	decksCmd, mindsetsCmd := f.setDecksCommand(t, 1, 1), f.setMindsetsCommand(t, 2, 2)

	_, decksErr := npcavatar.DecideNPCAvatarSetDecks(evolve(t, f.setDecksBoundary(decksCmd), f.draft(t)...), decksCmd, changedAt)
	_, mindsetsErr := npcavatar.DecideNPCAvatarSetMindsets(evolve(t, f.setMindsetsBoundary(mindsetsCmd), f.draft(t)...), mindsetsCmd, changedAt)

	require.ErrorIs(t, decksErr, npcavatar.ErrAssignmentDuplicated)
	require.ErrorIs(t, mindsetsErr, npcavatar.ErrAssignmentDuplicated)
}

// 画面で見た revision を古くしないため
func TestDecideNPCAvatar_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1, 2), history...))
	published := f.published(t)
	tests := map[string]func() []domain.Event{
		"same_empty_decks":    func() []domain.Event { return f.setDecks(t, f.setDecksCommand(t), f.draft(t)...) },
		"reordered_decks":     func() []domain.Event { return f.setDecks(t, f.setDecksCommand(t, 2, 1), history...) },
		"same_empty_mindsets": func() []domain.Event { return f.setMindsets(t, f.setMindsetsCommand(t), f.draft(t)...) },
		"publish_published":   func() []domain.Event { return f.publish(t, published...) },
		"retire_retired":      func() []domain.Event { return f.retire(t, then(published, f.retire(t, published...))...) },
	}
	for name, run := range tests {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, run())
		})
	}
}

// 新しく割り当てるデッキは公開中だけ。無い・削除したものと、準備中・使用不可のものを分けて、割り当てる一覧の順にまとめて返す（2026-12-14 オーナー）
func TestDecideNPCAvatarSetDecks_RejectsNewDecksNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredDecks(t, 1))
	history = then(history, publishedDecks(t, 2, 4))
	history = then(history, retiredDecks(t, 2))
	history = then(history, registeredDecks(t, 5))
	history = then(history, deletedDecks(t, 5))
	cmd := f.setDecksCommand(t, 4, 3, 2, 1, 5)

	_, err := npcavatar.DecideNPCAvatarSetDecks(evolve(t, f.setDecksBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*npcavatar.AssignmentUnavailableError[npcdeck.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, npcavatar.ErrAssignmentUnavailable)
	require.Equal(t, deckIDs(t, 3, 5), unavailable.NotFoundIDs)
	require.Equal(t, deckIDs(t, 2, 1), unavailable.UnavailableIDs)
}

func TestDecideNPCAvatarSetMindsets_RejectsNewMindsetsNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredMindsets(t, 1))
	history = then(history, publishedMindsets(t, 2, 4))
	history = then(history, retiredMindsets(t, 2))
	cmd := f.setMindsetsCommand(t, 4, 3, 2, 1)

	_, err := npcavatar.DecideNPCAvatarSetMindsets(evolve(t, f.setMindsetsBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*npcavatar.AssignmentUnavailableError[npcmindset.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, npcavatar.ErrAssignmentUnavailable)
	require.Equal(t, mindsetIDs(t, 3), unavailable.NotFoundIDs)
	require.Equal(t, mindsetIDs(t, 2, 1), unavailable.UnavailableIDs)
}

// 今の一覧のデッキは、使用不可になっていても残せる（外さずに、ほかのデッキだけを変えられるように）
func TestDecideNPCAvatarSetDecks_KeepsDecksAlreadyAssignedAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1), history...))
	history = then(history, retiredDecks(t, 1))

	events := f.setDecks(t, f.setDecksCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarDecksAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 2), AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideNPCAvatarSetMindsets_KeepsMindsetsAlreadyAssignedAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedMindsets(t, 1, 2))
	history = then(history, f.setMindsets(t, f.setMindsetsCommand(t, 1), history...))
	history = then(history, retiredMindsets(t, 1))

	events := f.setMindsets(t, f.setMindsetsCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarMindsetsAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 2), AssignedByOperatorID: f.operatorID,
	}}, events)
}

// 割り当てるデッキのライフサイクルのタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書く版には入れない。
// 画面の revision と比べる位置も、NPC のアバターのデッキの割り当てのイベントだけ（デッキの公開・使用不可で、画面が見た NPC のアバターを古くしない）
func TestNPCAvatarSetDecksBoundary_ReadsTheDeckLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1))
	b := f.setDecksBoundary(f.setDecksCommand(t, 1))

	loaded := load(b, history...)

	require.Equal(t, domain.Versions{npcdeck.NPCDeckLifecycleTag(npcdecktest.ID(t, 1)): 2}, b.Condition(loaded).Read)
	require.NotContains(t, b.Condition(loaded).Write, npcdeck.NPCDeckLifecycleTag(npcdecktest.ID(t, 1)))
	require.Equal(t, int64(1), b.Condition(loaded).Write[npcavatar.NPCAvatarDecksSpecTag(f.id)])
	require.Equal(t, int64(1), b.Position(loaded))
}

func TestNPCAvatarSetMindsetsBoundary_ReadsTheMindsetLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedMindsets(t, 1))
	b := f.setMindsetsBoundary(f.setMindsetsCommand(t, 1))

	loaded := load(b, history...)

	require.Equal(t, domain.Versions{npcmindset.NPCMindsetLifecycleTag(npcmindsettest.ID(t, 1)): 2}, b.Condition(loaded).Read)
	require.NotContains(t, b.Condition(loaded).Write, npcmindset.NPCMindsetLifecycleTag(npcmindsettest.ID(t, 1)))
	require.Equal(t, int64(1), b.Condition(loaded).Write[npcavatar.NPCAvatarMindsetsSpecTag(f.id)])
	require.Equal(t, int64(1), b.Position(loaded))
}

// 状態を書き換えないよう、イベント・コマンドが持つ一覧と状態の一覧は別にする
func TestEvolveNPCAvatarSetDecks_DoesNotShareTheListWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2))
	cmd := f.setDecksCommand(t, 1, 2)
	events := f.setDecks(t, cmd, history...)
	decks := f.decks(t, then(history, events)...)

	cmd.NPCDeckIDs[0] = npcdecktest.ID(t, 9)
	assigned, ok := events[0].(*npcavatar.NPCAvatarDecksAssignedEvent)
	require.True(t, ok)
	assigned.NPCDeckIDs[1] = npcdecktest.ID(t, 8)

	require.Equal(t, deckIDs(t, 1, 2), decks)
}

// 公開に満たす条件は持たない（割り当てが無くても公開できる。core#226 の決定 H）
func TestDecideNPCAvatarPublish_PublishesWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{
		&npcavatar.NPCAvatarPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, PublishedByOperatorID: f.operatorID},
	}, events)
	require.Equal(t, []domain.Tag{npcavatar.NPCAvatarLifecycleTag(f.id)}, events[0].WriteTags())
}

func TestDecideNPCAvatarStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	republished := then(retired, f.publish(t, retired...))

	require.Equal(t, npcavatar.StatusPublished, f.status(t, published...))
	require.Equal(t, []domain.Event{
		&npcavatar.NPCAvatarRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, RetiredByOperatorID: f.operatorID},
	}, retiredEvents)
	require.Equal(t, npcavatar.StatusRetired, f.status(t, retired...))
	require.Equal(t, npcavatar.StatusPublished, f.status(t, republished...))
}

func TestDecideNPCAvatarRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := npcavatar.DecideNPCAvatarRetire(
		evolve(t, npcavatar.NPCAvatarRetireBoundary(f.id), f.draft(t)...), npcavatar.NPCAvatarRetireCommand{NPCAvatarID: f.id}, changedAt,
	)

	require.ErrorIs(t, err, npcavatar.ErrInvalidStatusTransition)
}

// 登録していない・削除した NPC のアバターは、どの境界でも見つからない
func TestEvolveNPCAvatar_RejectsNPCAvatarNotRegisteredOrDeleted(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	deleted := then(draft, f.delete(t, draft...))
	name := npcavatartest.Name(t, "森の番人")
	setDecks := npcavatar.NPCAvatarSetDecksBoundary(f.id, nil)
	setMindsets := npcavatar.NPCAvatarSetMindsetsBoundary(f.id, nil)
	publish := npcavatar.NPCAvatarPublishBoundary(f.id)
	retire := npcavatar.NPCAvatarRetireBoundary(f.id)
	rename := npcavatar.NPCAvatarRenameBoundary(f.id, name)
	deleteBoundary := npcavatar.NPCAvatarDeleteBoundary(f.id)

	for _, history := range [][]domain.Event{nil, deleted} {
		_, setDecksErr := setDecks.Evolve(load(setDecks, history...))
		_, setMindsetsErr := setMindsets.Evolve(load(setMindsets, history...))
		_, publishErr := publish.Evolve(load(publish, history...))
		_, retireErr := retire.Evolve(load(retire, history...))
		_, renameErr := rename.Evolve(load(rename, history...))
		_, deleteErr := deleteBoundary.Evolve(load(deleteBoundary, history...))

		require.ErrorIs(t, setDecksErr, npcavatar.ErrNPCAvatarNotFound)
		require.ErrorIs(t, setMindsetsErr, npcavatar.ErrNPCAvatarNotFound)
		require.ErrorIs(t, publishErr, npcavatar.ErrNPCAvatarNotFound)
		require.ErrorIs(t, retireErr, npcavatar.ErrNPCAvatarNotFound)
		require.ErrorIs(t, renameErr, npcavatar.ErrNPCAvatarNotFound)
		require.ErrorIs(t, deleteErr, npcavatar.ErrNPCAvatarNotFound)
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolveNPCAvatar_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1))
	history = then(history, publishedMindsets(t, 2))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1), history...))
	history = then(history, f.setMindsets(t, f.setMindsetsCommand(t, 2), history...))
	history = then(history, f.publish(t, history...))

	decks, decksErr := npcavatar.EvolveNPCAvatarSetDecks(f.id, nil, recordedEvents(history...))
	mindsets, mindsetsErr := npcavatar.EvolveNPCAvatarSetMindsets(f.id, nil, recordedEvents(history...))
	status, statusErr := npcavatar.EvolveNPCAvatarPublish(f.id, recordedEvents(history...))

	require.NoError(t, errors.Join(decksErr, mindsetsErr, statusErr))
	require.Equal(t, deckIDs(t, 1), decks.NPCDeckIDs)
	require.Equal(t, mindsetIDs(t, 2), mindsets.NPCMindsetIDs)
	require.Equal(t, npcavatar.StatusPublished, status.Status)
}

// 削除は、使うデッキ・使う思考パターン・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。名前を手放し、ほかの NPC のアバターが使える
func TestDecideNPCAvatarDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, Name: npcavatartest.Name(t, "ゴリガン"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.NPCAvatarDecksSpecTag(f.id), npcavatar.NPCAvatarMindsetsSpecTag(f.id), npcavatar.NPCAvatarLifecycleTag(f.id),
		npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "ゴリガン")), npcavatar.NPCAvatarNameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "ゴリガン", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかの NPC のアバターが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む
func TestNPCAvatarDeleteBoundary_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := other.register(t, "ゴリガン")
	history = then(history, f.register(t, "森の番人", history...))
	history = then(history, other.rename(t, "炎の剣士", history...))
	history = then(history, f.rename(t, "ゴリガン", history...))
	b := npcavatar.NPCAvatarDeleteBoundary(f.id)

	loaded := load(b, history...)

	require.Equal(t, npcavatartest.Name(t, "ゴリガン"), evolve(t, b, history...).Name)
	require.Equal(t, int64(3), b.Condition(loaded).Write[npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "ゴリガン"))])
	require.Equal(t, int64(6), b.Position(loaded))
}

// 公開したものはスターターセット等から使われうるため、準備中だけ消せる
func TestDecideNPCAvatarDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	tests := map[string][]domain.Event{
		"published": published,
		"retired":   then(published, f.retire(t, published...)),
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcavatar.DecideNPCAvatarDelete(
				evolve(t, npcavatar.NPCAvatarDeleteBoundary(f.id), history...), npcavatar.NPCAvatarDeleteCommand{NPCAvatarID: f.id}, changedAt,
			)

			require.ErrorIs(t, err, npcavatar.ErrNotDraft)
		})
	}
}

func TestNPCAvatarNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, " fire 剣士 ")), npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "Ｆire 剣士")))
}

// 名前を変えると、前の名前は手放され、ほかの NPC のアバターが使える
func TestDecideNPCAvatarRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "森の番人", history...)

	require.Equal(t, []domain.Event{&npcavatar.NPCAvatarNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcavatartest.Name(t, "ゴリガン"), Name: npcavatartest.Name(t, "森の番人"),
		NPCAvatarID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "ゴリガン")), npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, "森の番人")),
		npcavatar.NPCAvatarNameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "ゴリガン", then(history, events)...)
}

func TestDecideNPCAvatarRename_RejectsNameUsedByAnotherNPCAvatar(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 51).register(t, "森の番人", history...))
	name := npcavatartest.Name(t, "森の番人")

	_, err := npcavatar.DecideNPCAvatarRename(
		evolve(t, npcavatar.NPCAvatarRenameBoundary(f.id, name), history...),
		npcavatar.NPCAvatarRenameCommand{NPCAvatarID: f.id, Name: name}, changedAt,
	)

	require.ErrorIs(t, err, npcavatar.ErrNameAlreadyRegistered)
}

func TestDecideNPCAvatarRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "ゴリガン", f.draft(t)...)

	require.Empty(t, events)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestNPCAvatarEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	published := f.published(t)
	withDecks := then(draft, publishedDecks(t, 1, 2))
	withMindsets := then(draft, publishedMindsets(t, 1, 2))
	assignedDecks := then(withDecks, f.setDecks(t, f.setDecksCommand(t, 1), withDecks...))
	assignedMindsets := then(withMindsets, f.setMindsets(t, f.setMindsetsCommand(t, 1), withMindsets...))
	events := slices.Concat(
		draft,
		f.setDecks(t, f.setDecksCommand(t, 1), withDecks...),
		f.setDecks(t, f.setDecksCommand(t, 2), assignedDecks...),
		f.setMindsets(t, f.setMindsetsCommand(t, 1), withMindsets...),
		f.setMindsets(t, f.setMindsetsCommand(t, 2), assignedMindsets...),
		f.publish(t, draft...),
		f.retire(t, published...),
		f.rename(t, "森の番人", draft...),
		f.delete(t, draft...),
	)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range npcavatar.Types().EventTypes {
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
