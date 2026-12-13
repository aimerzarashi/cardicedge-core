package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestNPCMindsetHandler_RegisterMakesADraftWithDefaultWeightsUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	name := uniqueRulesName()

	registered, err := m.handler.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	npcMindsetID := m.resolve(t, ctx, registered.ID)
	require.Equal(t, npcmindset.DefaultActionWeights(), m.loadActionWeights(t, ctx, npcMindsetID).ActionWeights)
	require.Equal(t, npcmindset.DefaultCriterionWeights(), m.loadCriterionWeights(t, ctx, npcMindsetID).CriterionWeights)
	require.Equal(t, npcmindset.StatusDraft, m.loadLifecycle(t, ctx, npcMindsetID).Status)
	nameState := m.loadName(t, ctx, npcMindsetID, name)
	require.Equal(t, name, nameState.Current.String())
	require.Equal(t, nameState.Position, registered.Revision)
}

func TestNPCMindsetHandler_RegisterRejectsNameInUseAndInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	name := uniqueRulesName()
	_, err := m.handler.Register(ctx, name)
	require.NoError(t, err)

	_, usedErr := m.handler.Register(ctx, name)
	_, blankErr := m.handler.Register(ctx, " ")
	_, longErr := m.handler.Register(ctx, "123456789012345678901")

	require.ErrorIs(t, usedErr, command.ErrNPCMindsetNameAlreadyInUse)
	require.Equal(t, input.Errors{&input.Required{Field: "name"}}, blankErr)
	require.Equal(t, input.Errors{&input.TooLong{Field: "name", Max: npcmindset.MaxNameLength}}, longErr)
}

func TestNPCMindsetHandler_RenameReleasesThePreviousName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	previous, next := uniqueRulesName(), uniqueRulesName()
	registered, err := m.handler.Register(ctx, previous)
	require.NoError(t, err)

	renamed, err := m.handler.Rename(ctx, registered.ID, registered.Revision, next)
	require.NoError(t, err)
	_, reuseErr := m.handler.Register(ctx, previous)

	require.Greater(t, renamed.Revision, registered.Revision)
	require.NoError(t, reuseErr)
	require.Equal(t, next, m.loadName(t, ctx, m.resolve(t, ctx, registered.ID), next).Current.String())
}

func TestNPCMindsetHandler_RenameRejectsNameInUseAndStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	used := uniqueRulesName()
	_, err := m.handler.Register(ctx, used)
	require.NoError(t, err)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = m.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	require.NoError(t, err)

	_, usedErr := m.handler.Rename(ctx, registered.ID, registered.Revision+100, used)
	_, staleErr := m.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())

	require.ErrorIs(t, usedErr, command.ErrNPCMindsetNameAlreadyInUse)
	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

func TestNPCMindsetHandler_SetActionWeightsReplacesTheWeightsAndSameWeightsKeepTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	weights := actionWeightInputs(map[matchaction.Action]int{matchaction.ActionInvadeTerritory: 100, matchaction.ActionPayToll: 0})

	changed, err := m.handler.SetActionWeights(ctx, registered.ID, registered.Revision, weights)
	require.NoError(t, err)
	same, sameErr := m.handler.SetActionWeights(ctx, changed.ID, changed.Revision, weights)

	require.NoError(t, sameErr)
	require.Greater(t, changed.Revision, registered.Revision)
	require.Equal(t, changed, same)
	current := m.loadActionWeights(t, ctx, m.resolve(t, ctx, registered.ID)).ActionWeights
	require.Equal(t, 100, current[matchaction.ActionInvadeTerritory].Int())
	require.Equal(t, 0, current[matchaction.ActionPayToll].Int())
	require.Equal(t, 1, current[matchaction.ActionEndTurn].Int())
}

