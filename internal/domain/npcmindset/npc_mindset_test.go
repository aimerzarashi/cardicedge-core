package npcmindset_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := npcmindset.NewName("  育成型  ")
	require.NoError(t, err)
	require.Equal(t, "育成型", name.String())

	_, err = npcmindset.NewName(strings.Repeat("あ", npcmindset.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: npcmindset.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", npcmindset.MaxNameLength+1), want: npcmindset.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcmindset.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        npcmindset.Status
		retire      bool
		want        npcmindset.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: npcmindset.StatusDraft, want: npcmindset.StatusPublished, wantChanged: true},
		"publish_retired":   {from: npcmindset.StatusRetired, want: npcmindset.StatusPublished, wantChanged: true},
		"publish_published": {from: npcmindset.StatusPublished, want: npcmindset.StatusPublished},
		"retire_published":  {from: npcmindset.StatusPublished, retire: true, want: npcmindset.StatusRetired, wantChanged: true},
		"retire_retired":    {from: npcmindset.StatusRetired, retire: true, want: npcmindset.StatusRetired},
		"retire_draft":      {from: npcmindset.StatusDraft, retire: true, want: npcmindset.StatusDraft, wantErr: npcmindset.ErrInvalidStatusTransition},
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
	_, err := npcmindset.NewStatus("archived")

	require.ErrorIs(t, err, npcmindset.ErrStatusUnknown)
}

func TestNewWeight_AcceptsZeroToOneHundredOnly(t *testing.T) {
	tests := map[string]struct {
		value int
		want  error
	}{
		"negative":         {value: -1, want: npcmindset.ErrWeightOutOfRange},
		"zero":             {value: 0},
		"one":              {value: 1},
		"upper_limit":      {value: 100},
		"over_upper_limit": {value: 101, want: npcmindset.ErrWeightOutOfRange},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			weight, err := npcmindset.NewWeight(tt.value)

			require.ErrorIs(t, err, tt.want)
			if tt.want == nil {
				require.Equal(t, tt.value, weight.Int())
			}
		})
	}
}

func TestNewCriterion_AcceptsEveryCriterionAndRejectsAnUnknownValue(t *testing.T) {
	for _, criterion := range npcmindset.Criteria() {
		t.Run(string(criterion), func(t *testing.T) {
			made, err := npcmindset.NewCriterion(string(criterion))

			require.NoError(t, err)
			require.Equal(t, criterion, made)
		})
	}

	_, err := npcmindset.NewCriterion("unknown")
	require.ErrorIs(t, err, npcmindset.ErrCriterionUnknown)
}

func TestDefaultWeights_HaveEveryActionAndCriterionWithOne(t *testing.T) {
	actions := npcmindset.DefaultActionWeights()
	criteria := npcmindset.DefaultCriterionWeights()

	require.Len(t, actions, len(matchaction.Actions()))
	for _, action := range matchaction.Actions() {
		require.Equal(t, 1, actions[action].Int())
	}
	require.Len(t, criteria, len(npcmindset.Criteria()))
	for _, criterion := range npcmindset.Criteria() {
		require.Equal(t, 1, criteria[criterion].Int())
	}
}

// 登録のイベントは既定の重みを明示して持ち、3 つの面のタグを書く
func TestDecideNPCMindsetRegister_MakesADraftWithTheDefaultWeightsAndTheName(t *testing.T) {
	f := newFixture(t)

	events := f.draft(t)

	require.Equal(t, []domain.Event{
		&npcmindset.NPCMindsetRegisteredEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, PublicID: publicID,
			ActionWeights: npcmindset.DefaultActionWeights(), CriterionWeights: npcmindset.DefaultCriterionWeights(), RegisteredByOperatorID: f.operatorID,
		},
		&npcmindset.NPCMindsetNameRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), Name: npcmindsettest.Name(t, "バランス"), NPCMindsetID: f.id},
	}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.NPCMindsetActionWeightsSpecTag(f.id), npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id), npcmindset.NPCMindsetLifecycleTag(f.id),
	}, events[0].WriteTags())
	require.Equal(t, npcmindset.DefaultActionWeights(), f.actionWeights(t, events...))
	require.Equal(t, npcmindset.DefaultCriterionWeights(), f.criterionWeights(t, events...))
	require.Equal(t, npcmindset.StatusDraft, f.status(t, events...))
}

