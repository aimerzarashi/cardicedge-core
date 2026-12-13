package npcmindset_test

import (
	"errors"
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

// 登録のイベントは既定の重みを明示して持ち、3 つの境界のタグを書く
func TestDecideNPCMindsetRegister_MakesADraftWithTheDefaultWeights(t *testing.T) {
	f := newFixture(t)

	events := f.registerEvents(t)

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), NPCMindsetID: f.id, PublicID: publicID,
		ActionWeights: npcmindset.DefaultActionWeights(), CriterionWeights: npcmindset.DefaultCriterionWeights(), RegisteredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.NPCMindsetActionWeightsSpecTag(f.id), npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id), npcmindset.NPCMindsetLifecycleTag(f.id),
	}, events[0].Tags())
	actionVersions := domain.Versions{npcmindset.NPCMindsetActionWeightsSpecTag(f.id): 1}
	criterionVersions := domain.Versions{npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id): 1}
	lifecycleVersions := domain.Versions{npcmindset.NPCMindsetLifecycleTag(f.id): 1}
	require.Equal(t, npcmindset.NPCMindsetActionWeights{
		ID: f.id, PublicID: publicID, ActionWeights: npcmindset.DefaultActionWeights(), Versions: actionVersions, Position: 1,
	}, f.actionWeightsBoundary(t))
	require.Equal(t, npcmindset.NPCMindsetCriterionWeights{
		ID: f.id, CriterionWeights: npcmindset.DefaultCriterionWeights(), Versions: criterionVersions, Position: 1,
	}, f.criterionWeightsBoundary(t))
	require.Equal(t, npcmindset.NPCMindsetLifecycle{ID: f.id, Status: npcmindset.StatusDraft, Versions: lifecycleVersions, Position: 1}, f.draftLifecycle(t))
}

func TestDecideNPCMindsetRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)

	_, err := npcmindset.DecideNPCMindsetRegister(f.actionWeightsBoundary(t), npcmindset.NPCMindsetRegisterCommand{PublicID: publicID}, changedAt)

	require.ErrorIs(t, err, npcmindset.ErrInvalidNPCMindsetState)
}

// 既定の重みを後から変えても、過去の登録のイベントから作る状態が変わらないことを、登録のイベントの値で確かめる
func TestEvolveNPCMindsetActionWeights_KeepsTheRegisteredWeights(t *testing.T) {
	f := newFixture(t)
	event := &npcmindset.NPCMindsetRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), NPCMindsetID: f.id, PublicID: publicID,
		ActionWeights: aggressiveActionWeights(t), CriterionWeights: aggressiveCriterionWeights(t), RegisteredByOperatorID: f.operatorID,
	}
	recorded := recordedEvents(domain.Versions{}, 1, event)

	actionWeights, actionErr := npcmindset.EvolveNPCMindsetActionWeights(npcmindset.NPCMindsetActionWeightsInitialState(f.id), recorded)
	criterionWeights, criterionErr := npcmindset.EvolveNPCMindsetCriterionWeights(npcmindset.NPCMindsetCriterionWeightsInitialState(f.id), recorded)

	require.NoError(t, errors.Join(actionErr, criterionErr))
	require.Equal(t, aggressiveActionWeights(t), actionWeightsOf(t, actionWeights))
	require.Equal(t, aggressiveCriterionWeights(t), criterionWeightsOf(t, criterionWeights))
}

func TestDecideNPCMindsetSetActionWeights_ReplacesAllWeights(t *testing.T) {
	f := newFixture(t)
	weights := aggressiveActionWeights(t)

	state, events := apply(t, f.actionWeightsBoundary(t), npcmindset.DecideNPCMindsetSetActionWeights, f.setActionWeightsCommand(weights))

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetActionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, ActionWeights: weights, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.NPCMindsetActionWeightsSpecTag(f.id)}, events[0].Tags())
	require.Equal(t, weights, actionWeightsOf(t, state))
}

func TestDecideNPCMindsetSetCriterionWeights_ReplacesAllWeights(t *testing.T) {
	f := newFixture(t)
	weights := aggressiveCriterionWeights(t)

	state, events := apply(t, f.criterionWeightsBoundary(t), npcmindset.DecideNPCMindsetSetCriterionWeights, f.setCriterionWeightsCommand(weights))

	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetCriterionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, CriterionWeights: weights, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id)}, events[0].Tags())
	require.Equal(t, weights, criterionWeightsOf(t, state))
}