func TestNPCMindsetHandler_SetCriterionWeightsReplacesTheWeightsAndSameWeightsKeepTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	weights := criterionWeightInputs(map[npcmindset.Criterion]int{npcmindset.CriterionOwnTotalMagic: 3, npcmindset.CriterionTerritoryCount: 0})

	changed, err := m.handler.SetCriterionWeights(ctx, registered.ID, registered.Revision, weights)
	require.NoError(t, err)
	same, sameErr := m.handler.SetCriterionWeights(ctx, changed.ID, changed.Revision, weights)

	require.NoError(t, sameErr)
	require.Greater(t, changed.Revision, registered.Revision)
	require.Equal(t, changed, same)
	current := m.loadCriterionWeights(t, ctx, m.resolve(t, ctx, registered.ID)).CriterionWeights
	require.Equal(t, 3, current[npcmindset.CriterionOwnTotalMagic].Int())
	require.Equal(t, 1, current[npcmindset.CriterionRivalTotalMagic].Int())
	require.Equal(t, 0, current[npcmindset.CriterionTerritoryCount].Int())
}

func TestNPCMindsetHandler_SetActionWeightsRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	full := actionWeightInputs(nil)
	withWeight := func(index, weight int) []command.ActionWeightInput {
		inputs := append([]command.ActionWeightInput(nil), full...)
		inputs[index].Weight = weight
		return inputs
	}
	tests := map[string]struct {
		weights []command.ActionWeightInput
		want    []input.Error
	}{
		"negative_weight":   {weights: withWeight(2, -1), want: []input.Error{&input.OutOfRange{Field: "weights.2.weight", Min: 0, Max: 100}}},
		"over_upper_limit":  {weights: withWeight(0, 101), want: []input.Error{&input.OutOfRange{Field: "weights.0.weight", Min: 0, Max: 100}}},
		"missing_action":    {weights: full[1:], want: []input.Error{&input.Required{Field: "weights"}}},
		"empty":             {weights: nil, want: []input.Error{&input.Required{Field: "weights"}}},
		"duplicated_action": {weights: append(append([]command.ActionWeightInput(nil), full...), full[0]), want: []input.Error{&input.Duplicated{Field: "weights.19"}}},
		"unknown_action": {
			weights: append(append([]command.ActionWeightInput(nil), full[1:]...), command.ActionWeightInput{Action: "unknown", Weight: 1}),
			want:    []input.Error{&input.InvalidFormat{Field: "weights.18"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := m.handler.SetActionWeights(ctx, registered.ID, registered.Revision, tt.weights)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

func TestNPCMindsetHandler_SetCriterionWeightsRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	full := criterionWeightInputs(nil)
	withWeight := func(index, weight int) []command.CriterionWeightInput {
		inputs := append([]command.CriterionWeightInput(nil), full...)
		inputs[index].Weight = weight
		return inputs
	}
	tests := map[string]struct {
		weights []command.CriterionWeightInput
		want    []input.Error
	}{
		"negative_weight":      {weights: withWeight(1, -1), want: []input.Error{&input.OutOfRange{Field: "weights.1.weight", Min: 0, Max: 100}}},
		"over_upper_limit":     {weights: withWeight(2, 101), want: []input.Error{&input.OutOfRange{Field: "weights.2.weight", Min: 0, Max: 100}}},
		"missing_criterion":    {weights: full[1:], want: []input.Error{&input.Required{Field: "weights"}}},
		"duplicated_criterion": {weights: append(append([]command.CriterionWeightInput(nil), full...), full[0]), want: []input.Error{&input.Duplicated{Field: "weights.3"}}},
		"unknown_criterion": {
			weights: append(append([]command.CriterionWeightInput(nil), full[1:]...), command.CriterionWeightInput{Criterion: "unknown", Weight: 1}),
			want:    []input.Error{&input.InvalidFormat{Field: "weights.2"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := m.handler.SetCriterionWeights(ctx, registered.ID, registered.Revision, tt.weights)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 2 つの重み・名前・ライフサイクルの状態は別の境界なので、互いの書き込みで画面の revision を古くしない
func TestNPCMindsetHandler_WeightsNameAndLifecycleDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, publishErr := m.handler.Publish(ctx, registered.ID, registered.Revision)
	_, actionErr := m.handler.SetActionWeights(ctx, registered.ID, registered.Revision, actionWeightInputs(map[matchaction.Action]int{matchaction.ActionEndTurn: 5}))
	_, criterionErr := m.handler.SetCriterionWeights(ctx, registered.ID, registered.Revision, criterionWeightInputs(map[npcmindset.Criterion]int{npcmindset.CriterionTerritoryCount: 5}))
	_, renameErr := m.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())

	require.NoError(t, publishErr)
	require.NoError(t, actionErr)
	require.NoError(t, criterionErr)
	require.NoError(t, renameErr)
}

// 重みは状態によらず変えられ、状態は公開中のまま（core#226）
func TestNPCMindsetHandler_SetWeightsChangesThePublishedMindset(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := m.handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)

	changed, err := m.handler.SetCriterionWeights(ctx, published.ID, published.Revision, criterionWeightInputs(map[npcmindset.Criterion]int{npcmindset.CriterionOwnTotalMagic: 2}))

	require.NoError(t, err)
	require.Greater(t, changed.Revision, published.Revision)
	npcMindsetID := m.resolve(t, ctx, registered.ID)
	require.Equal(t, 2, m.loadCriterionWeights(t, ctx, npcMindsetID).CriterionWeights[npcmindset.CriterionOwnTotalMagic].Int())
	require.Equal(t, npcmindset.StatusPublished, m.loadLifecycle(t, ctx, npcMindsetID).Status)
}

func TestNPCMindsetHandler_PublishAndRetireMoveTheStatus(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := m.handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)

	again, err := m.handler.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	retired, err := m.handler.Retire(ctx, published.ID, again.Revision)
	require.NoError(t, err)

	require.Equal(t, published, again)
	require.Greater(t, retired.Revision, published.Revision)
	require.Equal(t, npcmindset.StatusRetired, m.loadLifecycle(t, ctx, m.resolve(t, ctx, registered.ID)).Status)
}

func TestNPCMindsetHandler_RetireRejectsDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, retireErr := m.handler.Retire(ctx, registered.ID, registered.Revision)

	require.ErrorIs(t, retireErr, command.ErrInvalidNPCMindsetStatusTransition)
}

// 削除すると以後の操作は見つからないになり、名前はほかの思考パターンが使える
func TestNPCMindsetHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	name := uniqueRulesName()
	registered, err := m.handler.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, m.handler.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := m.handler.Rename(ctx, registered.ID, registered.Revision+100, uniqueRulesName())
	_, weightsErr := m.handler.SetActionWeights(ctx, registered.ID, registered.Revision+100, actionWeightInputs(nil))
	_, publishErr := m.handler.Publish(ctx, registered.ID, registered.Revision+100)
	deleteErr := m.handler.Delete(ctx, registered.ID, registered.Revision+100)
	_, reuseErr := m.handler.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrNPCMindsetNotFound)
	require.ErrorIs(t, weightsErr, command.ErrNPCMindsetNotFound)
	require.ErrorIs(t, publishErr, command.ErrNPCMindsetNotFound)
	require.ErrorIs(t, deleteErr, command.ErrNPCMindsetNotFound)
	require.NoError(t, reuseErr)
}

// 削除は 2 つの重み・状態・名簿のすべての境界で比べる（どれかを変えた後に古い revision で消さない）
func TestNPCMindsetHandler_DeleteRejectsStaleRevisionAndNotDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = m.handler.SetCriterionWeights(ctx, registered.ID, registered.Revision, criterionWeightInputs(map[npcmindset.Criterion]int{npcmindset.CriterionOwnTotalMagic: 2}))
	require.NoError(t, err)
	other, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := m.handler.Publish(ctx, other.ID, other.Revision)
	require.NoError(t, err)

	staleErr := m.handler.Delete(ctx, registered.ID, registered.Revision)
	notDraftErr := m.handler.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, notDraftErr, command.ErrNPCMindsetNotDraft)
}