// 発行した ID の思考パターンがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideNPCMindsetRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	name := npcmindsettest.Name(t, "侵略型")

	_, err := npcmindset.DecideNPCMindsetRegister(evolve(t, npcmindset.NPCMindsetRegisterBoundary(f.id, name), f.draft(t)...), f.registerCommand(name), changedAt)

	require.ErrorIs(t, err, npcmindset.ErrInvalidNPCMindsetState)
}

// 名前は状態によらずすべての思考パターンの中で一意で、正規化した名前で比べる
func TestDecideNPCMindsetRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 41)
	name := npcmindsettest.Name(t, "ＡＢＣ")

	_, err := npcmindset.DecideNPCMindsetRegister(
		evolve(t, npcmindset.NPCMindsetRegisterBoundary(other.id, name), f.register(t, "abc")...), other.registerCommand(name), changedAt,
	)

	require.ErrorIs(t, err, npcmindset.ErrNameAlreadyRegistered)
}

// 既定の重みを後から変えても、過去の登録のイベントから作る状態が変わらないことを、登録のイベントの値で確かめる
func TestEvolveNPCMindsetSetWeights_KeepTheRegisteredWeights(t *testing.T) {
	f := newFixture(t)
	event := &npcmindset.NPCMindsetRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), NPCMindsetID: f.id, PublicID: publicID,
		ActionWeights: aggressiveActionWeights(t), CriterionWeights: aggressiveCriterionWeights(t), RegisteredByOperatorID: f.operatorID,
	}

	require.Equal(t, aggressiveActionWeights(t), f.actionWeights(t, event))
	require.Equal(t, aggressiveCriterionWeights(t), f.criterionWeights(t, event))
}

func TestDecideNPCMindsetSetActionWeights_ReplacesAllWeights(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	weights := aggressiveActionWeights(t)

	events := f.setActionWeights(t, weights, history...)

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetActionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, ActionWeights: weights, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.NPCMindsetActionWeightsSpecTag(f.id)}, events[0].WriteTags())
	require.Equal(t, weights, f.actionWeights(t, then(history, events)...))
}

func TestDecideNPCMindsetSetCriterionWeights_ReplacesAllWeights(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	weights := aggressiveCriterionWeights(t)

	events := f.setCriterionWeights(t, weights, history...)

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetCriterionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, CriterionWeights: weights, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id)}, events[0].WriteTags())
	require.Equal(t, weights, f.criterionWeights(t, then(history, events)...))
}

// 画面で見た revision を古くしないため
func TestDecideNPCMindset_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	changed := then(draft, f.setActionWeights(t, aggressiveActionWeights(t), draft...))
	published := f.published(t)
	retired := then(published, f.retire(t, published...))
	tests := map[string][]domain.Event{
		"same_action_weights":              f.setActionWeights(t, npcmindset.DefaultActionWeights(), draft...),
		"same_action_weights_after_change": f.setActionWeights(t, aggressiveActionWeights(t), changed...),
		"same_criterion_weights":           f.setCriterionWeights(t, npcmindset.DefaultCriterionWeights(), draft...),
		"publish_published":                f.publish(t, published...),
		"retire_retired":                   f.retire(t, retired...),
	}
	for name, events := range tests {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, events)
		})
	}
}

