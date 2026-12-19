package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestNPCMindsetHandler_RegisterMakesAnAvailableMindsetWithDefaultWeightsUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	name := uniqueRulesName()

	registered, err := m.handler.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	npcMindsetID := m.resolve(t, ctx, registered.ID)
	require.Equal(t, npcmindset.DefaultActionWeights(), m.loadActionWeights(t, ctx, npcMindsetID).ActionWeights)
	require.Equal(t, npcmindset.DefaultCriterionWeights(), m.loadCriterionWeights(t, ctx, npcMindsetID).CriterionWeights)
	require.Equal(t, master.PublishReference{Available: true}, m.loadReference(t, ctx, registered.ID))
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

// 2 つの重みと名前は別のタグなので、互いの書き込みで画面の revision を古くしない。公開は今の姿をまるごと出すので、
// どれかが変わった後の古い revision では断る
func TestNPCMindsetHandler_WeightsAndNameDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, actionErr := m.handler.SetActionWeights(ctx, registered.ID, registered.Revision, actionWeightInputs(map[matchaction.Action]int{matchaction.ActionEndTurn: 5}))
	_, criterionErr := m.handler.SetCriterionWeights(ctx, registered.ID, registered.Revision, criterionWeightInputs(map[npcmindset.Criterion]int{npcmindset.CriterionTerritoryCount: 5}))
	_, renameErr := m.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	_, publishErr := m.handler.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, actionErr)
	require.NoError(t, criterionErr)
	require.NoError(t, renameErr)
	require.ErrorIs(t, publishErr, command.ErrRevisionConflict)
}

// 重みは公開した後も変えられる（core#226）
func TestNPCMindsetHandler_SetWeightsChangesThePublishedMindset(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	published := m.published(t, ctx)

	changed, err := m.handler.SetCriterionWeights(ctx, published.ID, published.Revision, criterionWeightInputs(map[npcmindset.Criterion]int{npcmindset.CriterionOwnTotalMagic: 2}))

	require.NoError(t, err)
	require.Greater(t, changed.Revision, published.Revision)
	npcMindsetID := m.resolve(t, ctx, published.ID)
	require.Equal(t, 2, m.loadCriterionWeights(t, ctx, npcMindsetID).CriterionWeights[npcmindset.CriterionOwnTotalMagic].Int())
	require.Equal(t, master.PublishReference{Available: true, Published: true}, m.loadReference(t, ctx, published.ID))
}

// 公開は何度でもでき、そのたびに Snapshot を出す。使用可否と公開は互いに変えない
func TestNPCMindsetHandler_PublishIssuesASnapshotEveryTimeAndKeepsTheAvailability(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	published := m.published(t, ctx)

	again, err := m.handler.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	unavailable, err := m.handler.ChangeAvailability(ctx, published.ID, again.Revision, "unavailable")
	require.NoError(t, err)
	same, err := m.handler.ChangeAvailability(ctx, published.ID, unavailable.Revision, "unavailable")
	require.NoError(t, err)

	require.Greater(t, again.Revision, published.Revision)
	require.Greater(t, unavailable.Revision, again.Revision)
	require.Equal(t, unavailable, same)
	require.Equal(t, master.PublishReference{Published: true}, m.loadReference(t, ctx, published.ID))
}

func TestNPCMindsetHandler_ChangeAvailabilityRejectsUnknownValue(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)

	_, err := m.handler.ChangeAvailability(ctx, uuid.New(), 0, "retired")

	require.Equal(t, input.Errors{&input.InvalidFormat{Field: "availability"}}, err)
}