func TestNPCMindsetHandler_RejectsUnknownNPCMindset(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)

	_, err := m.handler.Retire(ctx, uuid.New(), 0)

	require.ErrorIs(t, err, command.ErrNPCMindsetNotFound)
}

// 思考パターンのコマンドのテストの道具
type npcMindsetTest struct {
	store      domain.EventStore
	identifier domain.Identifier[npcmindset.ID]
	handler    *command.NPCMindsetHandler
}

func newNPCMindsetTest(t *testing.T, ctx context.Context) npcMindsetTest {
	t.Helper()
	registry := loadRegistry(t, ctx)
	store, err := eventstore.New(registry, npcmindset.Types())
	require.NoError(t, err)
	npcMindsetIdentifier := identifier.New(registry, npcmindset.NewID)
	return npcMindsetTest{store: store, identifier: npcMindsetIdentifier, handler: command.NewNPCMindsetHandler(store, npcMindsetIdentifier, time.Now)}
}

func (m npcMindsetTest) resolve(t *testing.T, ctx context.Context, publicID uuid.UUID) npcmindset.ID {
	t.Helper()
	npcMindsetID, err := m.identifier.Resolve(ctx, publicID)
	require.NoError(t, err)
	return npcMindsetID
}

// コマンドと同じく、行動の種類の重みのタグで読む
func (m npcMindsetTest) loadActionWeights(t *testing.T, ctx context.Context, npcMindsetID npcmindset.ID) npcmindset.NPCMindsetActionWeights {
	t.Helper()
	loaded, err := m.store.Load(ctx, npcmindset.NPCMindsetActionWeightsSpecTag(npcMindsetID))
	require.NoError(t, err)
	state, err := npcmindset.EvolveNPCMindsetActionWeights(npcmindset.NPCMindsetActionWeightsInitialState(npcMindsetID), loaded)
	require.NoError(t, err)
	current, ok := state.(npcmindset.NPCMindsetActionWeights)
	require.True(t, ok)
	return current
}