func TestDecideNPCMindsetSetActionWeights_RejectsWeightsThatDoNotMatchTheActions(t *testing.T) {
	f := newFixture(t)
	state := evolve(t, npcmindset.NPCMindsetSetActionWeightsBoundary(f.id), f.draft(t)...)
	missing := npcmindset.DefaultActionWeights()
	delete(missing, matchaction.ActionEndTurn)
	extra := npcmindset.DefaultActionWeights()
	extra[unknownAction(t)] = npcmindsettest.Weight(t, 1)
	replaced := npcmindset.DefaultActionWeights()
	delete(replaced, matchaction.ActionEndTurn)
	replaced[unknownAction(t)] = npcmindsettest.Weight(t, 1)
	tests := map[string]npcmindset.ActionWeights{
		"empty":                         npcmindsettest.ActionWeights(t, nil),
		"nil":                           nil,
		"missing_action":                missing,
		"unknown_action":                extra,
		"unknown_action_instead_of_one": replaced,
	}
	for name, weights := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcmindset.DecideNPCMindsetSetActionWeights(
				state, npcmindset.NPCMindsetSetActionWeightsCommand{NPCMindsetID: f.id, ActionWeights: weights}, changedAt,
			)

			require.ErrorIs(t, err, npcmindset.ErrActionWeightsMismatch)
		})
	}
}

func TestDecideNPCMindsetSetCriterionWeights_RejectsWeightsThatDoNotMatchTheCriteria(t *testing.T) {
	f := newFixture(t)
	state := evolve(t, npcmindset.NPCMindsetSetCriterionWeightsBoundary(f.id), f.draft(t)...)
	missing := npcmindset.DefaultCriterionWeights()
	delete(missing, npcmindset.CriterionRivalTotalMagic)
	extra := npcmindset.DefaultCriterionWeights()
	extra[unknownCriterion(t)] = npcmindsettest.Weight(t, 1)
	replaced := npcmindset.DefaultCriterionWeights()
	delete(replaced, npcmindset.CriterionRivalTotalMagic)
	replaced[unknownCriterion(t)] = npcmindsettest.Weight(t, 1)
	tests := map[string]npcmindset.CriterionWeights{
		"empty":                            npcmindsettest.CriterionWeights(t, nil),
		"nil":                              nil,
		"missing_criterion":                missing,
		"unknown_criterion":                extra,
		"unknown_criterion_instead_of_one": replaced,
	}
	for name, weights := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcmindset.DecideNPCMindsetSetCriterionWeights(
				state, npcmindset.NPCMindsetSetCriterionWeightsCommand{NPCMindsetID: f.id, CriterionWeights: weights}, changedAt,
			)

			require.ErrorIs(t, err, npcmindset.ErrCriterionWeightsMismatch)
		})
	}
}

// 状態を書き換えないよう、イベント・コマンドが持つ重みの map と状態の map は別にする
func TestNPCMindsetWeights_AreNotSharedWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	weights := aggressiveActionWeights(t)

	events := f.setActionWeights(t, weights, history...)
	after := f.actionWeights(t, then(history, events)...)
	weights[matchaction.ActionEndTurn] = npcmindsettest.Weight(t, 77)
	changed, ok := events[0].(*npcmindset.NPCMindsetActionWeightsChangedEvent)
	require.True(t, ok)
	changed.ActionWeights[matchaction.ActionRollDice] = npcmindsettest.Weight(t, 55)

	require.Equal(t, aggressiveActionWeights(t), after)
	require.Equal(t, npcmindset.DefaultActionWeights(), f.actionWeights(t, history...))
}

// 公開に満たす条件は無い
func TestDecideNPCMindsetPublish_PublishesTheDraft(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetPublishedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, PublishedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.NPCMindsetLifecycleTag(f.id)}, events[0].WriteTags())
}

func TestDecideNPCMindsetStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	republishedEvents := f.publish(t, retired...)

	require.Equal(t, npcmindset.StatusPublished, f.status(t, published...))
	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetRetiredEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, RetiredByOperatorID: f.operatorID,
	}}, retiredEvents)
	require.Equal(t, npcmindset.StatusRetired, f.status(t, retired...))
	require.Len(t, republishedEvents, 1)
	require.Equal(t, npcmindset.StatusPublished, f.status(t, then(retired, republishedEvents)...))
}

func TestDecideNPCMindsetRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := npcmindset.DecideNPCMindsetRetire(
		evolve(t, npcmindset.NPCMindsetRetireBoundary(f.id), f.draft(t)...), npcmindset.NPCMindsetRetireCommand{NPCMindsetID: f.id}, changedAt,
	)

	require.ErrorIs(t, err, npcmindset.ErrInvalidStatusTransition)
}

// 削除は、2 つの重み・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。名前を手放し、ほかの思考パターンが使える
func TestDecideNPCMindsetDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, Name: npcmindsettest.Name(t, "バランス"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.NPCMindsetActionWeightsSpecTag(f.id), npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id), npcmindset.NPCMindsetLifecycleTag(f.id),
		npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "バランス")), npcmindset.NPCMindsetNameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 41).register(t, "バランス", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかの思考パターンが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む
func TestNPCMindsetDeleteBoundary_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 41)
	history := other.register(t, "バランス")
	history = then(history, f.register(t, "侵略型", history...))
	history = then(history, other.rename(t, "育成型", history...))
	history = then(history, f.rename(t, "バランス", history...))
	b := npcmindset.NPCMindsetDeleteBoundary(f.id)

	loaded := load(b, history...)

	require.Equal(t, npcmindsettest.Name(t, "バランス"), evolve(t, b, history...).Name)
	require.Equal(t, int64(3), b.Condition(loaded).Write[npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "バランス"))])
	require.Equal(t, int64(6), b.Position(loaded))
}

// 公開したものは NPC のアバターから使われうるため、準備中だけ消せる
func TestDecideNPCMindsetDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	tests := map[string][]domain.Event{
		"published": published,
		"retired":   then(published, f.retire(t, published...)),
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcmindset.DecideNPCMindsetDelete(
				evolve(t, npcmindset.NPCMindsetDeleteBoundary(f.id), history...), npcmindset.NPCMindsetDeleteCommand{NPCMindsetID: f.id}, changedAt,
			)

			require.ErrorIs(t, err, npcmindset.ErrNotDraft)
		})
	}
}

