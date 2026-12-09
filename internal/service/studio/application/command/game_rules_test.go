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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestGameRulesHandler_RegisterSavesRulesUnderTheName(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, store := newGameRulesHandler(t, ctx)
	name := uniqueRulesName()

	publicID, err := handler.Register(ctx, name, defaultGameRulesValues())

	require.NoError(t, err)
	state := loadGameRulesByName(t, ctx, store, name)
	require.Equal(t, publicID, state.PublicID)
	require.Equal(t, gamerules.Defaults(), state.Rules)
}

// 名前は比べ方をそろえて一意（大文字・小文字の違いは同じ名前）
func TestGameRulesHandler_RegisterRejectsNameAlreadyInUse(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, _ := newGameRulesHandler(t, ctx)
	name := uniqueRulesName()
	_, err := handler.Register(ctx, name, defaultGameRulesValues())
	require.NoError(t, err)

	_, registerErr := handler.Register(ctx, strings.ToUpper(name), defaultGameRulesValues())

	require.ErrorIs(t, registerErr, command.ErrGameRulesNameAlreadyInUse)
}

func TestGameRulesHandler_RegisterRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		values func(*command.GameRulesValuesInput)
		want   []input.Error
	}{
		{
			name:   "blank_name",
			input:  " ",
			values: func(*command.GameRulesValuesInput) {},
			want:   []input.Error{&input.Required{Field: "name"}},
		},
		{
			name:   "too_long_name",
			input:  strings.Repeat("あ", gamerules.MaxNameLength+1),
			values: func(*command.GameRulesValuesInput) {},
			want:   []input.Error{&input.TooLong{Field: "name", Max: gamerules.MaxNameLength}},
		},
		{
			name:  "values_below_one",
			input: "ok",
			values: func(v *command.GameRulesValuesInput) {
				v.MaxDecks = 0
				v.MultiLandElementChangeMultiplier = 0
			},
			want: []input.Error{
				&input.TooSmall{Field: "player.maxDecks", Min: 1},
				&input.TooSmall{Field: "match.multiLandElementChangeMultiplier", Min: 1},
			},
		},
		{
			name:   "empty_list",
			input:  "ok",
			values: func(v *command.GameRulesValuesInput) { v.RewardCardsByRank = nil },
			want:   []input.Error{&input.Required{Field: "match.rewardCardsByRank"}},
		},
		{
			name:   "list_elements_below_one",
			input:  "ok",
			values: func(v *command.GameRulesValuesInput) { v.ChainMultipliers = []int{100, 0, -1} },
			want: []input.Error{
				&input.TooSmall{Field: "match.chainMultipliers.1", Min: 1},
				&input.TooSmall{Field: "match.chainMultipliers.2", Min: 1},
			},
		},
		{
			name:  "cross_field_rules",
			input: "ok",
			values: func(v *command.GameRulesValuesInput) {
				v.MinPlayers = 3
				v.MaxPlayers = 2
				v.TotalCardCount = 4
				v.MaxHandCards = 4
				v.StartingHandCards = 5
			},
			want: []input.Error{
				&input.LessThan{Field: "match.maxPlayers", Than: "match.minPlayers"},
				&input.GreaterThan{Field: "match.startingHandCards", Than: "match.maxHandCards"},
				&input.GreaterThan{Field: "match.startingHandCards", Than: "deck.totalCardCount"},
			},
		},
		{
			// 値の誤りがあれば、またぐ決まりは確かめない
			name:  "value_error_skips_cross_field_rules",
			input: "ok",
			values: func(v *command.GameRulesValuesInput) {
				v.MinPlayers = 3
				v.MaxPlayers = 2
				v.MaxDecks = 0
			},
			want: []input.Error{&input.TooSmall{Field: "player.maxDecks", Min: 1}},
		},
		{
			name:   "name_and_values",
			input:  "",
			values: func(v *command.GameRulesValuesInput) { v.MaxAvatars = 0 },
			want: []input.Error{
				&input.Required{Field: "name"},
				&input.TooSmall{Field: "player.maxAvatars", Min: 1},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := rdbtest.Tx(t)
			handler, _ := newGameRulesHandler(t, ctx)
			values := defaultGameRulesValues()
			tt.values(&values)

			_, err := handler.Register(ctx, tt.input, values)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 等しい値は、またぐ決まりの誤りにならない
func TestGameRulesHandler_RegisterAcceptsEqualCrossFieldValues(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, _ := newGameRulesHandler(t, ctx)
	values := defaultGameRulesValues()
	values.MinPlayers = 2
	values.MaxPlayers = 2
	values.TotalCardCount = 6
	values.MaxHandCards = 6
	values.StartingHandCards = 6

	_, err := handler.Register(ctx, uniqueRulesName(), values)

	require.NoError(t, err)
}

func TestGameRulesHandler_RegisterInitialOnlyWhenNoRulesWereRegistered(t *testing.T) {
	// ルールが 1 つも無い DB を前提にするので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, store := newGameRulesHandler(t, ctx)

	first, err := handler.RegisterInitial(ctx)
	require.NoError(t, err)
	second, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.True(t, first)
	require.False(t, second)
	state := loadGameRulesByName(t, ctx, store, gamerules.DefaultName)
	require.Equal(t, gamerules.Defaults(), state.Rules)
}

// 既定の名前でなくても、ルールが 1 つでもあれば起動時には登録しない
func TestGameRulesHandler_RegisterInitialSkipsWhenAnyRulesWereRegistered(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newGameRulesHandler(t, ctx)
	_, err := handler.Register(ctx, uniqueRulesName(), defaultGameRulesValues())
	require.NoError(t, err)

	registered, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.False(t, registered)
}

// 複数台が同時に起動しても、1 台だけが登録する（同じ名前のタグを取り合う）
func TestGameRulesHandler_RegisterInitialConcurrentlyRegistersOnce(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newGameRulesHandler(t, ctx)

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

func newGameRulesHandler(t *testing.T, ctx context.Context) (*command.GameRulesHandler, domain.EventStore) {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, gamerules.Types())
	require.NoError(t, err)
	return command.NewGameRulesHandler(store, identifier.New(registry, gamerules.NewID), time.Now), store
}

// 名簿から内部 ID を引き、そのルールのタグで読み直す
func loadGameRulesByName(t *testing.T, ctx context.Context, store domain.EventStore, nameValue string) gamerules.GameRules {
	t.Helper()
	name, err := gamerules.NewName(nameValue)
	require.NoError(t, err)
	namesLoaded, err := store.Load(ctx, gamerules.GameRulesNameTag(name))
	require.NoError(t, err)
	names, err := gamerules.EvolveGameRulesName(name, namesLoaded)
	require.NoError(t, err)
	gameRulesID, ok := names.Users[domain.NormalizeName(nameValue)]
	require.True(t, ok)
	rulesLoaded, err := store.Load(ctx, gamerules.GameRulesTag(gameRulesID))
	require.NoError(t, err)
	state, err := gamerules.EvolveGameRules(gamerules.GameRulesInitialState(gameRulesID), rulesLoaded)
	require.NoError(t, err)
	registered, ok := state.(gamerules.GameRules)
	require.True(t, ok)
	return registered
}

// gamerules.Defaults() と同じ値
func defaultGameRulesValues() command.GameRulesValuesInput {
	return command.GameRulesValuesInput{
		MaxDecks:                         10,
		MaxAvatars:                       5,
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