// 画面で見た revision を古くしないため
func TestDecideNPCMindset_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	changed, _ := apply(t, f.actionWeightsBoundary(t), npcmindset.DecideNPCMindsetSetActionWeights, f.setActionWeightsCommand(aggressiveActionWeights(t)))
	tests := map[string]func() ([]domain.Event, error){
		"same_action_weights": func() ([]domain.Event, error) {
			return npcmindset.DecideNPCMindsetSetActionWeights(f.actionWeightsBoundary(t), f.setActionWeightsCommand(npcmindset.DefaultActionWeights()), changedAt)
		},
		"same_action_weights_after_change": func() ([]domain.Event, error) {
			return npcmindset.DecideNPCMindsetSetActionWeights(changed, f.setActionWeightsCommand(aggressiveActionWeights(t)), changedAt)
		},
		"same_criterion_weights": func() ([]domain.Event, error) {
			return npcmindset.DecideNPCMindsetSetCriterionWeights(f.criterionWeightsBoundary(t), f.setCriterionWeightsCommand(npcmindset.DefaultCriterionWeights()), changedAt)
		},
		"publish_published": func() ([]domain.Event, error) {
			return npcmindset.DecideNPCMindsetPublish(f.publishedLifecycle(t), npcmindset.NPCMindsetPublishCommand{}, changedAt)
		},
		"retire_retired": func() ([]domain.Event, error) {
			return npcmindset.DecideNPCMindsetRetire(f.retiredLifecycle(t), npcmindset.NPCMindsetRetireCommand{}, changedAt)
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

func TestDecideNPCMindsetSetActionWeights_RejectsWeightsThatDoNotMatchTheActions(t *testing.T) {
	f := newFixture(t)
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
			_, err := npcmindset.DecideNPCMindsetSetActionWeights(f.actionWeightsBoundary(t), f.setActionWeightsCommand(weights), changedAt)

			require.ErrorIs(t, err, npcmindset.ErrActionWeightsMismatch)
		})
	}
}

func TestDecideNPCMindsetSetCriterionWeights_RejectsWeightsThatDoNotMatchTheCriteria(t *testing.T) {
	f := newFixture(t)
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
			_, err := npcmindset.DecideNPCMindsetSetCriterionWeights(f.criterionWeightsBoundary(t), f.setCriterionWeightsCommand(weights), changedAt)

			require.ErrorIs(t, err, npcmindset.ErrCriterionWeightsMismatch)
		})
	}
}

// 状態を書き換えないよう、イベント・コマンドが持つ重みの map と状態の map は別にする
func TestNPCMindsetWeights_AreNotSharedWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	before := f.actionWeightsBoundary(t)
	weights := aggressiveActionWeights(t)

	after, events := apply(t, before, npcmindset.DecideNPCMindsetSetActionWeights, f.setActionWeightsCommand(weights))
	weights[matchaction.ActionEndTurn] = npcmindsettest.Weight(t, 77)
	changed, ok := events[0].(*npcmindset.NPCMindsetActionWeightsChangedEvent)
	require.True(t, ok)
	changed.ActionWeights[matchaction.ActionRollDice] = npcmindsettest.Weight(t, 55)

	require.Equal(t, npcmindset.DefaultActionWeights(), actionWeightsOf(t, before))
	require.Equal(t, aggressiveActionWeights(t), actionWeightsOf(t, after))
}

// 公開に満たす条件は無い
func TestDecideNPCMindsetPublish_PublishesTheDraft(t *testing.T) {
	f := newFixture(t)

	events, err := npcmindset.DecideNPCMindsetPublish(f.draftLifecycle(t), npcmindset.NPCMindsetPublishCommand{PublishedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{npcmindset.NPCMindsetLifecycleTag(f.id)}, events[0].Tags())
}

func TestDecideNPCMindsetStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published := f.publishedLifecycle(t)

	retired, retiredEvents := apply(t, published, npcmindset.DecideNPCMindsetRetire, npcmindset.NPCMindsetRetireCommand{RetiredByOperatorID: f.operatorID})
	republished, republishedEvents := apply(t, retired, npcmindset.DecideNPCMindsetPublish, npcmindset.NPCMindsetPublishCommand{PublishedByOperatorID: f.operatorID})

	require.Equal(t, npcmindset.StatusPublished, statusOf(t, published))
	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, npcmindset.StatusRetired, statusOf(t, retired))
	require.Len(t, republishedEvents, 1)
	require.Equal(t, npcmindset.StatusPublished, statusOf(t, republished))
}

func TestDecideNPCMindsetRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := npcmindset.DecideNPCMindsetRetire(f.draftLifecycle(t), npcmindset.NPCMindsetRetireCommand{}, changedAt)

	require.ErrorIs(t, err, npcmindset.ErrInvalidStatusTransition)
}

// どの操作も自分の境界の状態だけを受け付ける（境界を取り違えた読み方・登録の前・削除の後を止める）
func TestDecideNPCMindset_RejectsStatesOfOtherBoundaries(t *testing.T) {
	f := newFixture(t)
	actionWeights, criterionWeights, lifecycle := f.actionWeightsBoundary(t), f.criterionWeightsBoundary(t), f.draftLifecycle(t)
	setActionWeights := func(state npcmindset.NPCMindsetState) error {
		_, err := npcmindset.DecideNPCMindsetSetActionWeights(state, f.setActionWeightsCommand(aggressiveActionWeights(t)), changedAt)
		return err
	}
	setCriterionWeights := func(state npcmindset.NPCMindsetState) error {
		_, err := npcmindset.DecideNPCMindsetSetCriterionWeights(state, f.setCriterionWeightsCommand(aggressiveCriterionWeights(t)), changedAt)
		return err
	}
	publish := func(state npcmindset.NPCMindsetState) error {
		_, err := npcmindset.DecideNPCMindsetPublish(state, npcmindset.NPCMindsetPublishCommand{}, changedAt)
		return err
	}
	tests := map[string]error{
		"set_action_weights_on_criterion_weights": setActionWeights(criterionWeights),
		"set_action_weights_on_lifecycle":         setActionWeights(lifecycle),
		"set_action_weights_on_unregistered":      setActionWeights(npcmindset.NPCMindsetActionWeightsInitialState(f.id)),
		"set_action_weights_on_deleted":           setActionWeights(f.deletedActionWeights(t)),
		"set_criterion_weights_on_action_weights": setCriterionWeights(actionWeights),
		"publish_on_action_weights":               publish(actionWeights),
		"publish_on_unregistered":                 publish(npcmindset.NPCMindsetLifecycleInitialState(f.id)),
	}
	for name, err := range tests {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, err, npcmindset.ErrInvalidNPCMindsetState)
		})
	}
}

// 削除は、3 つの面のタグと、名簿の持ち主・今の名前のタグを書く。以後の操作はどの境界でも止まり、名前は手放される
func TestDecideNPCMindsetDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	actionWeights, criterionWeights, lifecycle := f.actionWeightsBoundary(t), f.criterionWeightsBoundary(t), f.draftLifecycle(t)
	named := registerName(t, f.id, "バランス")

	events, err := npcmindset.DecideNPCMindsetDelete(actionWeights, criterionWeights, lifecycle, ownerState(t, f.id, named...), npcmindset.NPCMindsetDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, Name: npcmindsettest.Name(t, "バランス"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.NPCMindsetActionWeightsSpecTag(f.id), npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id), npcmindset.NPCMindsetLifecycleTag(f.id),
		npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "バランス")), npcmindset.NPCMindsetNameOwnerTag(f.id),
	}, events[0].Tags())
	actionVersions := domain.Versions{npcmindset.NPCMindsetActionWeightsSpecTag(f.id): 2}
	criterionVersions := domain.Versions{npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{npcmindset.NPCMindsetLifecycleTag(f.id): 2}
	require.Equal(t, npcmindset.DeletedNPCMindset{ID: f.id, Versions: actionVersions, Position: 2}, saved(t, actionWeights, events))
	require.Equal(t, npcmindset.DeletedNPCMindset{ID: f.id, Versions: criterionVersions, Position: 2}, saved(t, criterionWeights, events))
	require.Equal(t, npcmindset.DeletedNPCMindset{ID: f.id, Versions: lifecycleVersions, Position: 2}, saved(t, lifecycle, events))
	other := npcmindsettest.ID(t, 41)
	_, reuseErr := npcmindset.DecideNPCMindsetNameRegister(
		nameState(t, other, "バランス", append(named, events...)...), npcmindset.NPCMindsetNameRegisterCommand{NPCMindsetID: other, Name: npcmindsettest.Name(t, "バランス")}, changedAt,
	)
	require.NoError(t, reuseErr)
	_, renameErr := npcmindset.DecideNPCMindsetNameChange(
		nameState(t, f.id, "侵略型", append(named, events...)...), npcmindset.NPCMindsetNameChangeCommand{NPCMindsetID: f.id, Name: npcmindsettest.Name(t, "侵略型")}, changedAt,
	)
	require.ErrorIs(t, renameErr, npcmindset.ErrNPCMindsetNotFound)
}

