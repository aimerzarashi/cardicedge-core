package command_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestGameRuleHandler_RegisterStartsWithTheDefaultSpecs(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, store := newGameRuleHandler(t, ctx)
	name := uniqueRulesName()

	registered, err := handler.Register(ctx, name)

	require.NoError(t, err)
	gameRuleID := gameRuleIDByName(t, ctx, store, name)
	playerSpec := loadGameRulePlayerSpec(t, ctx, store, gameRuleID)
	matchSpec := loadGameRuleMatchSpec(t, ctx, store, gameRuleID)
	require.Equal(t, registered.ID, playerSpec.PublicID)
	require.Equal(t, gamerule.DefaultPlayerSpec(), playerSpec.Spec)
	require.True(t, gamerule.DefaultMatchSpec().Equal(matchSpec.Spec))
	require.Positive(t, registered.Revision)
}

// 名前は比べ方をそろえて一意（大文字・小文字の違いは同じ名前）
func TestGameRuleHandler_RegisterRejectsNameAlreadyInUse(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, _ := newGameRuleHandler(t, ctx)
	name := uniqueRulesName()
	_, err := handler.Register(ctx, name)
	require.NoError(t, err)

	_, registerErr := handler.Register(ctx, strings.ToUpper(name))

	require.ErrorIs(t, registerErr, command.ErrGameRuleNameAlreadyInUse)
}