func TestEvolveNPCMindset_RejectsNPCMindsetNotRegisteredOrDeleted(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	deleted := then(draft, f.delete(t, draft...))
	name := npcmindsettest.Name(t, "侵略型")

	for _, history := range [][]domain.Event{nil, deleted} {
		_, setActionWeights := npcmindset.NPCMindsetSetActionWeightsBoundary(f.id).Evolve(load(npcmindset.NPCMindsetSetActionWeightsBoundary(f.id), history...))
		_, setCriterionWeights := npcmindset.NPCMindsetSetCriterionWeightsBoundary(f.id).Evolve(load(npcmindset.NPCMindsetSetCriterionWeightsBoundary(f.id), history...))
		_, publish := npcmindset.NPCMindsetPublishBoundary(f.id).Evolve(load(npcmindset.NPCMindsetPublishBoundary(f.id), history...))
		_, retire := npcmindset.NPCMindsetRetireBoundary(f.id).Evolve(load(npcmindset.NPCMindsetRetireBoundary(f.id), history...))
		_, rename := npcmindset.NPCMindsetRenameBoundary(f.id, name).Evolve(load(npcmindset.NPCMindsetRenameBoundary(f.id, name), history...))
		_, deleteErr := npcmindset.NPCMindsetDeleteBoundary(f.id).Evolve(load(npcmindset.NPCMindsetDeleteBoundary(f.id), history...))

		require.ErrorIs(t, setActionWeights, npcmindset.ErrNPCMindsetNotFound)
		require.ErrorIs(t, setCriterionWeights, npcmindset.ErrNPCMindsetNotFound)
		require.ErrorIs(t, publish, npcmindset.ErrNPCMindsetNotFound)
		require.ErrorIs(t, retire, npcmindset.ErrNPCMindsetNotFound)
		require.ErrorIs(t, rename, npcmindset.ErrNPCMindsetNotFound)
		require.ErrorIs(t, deleteErr, npcmindset.ErrNPCMindsetNotFound)
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、その境界のタグを持つイベントだけを当てる
func TestEvolveNPCMindset_AppliesOnlyEventsWithTheTagOfTheBoundary(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.setActionWeights(t, aggressiveActionWeights(t), history...))
	history = then(history, f.setCriterionWeights(t, aggressiveCriterionWeights(t), history...))
	history = then(history, f.publish(t, history...))
	recorded := recordedEvents(history...)

	actionWeights, actionErr := npcmindset.EvolveNPCMindsetSetActionWeights(f.id, recorded)
	criterionWeights, criterionErr := npcmindset.EvolveNPCMindsetSetCriterionWeights(f.id, recorded)
	status, statusErr := npcmindset.EvolveNPCMindsetPublish(f.id, recorded)

	require.NoError(t, actionErr)
	require.NoError(t, criterionErr)
	require.NoError(t, statusErr)
	require.Equal(t, aggressiveActionWeights(t), actionWeights.ActionWeights)
	require.Equal(t, aggressiveCriterionWeights(t), criterionWeights.CriterionWeights)
	require.Equal(t, npcmindset.StatusPublished, status.Status)
}

func TestEvolveNPCMindsetLifecycleStatus_ReportsWhetherTheNPCMindsetExists(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	draft := f.draft(t)
	deleted := then(draft, f.delete(t, draft...))

	status, exists, err := npcmindset.EvolveNPCMindsetLifecycleStatus(f.id, recordedEvents(published...))
	_, deletedExists, deletedErr := npcmindset.EvolveNPCMindsetLifecycleStatus(f.id, recordedEvents(deleted...))
	_, unregisteredExists, unregisteredErr := npcmindset.EvolveNPCMindsetLifecycleStatus(f.id, nil)

	require.NoError(t, err)
	require.True(t, exists)
	require.Equal(t, npcmindset.StatusPublished, status)
	require.NoError(t, deletedErr)
	require.False(t, deletedExists)
	require.NoError(t, unregisteredErr)
	require.False(t, unregisteredExists)
}

func TestNPCMindsetNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, " fire 型 ")), npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "Ｆire 型")))
}

// 名前を変えると、前の名前は手放され、ほかの思考パターンが使える
func TestDecideNPCMindsetRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "侵略型", history...)

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcmindsettest.Name(t, "バランス"), Name: npcmindsettest.Name(t, "侵略型"),
		NPCMindsetID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "バランス")), npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "侵略型")),
		npcmindset.NPCMindsetNameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 41).register(t, "バランス", then(history, events)...)
}

func TestDecideNPCMindsetRename_RejectsNameUsedByAnotherNPCMindset(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 41).register(t, "侵略型", history...))
	name := npcmindsettest.Name(t, "侵略型")

	_, err := npcmindset.DecideNPCMindsetRename(
		evolve(t, npcmindset.NPCMindsetRenameBoundary(f.id, name), history...), npcmindset.NPCMindsetRenameCommand{NPCMindsetID: f.id, Name: name}, changedAt,
	)

	require.ErrorIs(t, err, npcmindset.ErrNameAlreadyRegistered)
}

func TestDecideNPCMindsetRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "バランス", f.draft(t)...)

	require.Empty(t, events)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestNPCMindsetEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	published := f.published(t)
	events := slices.Clone(draft)
	events = append(events, f.setActionWeights(t, aggressiveActionWeights(t), draft...)...)
	events = append(events, f.setCriterionWeights(t, aggressiveCriterionWeights(t), draft...)...)
	events = append(events, f.publish(t, draft...)...)
	events = append(events, f.retire(t, published...)...)
	events = append(events, f.rename(t, "侵略型", draft...)...)
	events = append(events, f.delete(t, draft...)...)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range npcmindset.Types().EventTypes {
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