// 公開したものは NPC のアバターから使われうるため、準備中だけ消せる
func TestDecideNPCMindsetDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	named := registerName(t, f.id, "バランス")
	tests := map[string]npcmindset.NPCMindsetState{
		"published": f.publishedLifecycle(t),
		"retired":   f.retiredLifecycle(t),
	}
	for name, lifecycle := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcmindset.DecideNPCMindsetDelete(f.actionWeightsBoundary(t), f.criterionWeightsBoundary(t), lifecycle, ownerState(t, f.id, named...), npcmindset.NPCMindsetDeleteCommand{}, changedAt)

			require.ErrorIs(t, err, npcmindset.ErrNotDraft)
		})
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、その境界のタグを持つイベントだけを当てる
func TestEvolveNPCMindset_AppliesOnlyEventsWithTheTagOfTheBoundary(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	_, actionEvents := apply(t, f.actionWeightsBoundary(t), npcmindset.DecideNPCMindsetSetActionWeights, f.setActionWeightsCommand(aggressiveActionWeights(t)))
	_, criterionEvents := apply(t, f.criterionWeightsBoundary(t), npcmindset.DecideNPCMindsetSetCriterionWeights, f.setCriterionWeightsCommand(aggressiveCriterionWeights(t)))
	_, publishEvents := apply(t, f.draftLifecycle(t), npcmindset.DecideNPCMindsetPublish, npcmindset.NPCMindsetPublishCommand{})
	history = append(append(append(append(history, actionEvents...), criterionEvents...), publishEvents...), registerName(t, f.id, "バランス")...)
	recorded := recordedEvents(domain.Versions{}, 1, history...)

	actionWeights, actionErr := npcmindset.EvolveNPCMindsetActionWeights(npcmindset.NPCMindsetActionWeightsInitialState(f.id), recorded)
	criterionWeights, criterionErr := npcmindset.EvolveNPCMindsetCriterionWeights(npcmindset.NPCMindsetCriterionWeightsInitialState(f.id), recorded)
	lifecycle, lifecycleErr := npcmindset.EvolveNPCMindsetLifecycle(npcmindset.NPCMindsetLifecycleInitialState(f.id), recorded)

	require.NoError(t, errors.Join(actionErr, criterionErr, lifecycleErr))
	actionVersions := domain.Versions{npcmindset.NPCMindsetActionWeightsSpecTag(f.id): 2}
	criterionVersions := domain.Versions{npcmindset.NPCMindsetCriterionWeightsSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{npcmindset.NPCMindsetLifecycleTag(f.id): 2}
	require.Equal(t, npcmindset.NPCMindsetActionWeights{
		ID: f.id, PublicID: publicID, ActionWeights: aggressiveActionWeights(t), Versions: actionVersions, Position: 2,
	}, actionWeights)
	require.Equal(t, npcmindset.NPCMindsetCriterionWeights{
		ID: f.id, CriterionWeights: aggressiveCriterionWeights(t), Versions: criterionVersions, Position: 3,
	}, criterionWeights)
	require.Equal(t, npcmindset.NPCMindsetLifecycle{ID: f.id, Status: npcmindset.StatusPublished, Versions: lifecycleVersions, Position: 4}, lifecycle)
}

func TestNPCMindsetNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, " fire 型 ")), npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "Ｆire 型")))
}

func TestDecideNPCMindsetNameRegister_RejectsANameInUse(t *testing.T) {
	f := newFixture(t)
	other := npcmindsettest.ID(t, 41)
	state := nameState(t, other, "ＡＢＣ", registerName(t, f.id, "abc")...)

	_, err := npcmindset.DecideNPCMindsetNameRegister(state, npcmindset.NPCMindsetNameRegisterCommand{NPCMindsetID: other, Name: npcmindsettest.Name(t, "ＡＢＣ")}, changedAt)

	require.ErrorIs(t, err, npcmindset.ErrNameAlreadyRegistered)
}

// 名前を変えると、前の名前は手放され、ほかの思考パターンが使える
func TestDecideNPCMindsetNameChange_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	registered := registerName(t, f.id, "バランス")

	events, err := npcmindset.DecideNPCMindsetNameChange(
		nameState(t, f.id, "侵略型", registered...),
		npcmindset.NPCMindsetNameChangeCommand{NPCMindsetID: f.id, Name: npcmindsettest.Name(t, "侵略型"), ChangedByOperatorID: f.operatorID}, changedAt,
	)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcmindset.NPCMindsetNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcmindsettest.Name(t, "バランス"), Name: npcmindsettest.Name(t, "侵略型"),
		NPCMindsetID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "バランス")), npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "侵略型")), npcmindset.NPCMindsetNameOwnerTag(f.id),
	}, events[0].Tags())
	other := npcmindsettest.ID(t, 41)
	_, reuseErr := npcmindset.DecideNPCMindsetNameRegister(
		nameState(t, other, "バランス", append(registered, events...)...), npcmindset.NPCMindsetNameRegisterCommand{NPCMindsetID: other, Name: npcmindsettest.Name(t, "バランス")}, changedAt,
	)
	require.NoError(t, reuseErr)
}