func TestGameRuleHandler_RegisterRejectsInvalidName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []input.Error
	}{
		{name: "blank_name", input: " ", want: []input.Error{&input.Required{Field: "name"}}},
		{
			name:  "too_long_name",
			input: strings.Repeat("あ", gamerule.MaxNameLength+1),
			want:  []input.Error{&input.TooLong{Field: "name", Max: gamerule.MaxNameLength}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := rdbtest.Tx(t)
			handler, _ := newGameRuleHandler(t, ctx)

			_, err := handler.Register(ctx, tt.input)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

func TestGameRuleHandler_ChangePlayerSpecSavesTheSpec(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newGameRuleHandler(t, ctx)
	name := uniqueRulesName()
	registered, err := handler.Register(ctx, name)
	require.NoError(t, err)

	changed, err := handler.ChangePlayerSpec(ctx, registered.ID, registered.Revision, command.GameRulePlayerSpecInput{MaxDecks: 3, MaxAvatars: 2})

	require.NoError(t, err)
	state := loadGameRulePlayerSpec(t, ctx, store, gameRuleIDByName(t, ctx, store, name))
	require.Equal(t, 3, state.Spec.MaxDecks.Int())
	require.Equal(t, 2, state.Spec.MaxAvatars.Int())
	require.Equal(t, state.Position, changed.Revision)
}

func TestGameRuleHandler_ChangePlayerSpecRejectsValuesBelowOne(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newGameRuleHandler(t, ctx)
	registered, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, changeErr := handler.ChangePlayerSpec(ctx, registered.ID, registered.Revision, command.GameRulePlayerSpecInput{MaxDecks: 0, MaxAvatars: 0})

	invalid, ok := input.AsErrors(changeErr)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.TooSmall{Field: "maxDecks", Min: 1}, &input.TooSmall{Field: "maxAvatars", Min: 1}}, []input.Error(invalid))
}

func TestGameRuleHandler_ChangeMatchSpecSavesTheSpec(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newGameRuleHandler(t, ctx)
	name := uniqueRulesName()
	registered, err := handler.Register(ctx, name)
	require.NoError(t, err)
	values := defaultMatchSpecValues()
	values.TotalCardCount = 30
	values.ChainMultipliers = []int{100, 200}

	_, err = handler.ChangeMatchSpec(ctx, registered.ID, registered.Revision, values)

	require.NoError(t, err)
	state := loadGameRuleMatchSpec(t, ctx, store, gameRuleIDByName(t, ctx, store, name))
	require.Equal(t, 30, state.Spec.TotalCardCount.Int())
	require.Equal(t, gamerule.ChainMultipliers{100, 200}, state.Spec.ChainMultipliers)
}

func TestGameRuleHandler_ChangeMatchSpecRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		values func(*command.GameRuleMatchSpecInput)
		want   []input.Error
	}{
		{
			name: "values_below_one",
			values: func(v *command.GameRuleMatchSpecInput) {
				v.TotalCardCount = 0
				v.MultiLandElementChangeMultiplier = 0
			},
			want: []input.Error{
				&input.TooSmall{Field: "totalCardCount", Min: 1},
				&input.TooSmall{Field: "multiLandElementChangeMultiplier", Min: 1},
			},
		},
		{
			name:   "empty_list",
			values: func(v *command.GameRuleMatchSpecInput) { v.RewardCardsByRank = nil },
			want:   []input.Error{&input.Required{Field: "rewardCardsByRank"}},
		},
		{
			name:   "list_elements_below_one",
			values: func(v *command.GameRuleMatchSpecInput) { v.ChainMultipliers = []int{100, 0, -1} },
			want: []input.Error{
				&input.TooSmall{Field: "chainMultipliers.1", Min: 1},
				&input.TooSmall{Field: "chainMultipliers.2", Min: 1},
			},
		},
		{
			name: "cross_field_rules",
			values: func(v *command.GameRuleMatchSpecInput) {
				v.MinPlayers = 3
				v.MaxPlayers = 2
				v.TotalCardCount = 4
				v.MaxHandCards = 4
				v.StartingHandCards = 5
			},
			want: []input.Error{
				&input.LessThan{Field: "maxPlayers", Than: "minPlayers"},
				&input.GreaterThan{Field: "startingHandCards", Than: "maxHandCards"},
				&input.GreaterThan{Field: "startingHandCards", Than: "totalCardCount"},
			},
		},
		{
			// 値の誤りがあれば、またぐ決まりは確かめない
			name: "value_error_skips_cross_field_rules",
			values: func(v *command.GameRuleMatchSpecInput) {
				v.MinPlayers = 3
				v.MaxPlayers = 2
				v.MaxHandCards = 0
			},
			want: []input.Error{&input.TooSmall{Field: "maxHandCards", Min: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := operatorContext(t, rdbtest.Tx(t))
			handler, _ := newGameRuleHandler(t, ctx)
			registered, err := handler.Register(ctx, uniqueRulesName())
			require.NoError(t, err)
			values := defaultMatchSpecValues()
			tt.values(&values)

			_, changeErr := handler.ChangeMatchSpec(ctx, registered.ID, registered.Revision, values)

			invalid, ok := input.AsErrors(changeErr)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 等しい値は、またぐ決まりの誤りにならない
func TestGameRuleHandler_ChangeMatchSpecAcceptsEqualCrossFieldValues(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newGameRuleHandler(t, ctx)
	registered, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	values := defaultMatchSpecValues()
	values.MinPlayers = 2
	values.MaxPlayers = 2
	values.TotalCardCount = 6
	values.MaxHandCards = 6
	values.StartingHandCards = 6

	_, err = handler.ChangeMatchSpec(ctx, registered.ID, registered.Revision, values)

	require.NoError(t, err)
}

// 同じ値ならイベントを作らず、revision も進まない
func TestGameRuleHandler_ChangeWithTheSameSpecKeepsTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newGameRuleHandler(t, ctx)
	registered, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	player, playerErr := handler.ChangePlayerSpec(ctx, registered.ID, registered.Revision, command.GameRulePlayerSpecInput{MaxDecks: 10, MaxAvatars: 5})
	match, matchErr := handler.ChangeMatchSpec(ctx, registered.ID, registered.Revision, defaultMatchSpecValues())

	require.NoError(t, playerErr)
	require.NoError(t, matchErr)
	require.Equal(t, registered.Revision, player.Revision)
	require.Equal(t, registered.Revision, match.Revision)
}

// 画面が見た時点より後に同じ spec が変わっていれば断る
func TestGameRuleHandler_ChangeRejectsStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newGameRuleHandler(t, ctx)
	registered, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = handler.ChangePlayerSpec(ctx, registered.ID, registered.Revision, command.GameRulePlayerSpecInput{MaxDecks: 3, MaxAvatars: 2})
	require.NoError(t, err)

	_, staleErr := handler.ChangePlayerSpec(ctx, registered.ID, registered.Revision, command.GameRulePlayerSpecInput{MaxDecks: 4, MaxAvatars: 2})

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// spec ごとに境界を分けるので、ほかの spec が変わっていても断らない
func TestGameRuleHandler_SpecsDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newGameRuleHandler(t, ctx)
	registered, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = handler.ChangePlayerSpec(ctx, registered.ID, registered.Revision, command.GameRulePlayerSpecInput{MaxDecks: 3, MaxAvatars: 2})
	require.NoError(t, err)
	values := defaultMatchSpecValues()
	values.TollPercentage = 50

	_, matchErr := handler.ChangeMatchSpec(ctx, registered.ID, registered.Revision, values)

	require.NoError(t, matchErr)
}

func TestGameRuleHandler_ChangeRejectsUnknownRule(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newGameRuleHandler(t, ctx)

	_, playerErr := handler.ChangePlayerSpec(ctx, uuid.New(), 0, command.GameRulePlayerSpecInput{MaxDecks: 3, MaxAvatars: 2})
	_, matchErr := handler.ChangeMatchSpec(ctx, uuid.New(), 0, defaultMatchSpecValues())

	require.ErrorIs(t, playerErr, command.ErrGameRuleNotFound)
	require.ErrorIs(t, matchErr, command.ErrGameRuleNotFound)
}

func TestGameRuleHandler_RegisterInitialOnlyWhenNoRulesWereRegistered(t *testing.T) {
	// ルールが 1 つも無い DB を前提にするので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, store := newGameRuleHandler(t, ctx)

	first, err := handler.RegisterInitial(ctx)
	require.NoError(t, err)
	second, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.True(t, first)
	require.False(t, second)
	state := loadGameRulePlayerSpec(t, ctx, store, gameRuleIDByName(t, ctx, store, domain.DefaultName))
	require.Equal(t, gamerule.DefaultPlayerSpec(), state.Spec)
}

// 既定の名前でなくても、ルールが 1 つでもあれば起動時には登録しない
func TestGameRuleHandler_RegisterInitialSkipsWhenAnyRulesWereRegistered(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newGameRuleHandler(t, ctx)
	_, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	registered, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.False(t, registered)
}

// 複数台が同時に起動しても、1 台だけが登録する（同じ名前のタグを取り合う）
func TestGameRuleHandler_RegisterInitialConcurrentlyRegistersOnce(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newGameRuleHandler(t, ctx)

	const starts = 2
	registered := make([]bool, starts)
	errs := make([]error, starts)
	var wg sync.WaitGroup
	for i := range starts {
		wg.Go(func() {
			registered[i], errs[i] = handler.RegisterInitial(ctx)
		})
	}
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
	count := 0
	for _, r := range registered {
		if r {
			count++
		}
	}
	require.Equal(t, 1, count)
}

// 「デフォルト」の名前のルールの対戦の spec を、名簿と spec のタグで読む。起動時の登録の前は無い
func TestGameRuleHandler_GetDefaultReadsTheMatchSpecOfTheRuleNamedDefault(t *testing.T) {
	// 「デフォルト」の有無を前提にするので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	handler, store := newGameRuleHandler(t, ctx)
	_, missingErr := handler.GetDefault(ctx)
	_, err := handler.RegisterInitial(ctx)
	require.NoError(t, err)
	values := defaultMatchSpecValues()
	values.TotalCardCount = 30
	gameRuleID := gameRuleIDByName(t, ctx, store, domain.DefaultName)
	publicID, err := identifier.New(loadRegistry(t, ctx), gamerule.NewID).PublicID(ctx, gameRuleID)
	require.NoError(t, err)
	_, err = handler.ChangeMatchSpec(ctx, publicID, loadGameRuleMatchSpec(t, ctx, store, gameRuleID).Position, values)
	require.NoError(t, err)

	spec, err := handler.GetDefault(ctx)

	require.ErrorIs(t, missingErr, command.ErrDefaultGameRuleNotFound)
	require.NoError(t, err)
	require.Equal(t, 30, spec.TotalCardCount.Int())
}

func newGameRuleHandler(t *testing.T, ctx context.Context) (*command.GameRuleHandler, domain.EventStore) {
	t.Helper()
	registry := loadRegistry(t, ctx)
	store, err := eventstore.New(registry, gamerule.Types())
	require.NoError(t, err)
	return command.NewGameRuleHandler(store, identifier.New(registry, gamerule.NewID), time.Now), store
}

func loadRegistry(t *testing.T, ctx context.Context) *domaindef.Registry {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	return registry
}

// 名簿から内部 ID を引く
func gameRuleIDByName(t *testing.T, ctx context.Context, store domain.EventStore, nameValue string) gamerule.ID {
	t.Helper()
	name, err := gamerule.NewName(nameValue)
	require.NoError(t, err)
	namesLoaded, err := store.Load(ctx, gamerule.GameRuleNameTag(name))
	require.NoError(t, err)
	names, err := gamerule.EvolveGameRuleName(name, namesLoaded)
	require.NoError(t, err)
	gameRuleID, ok := names.Users[domain.NormalizeName(nameValue)]
	require.True(t, ok)
	return gameRuleID
}

// コマンドと同じく、プレイヤーの spec のタグで読む
func loadGameRulePlayerSpec(t *testing.T, ctx context.Context, store domain.EventStore, gameRuleID gamerule.ID) gamerule.GameRulePlayerSpec {
	t.Helper()
	loaded, err := store.Load(ctx, gamerule.GameRulePlayerSpecTag(gameRuleID))
	require.NoError(t, err)
	state, err := gamerule.EvolveGameRulePlayerSpec(gamerule.GameRulePlayerSpecInitialState(gameRuleID), loaded)
	require.NoError(t, err)
	spec, ok := state.(gamerule.GameRulePlayerSpec)
	require.True(t, ok)
	return spec
}

// コマンドと同じく、対戦の spec のタグで読む
func loadGameRuleMatchSpec(t *testing.T, ctx context.Context, store domain.EventStore, gameRuleID gamerule.ID) gamerule.GameRuleMatchSpec {
	t.Helper()
	loaded, err := store.Load(ctx, gamerule.GameRuleMatchSpecTag(gameRuleID))
	require.NoError(t, err)
	state, err := gamerule.EvolveGameRuleMatchSpec(gamerule.GameRuleMatchSpecInitialState(gameRuleID), loaded)
	require.NoError(t, err)
	spec, ok := state.(gamerule.GameRuleMatchSpec)
	require.True(t, ok)
	return spec
}

// gamerule.DefaultMatchSpec() と同じ値
func defaultMatchSpecValues() command.GameRuleMatchSpecInput {
	return command.GameRuleMatchSpecInput{
		TotalCardCount:                   40,
		MaxCardDuplicates:                4,
		MinPlayers:                       2,
		MaxPlayers:                       4,
		MaxHandCards:                     6,
		StartingHandCards:                5,
		RewardCardsByRank:                []int{3, 2, 1, 1},
		LandLevelMultipliers:             []int{1, 2, 4, 8, 16},
		ChainMultipliers:                 []int{100, 150, 200, 250, 300},
		TollPercentage:                   60,
		RelinquishPercentage:             80,
		TerrainBonusPerLevel:             10,
		AdjacentTerritoryBonus:           10,
		LapHitPointsRecovery:             10,
		LandElementChangeMultiplier:      2,
		MultiLandElementChangeMultiplier: 1,
	}
}

// 共有の core_test で同時に動くほかのテストと名前のタグが重ならないよう、毎回変える（20 文字まで）
func uniqueRulesName() string {
	return uuid.NewString()[:8]
}