// 削除すると以後の操作は、画面が削除の前に見た revision でも削除済みになり、名前はほかの思考パターンが使える
func TestNPCMindsetHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	name := uniqueRulesName()
	registered, err := m.handler.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, m.handler.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := m.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	_, weightsErr := m.handler.SetActionWeights(ctx, registered.ID, registered.Revision, actionWeightInputs(nil))
	_, publishErr := m.handler.Publish(ctx, registered.ID, registered.Revision)
	deleteErr := m.handler.Delete(ctx, registered.ID, registered.Revision)
	_, reuseErr := m.handler.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrNPCMindsetDeleted)
	require.ErrorIs(t, weightsErr, command.ErrNPCMindsetDeleted)
	require.ErrorIs(t, publishErr, command.ErrNPCMindsetDeleted)
	require.ErrorIs(t, deleteErr, command.ErrNPCMindsetDeleted)
	require.NoError(t, reuseErr)
}

// 削除は 2 つの重み・状態・名簿のすべての境界で比べる（どれかを変えた後に古い revision で消さない）
func TestNPCMindsetHandler_DeleteRejectsStaleRevisionAndPublished(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = m.handler.SetCriterionWeights(ctx, registered.ID, registered.Revision, criterionWeightInputs(map[npcmindset.Criterion]int{npcmindset.CriterionOwnTotalMagic: 2}))
	require.NoError(t, err)
	published := m.published(t, ctx)

	staleErr := m.handler.Delete(ctx, registered.ID, registered.Revision)
	publishedErr := m.handler.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, publishedErr, command.ErrNPCMindsetAlreadyPublished)
}

func TestNPCMindsetHandler_RejectsUnknownNPCMindset(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	m := newNPCMindsetTest(t, ctx)

	_, err := m.handler.ChangeAvailability(ctx, uuid.New(), 0, "unavailable")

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
func (m npcMindsetTest) loadActionWeights(t *testing.T, ctx context.Context, npcMindsetID npcmindset.ID) npcmindset.SetActionWeightsState {
	t.Helper()
	state, _ := loadNPCMindsetState(t, ctx, m, npcmindset.SetActionWeightsCommand{NPCMindsetID: npcMindsetID})
	return state
}

// コマンドと同じく、採点基準の重みのタグで読む
func (m npcMindsetTest) loadCriterionWeights(
	t *testing.T, ctx context.Context, npcMindsetID npcmindset.ID,
) npcmindset.SetCriterionWeightsState {
	t.Helper()
	state, _ := loadNPCMindsetState(t, ctx, m, npcmindset.SetCriterionWeightsCommand{NPCMindsetID: npcMindsetID})
	return state
}

func (m npcMindsetTest) loadReference(t *testing.T, ctx context.Context, publicID uuid.UUID) master.PublishReference {
	t.Helper()
	npcMindsetID := m.resolve(t, ctx, publicID)
	return loadPublishReference(t, ctx, m.store, npcMindsetID, npcmindset.PublishReferenceTags, npcmindset.EvolvePublishReference)
}

func (m npcMindsetTest) published(t *testing.T, ctx context.Context) command.ChangedNPCMindset {
	t.Helper()
	registered, err := m.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := m.handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	return published
}

func loadNPCMindsetState[S any](t *testing.T, ctx context.Context, m npcMindsetTest, command domain.Command[S]) (S, int64) {
	t.Helper()
	loaded, err := m.store.Load(ctx, append(command.RevisionTags(), command.ReferenceTags()...)...)
	require.NoError(t, err)
	state, err := command.Evolve(loaded)
	require.NoError(t, err)
	return state, domain.LastPositionOf(command.RevisionTags(), loaded)
}

type npcMindsetNameInfo struct {
	Current  npcmindset.Name
	Position int64
}

// コマンドと同じく、思考パターンの名前のタグと 1 つの名前のタグで名簿を読む。Position はこの思考パターンの revision のタグの最後の位置
func (m npcMindsetTest) loadName(t *testing.T, ctx context.Context, npcMindsetID npcmindset.ID, nameValue string) npcMindsetNameInfo {
	t.Helper()
	name, err := npcmindset.NewName(nameValue)
	require.NoError(t, err)
	state, position := loadNPCMindsetState(t, ctx, m, npcmindset.RenameCommand{NPCMindsetID: npcMindsetID, Name: name})
	return npcMindsetNameInfo{Current: state.Current, Position: position}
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