func TestDecideNPCMindsetNameChange_RejectsANameUsedByAnotherNPCMindset(t *testing.T) {
	f := newFixture(t)
	history := append(registerName(t, f.id, "バランス"), registerName(t, npcmindsettest.ID(t, 41), "侵略型")...)

	_, err := npcmindset.DecideNPCMindsetNameChange(nameState(t, f.id, "侵略型", history...), npcmindset.NPCMindsetNameChangeCommand{NPCMindsetID: f.id, Name: npcmindsettest.Name(t, "侵略型")}, changedAt)

	require.ErrorIs(t, err, npcmindset.ErrNameAlreadyRegistered)
}

func TestDecideNPCMindsetNameChange_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events, err := npcmindset.DecideNPCMindsetNameChange(
		nameState(t, f.id, "バランス", registerName(t, f.id, "バランス")...), npcmindset.NPCMindsetNameChangeCommand{NPCMindsetID: f.id, Name: npcmindsettest.Name(t, "バランス")}, changedAt,
	)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideNPCMindsetNameChange_RejectsANPCMindsetNotInTheRoster(t *testing.T) {
	f := newFixture(t)
	other := npcmindsettest.ID(t, 41)

	_, err := npcmindset.DecideNPCMindsetNameChange(
		nameState(t, other, "侵略型", registerName(t, f.id, "バランス")...), npcmindset.NPCMindsetNameChangeCommand{NPCMindsetID: other, Name: npcmindsettest.Name(t, "侵略型")}, changedAt,
	)

	require.ErrorIs(t, err, npcmindset.ErrNPCMindsetNotFound)
}

// 名前のタグを読まなくても、今の名前のタグの版は、その名前を得たイベントから取る（削除で今の名前のタグを書くため）
func TestEvolveNPCMindsetNameOwner_TakesTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := npcmindsettest.ID(t, 41)
	history := append(registerName(t, other, "バランス"), registerName(t, f.id, "侵略型")...)
	history = append(history, renameName(t, other, "育成型", history...)...)
	history = append(history, renameName(t, f.id, "バランス", history...)...)

	state := ownerState(t, f.id, history...)

	require.Equal(t, npcmindsettest.Name(t, "バランス"), state.Current)
	require.Equal(t, int64(4), state.Position)
	require.Equal(t, domain.Versions{
		npcmindset.NPCMindsetNameOwnerTag(f.id):                      2,
		npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, "バランス")): 3,
	}, state.Versions)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestNPCMindsetEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	events := f.registerEvents(t)
	_, actionEvents := apply(t, f.actionWeightsBoundary(t), npcmindset.DecideNPCMindsetSetActionWeights, f.setActionWeightsCommand(aggressiveActionWeights(t)))
	_, criterionEvents := apply(t, f.criterionWeightsBoundary(t), npcmindset.DecideNPCMindsetSetCriterionWeights, f.setCriterionWeightsCommand(aggressiveCriterionWeights(t)))
	published, publishEvents := apply(t, f.draftLifecycle(t), npcmindset.DecideNPCMindsetPublish, npcmindset.NPCMindsetPublishCommand{PublishedByOperatorID: f.operatorID})
	_, retireEvents := apply(t, published, npcmindset.DecideNPCMindsetRetire, npcmindset.NPCMindsetRetireCommand{RetiredByOperatorID: f.operatorID})
	named := registerName(t, f.id, "バランス")
	renamed := renameName(t, f.id, "侵略型", named...)
	deleted, err := npcmindset.DecideNPCMindsetDelete(
		f.actionWeightsBoundary(t), f.criterionWeightsBoundary(t), f.draftLifecycle(t), ownerState(t, f.id, append(named, renamed...)...),
		npcmindset.NPCMindsetDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt,
	)
	require.NoError(t, err)
	for _, more := range [][]domain.Event{actionEvents, criterionEvents, publishEvents, retireEvents, named, renamed, deleted} {
		events = append(events, more...)
	}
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