// コマンドと同じく、採点基準の重みのタグで読む
func (m npcMindsetTest) loadCriterionWeights(t *testing.T, ctx context.Context, npcMindsetID npcmindset.ID) npcmindset.NPCMindsetCriterionWeights {
	t.Helper()
	loaded, err := m.store.Load(ctx, npcmindset.NPCMindsetCriterionWeightsSpecTag(npcMindsetID))
	require.NoError(t, err)
	state, err := npcmindset.EvolveNPCMindsetCriterionWeights(npcmindset.NPCMindsetCriterionWeightsInitialState(npcMindsetID), loaded)
	require.NoError(t, err)
	current, ok := state.(npcmindset.NPCMindsetCriterionWeights)
	require.True(t, ok)
	return current
}

// コマンドと同じく、ライフサイクルの状態のタグで読む
func (m npcMindsetTest) loadLifecycle(t *testing.T, ctx context.Context, npcMindsetID npcmindset.ID) npcmindset.NPCMindsetLifecycle {
	t.Helper()
	loaded, err := m.store.Load(ctx, npcmindset.NPCMindsetLifecycleTag(npcMindsetID))
	require.NoError(t, err)
	state, err := npcmindset.EvolveNPCMindsetLifecycle(npcmindset.NPCMindsetLifecycleInitialState(npcMindsetID), loaded)
	require.NoError(t, err)
	current, ok := state.(npcmindset.NPCMindsetLifecycle)
	require.True(t, ok)
	return current
}

func (m npcMindsetTest) loadName(t *testing.T, ctx context.Context, npcMindsetID npcmindset.ID, nameValue string) npcmindset.NPCMindsetNameState {
	t.Helper()
	name, err := npcmindset.NewName(nameValue)
	require.NoError(t, err)
	loaded, err := m.store.Load(ctx, npcmindset.NPCMindsetNameOwnerTag(npcMindsetID), npcmindset.NPCMindsetNameTag(name))
	require.NoError(t, err)
	state, err := npcmindset.EvolveNPCMindsetName(npcMindsetID, name, loaded)
	require.NoError(t, err)
	return state
}

// 種類のすべてを 1 回ずつ並べた重み。指定した種類だけ値を変える
func actionWeightInputs(changed map[matchaction.Action]int) []command.ActionWeightInput {
	inputs := make([]command.ActionWeightInput, 0, len(matchaction.Actions()))
	for _, action := range matchaction.Actions() {
		weight, ok := changed[action]
		if !ok {
			weight = 1
		}
		inputs = append(inputs, command.ActionWeightInput{Action: string(action), Weight: weight})
	}
	return inputs
}

func criterionWeightInputs(changed map[npcmindset.Criterion]int) []command.CriterionWeightInput {
	inputs := make([]command.CriterionWeightInput, 0, len(npcmindset.Criteria()))
	for _, criterion := range npcmindset.Criteria() {
		weight, ok := changed[criterion]
		if !ok {
			weight = 1
		}
		inputs = append(inputs, command.CriterionWeightInput{Criterion: string(criterion), Weight: weight})
	}
	return inputs
}
